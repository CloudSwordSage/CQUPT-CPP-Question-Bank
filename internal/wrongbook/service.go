// Package wrongbook 同步全量提交历史，聚合并缓存错题本。
//
// 判定使用本地提交索引与平台规则；同步失败页会被记录，可从中断处继续。
package wrongbook

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/history"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/verdict"
)

const schemaVersion = 1

// Item 是错题本中的一条题目。
type Item struct {
	QID          int             `json:"qid"`
	ProgAutoID   int             `json:"progAutoId"`
	ProgID       string          `json:"progId"`
	ChapterID    int             `json:"chapterId"`
	Excerpt      string          `json:"excerpt"`
	LastSubmitAt time.Time       `json:"lastSubmitAt"`
	WrongCount   int             `json:"wrongCount"`
	Verdict      verdict.Verdict `json:"verdict"`
	Hint         string          `json:"hint"`
}

// Book 是错题本缓存文件结构。
type Book struct {
	SchemaVersion int       `json:"schemaVersion"`
	LastSyncedAt  time.Time `json:"lastSyncedAt"`
	Partial       bool      `json:"partial"`
	FailedPages   []int     `json:"failedPages"`
	Items         []Item    `json:"items"`
}

// SyncResult 是一次同步的结果摘要。
type SyncResult struct {
	TotalPages     int       `json:"totalPages"`
	CompletedPages int       `json:"completedPages"`
	FailedPages    []int     `json:"failedPages"`
	ItemCount      int       `json:"itemCount"`
	Partial        bool      `json:"partial"`
	LastSyncedAt   time.Time `json:"lastSyncedAt"`
}

// Emitter 是进度事件接口。
type Emitter interface {
	Emit(name string, data any)
}

type noopEmitter struct{}

func (noopEmitter) Emit(string, any) {}

// Service 管理错题本同步与查询。
type Service struct {
	api      *api.Client
	subs     *submissions.Store
	practice *practice.Service
	path     string
	logger   *slog.Logger
	emitter  Emitter

	mu       sync.Mutex
	syncing  bool
	book     Book
}

// NewService 加载错题本缓存。
func NewService(client *api.Client, subs *submissions.Store, practiceSvc *practice.Service, path string, logger *slog.Logger, emitter Emitter) (*Service, error) {
	if emitter == nil {
		emitter = noopEmitter{}
	}
	service := &Service{
		api:      client,
		subs:     subs,
		practice: practiceSvc,
		path:     path,
		logger:   logger,
		emitter:  emitter,
	}
	book, err := loadBook(path)
	if err != nil {
		return nil, err
	}
	service.book = book
	return service, nil
}

// List 返回错题本缓存副本。
func (s *Service) List() Book {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneBook(s.book)
}

// Sync 从第一页开始全量同步提交历史并重建错题本。
func (s *Service) Sync(ctx context.Context) (SyncResult, error) {
	s.mu.Lock()
	if s.syncing {
		s.mu.Unlock()
		return SyncResult{}, fmt.Errorf("错题本正在同步，请稍候")
	}
	s.syncing = true
	s.mu.Unlock()
	defer s.finishSync()

	start := time.Now()
	first, err := s.api.GetLog(ctx, 1)
	if err != nil {
		return SyncResult{}, err
	}
	totalPages := first.TotalPage
	if totalPages < 1 {
		totalPages = 1
	}
	s.mergeRows(first.Rows)
	s.emitter.Emit("sync:progress", map[string]any{"stage": "sync", "current": 1, "total": totalPages})

	completed := 1
	failed := s.syncPages(ctx, 2, totalPages, &completed)

	s.subs.SetFullySynced(len(failed) == 0)
	book := s.buildBook(len(failed) == 0, failed)
	s.storeBook(book)
	result := SyncResult{
		TotalPages:     totalPages,
		CompletedPages: completed,
		FailedPages:    failed,
		ItemCount:      len(book.Items),
		Partial:        len(failed) > 0,
		LastSyncedAt:   book.LastSyncedAt,
	}
	s.logger.Info("错题本同步完成", "pages", totalPages, "failed", len(failed), "items", len(book.Items), "elapsedMs", time.Since(start).Milliseconds())
	s.emitter.Emit("sync:done", map[string]any{"partial": result.Partial, "failedPages": failed, "itemCount": result.ItemCount})
	return result, nil
}

// ContinueSync 从上次失败页继续同步；没有失败页时返回当前缓存摘要。
func (s *Service) ContinueSync(ctx context.Context) (SyncResult, error) {
	s.mu.Lock()
	if s.syncing {
		s.mu.Unlock()
		return SyncResult{}, fmt.Errorf("错题本正在同步，请稍候")
	}
	pending := append([]int{}, s.book.FailedPages...)
	s.mu.Unlock()
	if len(pending) == 0 {
		book := s.List()
		return SyncResult{
			CompletedPages: 0,
			FailedPages:    []int{},
			ItemCount:      len(book.Items),
			Partial:        book.Partial,
			LastSyncedAt:   book.LastSyncedAt,
		}, nil
	}

	s.mu.Lock()
	s.syncing = true
	s.mu.Unlock()
	defer s.finishSync()

	completed := 0
	failed := s.syncPageList(ctx, pending, &completed)
	s.subs.SetFullySynced(len(failed) == 0)
	book := s.buildBook(len(failed) == 0, failed)
	s.storeBook(book)
	result := SyncResult{
		TotalPages:     len(pending),
		CompletedPages: completed,
		FailedPages:    failed,
		ItemCount:      len(book.Items),
		Partial:        len(failed) > 0,
		LastSyncedAt:   book.LastSyncedAt,
	}
	s.emitter.Emit("sync:done", map[string]any{"partial": result.Partial, "failedPages": failed, "itemCount": result.ItemCount})
	return result, nil
}

// Reset 清空错题本缓存；修改服务器地址或清除全部数据时调用。
func (s *Service) Reset() error {
	s.mu.Lock()
	s.book = Book{SchemaVersion: schemaVersion, Items: []Item{}, FailedPages: []int{}}
	s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Service) finishSync() {
	s.mu.Lock()
	s.syncing = false
	s.mu.Unlock()
}

// syncPages 以并发 3 拉取 [from, to] 页，每页失败重试 2 次。
func (s *Service) syncPages(ctx context.Context, from, to int, completed *int) []int {
	pages := make([]int, 0, maxInt(0, to-from+1))
	for page := from; page <= to; page++ {
		pages = append(pages, page)
	}
	return s.syncPageList(ctx, pages, completed)
}

func (s *Service) syncPageList(ctx context.Context, pages []int, completed *int) []int {
	jobs := make(chan int)
	failed := make([]int, 0)
	var failedMu sync.Mutex
	var doneMu sync.Mutex
	completedCount := 0
	total := len(pages)
	if total == 0 {
		return nil
	}
	s.emitter.Emit("sync:progress", map[string]any{"stage": "sync", "current": 0, "total": total})

	worker := func() {
		for page := range jobs {
			rows, err := s.fetchPageWithRetry(ctx, page)
			if err != nil {
				s.logger.Warn("历史页同步失败", "page", page, "err", err)
				failedMu.Lock()
				failed = append(failed, page)
				failedMu.Unlock()
				continue
			}
			if mergeErr := s.subs.Merge(rows); mergeErr != nil {
				s.logger.Warn("合并历史页失败", "page", page, "err", mergeErr)
			}
			doneMu.Lock()
			completedCount++
			current := completedCount
			doneMu.Unlock()
			s.emitter.Emit("sync:progress", map[string]any{"stage": "sync", "current": current, "total": total})
		}
	}

	workerCount := 3
	if total < workerCount {
		workerCount = total
	}
	var workers sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			worker()
		}()
	}
	for _, page := range pages {
		select {
		case <-ctx.Done():
			failedMu.Lock()
			failed = append(failed, page)
			failedMu.Unlock()
		case jobs <- page:
		}
	}
	close(jobs)
	workers.Wait()
	sort.Ints(failed)
	if completed != nil {
		*completed += completedCount
	}
	return failed
}

func (s *Service) fetchPageWithRetry(ctx context.Context, page int) ([]submissions.Submission, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			}
		}
		data, err := s.api.GetLog(ctx, page)
		if err == nil {
			rows := make([]submissions.Submission, 0, len(data.Rows))
			for _, row := range data.Rows {
				rows = append(rows, history.ToSubmission(row))
			}
			return rows, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (s *Service) mergeRows(rows []api.LogRow) {
	items := make([]submissions.Submission, 0, len(rows))
	for _, row := range rows {
		items = append(items, history.ToSubmission(row))
	}
	if err := s.subs.Merge(items); err != nil {
		s.logger.Warn("合并提交索引失败", "err", err)
	}
}

func (s *Service) buildBook(complete bool, failed []int) Book {
	questions := s.practice.CachedPrograms()
	index := make(map[int]practice.Question)
	for _, program := range questions {
		for _, question := range program.Questions {
			index[question.QID] = question
		}
	}

	items := make([]Item, 0)
	for _, qid := range s.subs.QIDs() {
		records := s.subs.Records(qid)
		if len(records) == 0 {
			continue
		}
		series := verdict.Series{Records: make([]verdict.Record, 0, len(records)), IsComplete: complete}
		wrongCount := 0
		for _, record := range records {
			series.Records = append(series.Records, verdict.Record{Correct: record.Correct, Time: record.Time})
			if !record.Correct {
				wrongCount++
			}
		}
		state, hint := verdict.Compute(series)
		if state == verdict.Pass {
			continue
		}
		latest := records[0]
		context := submissions.Context(records)
		progAutoID := context.ProgAutoID
		if progAutoID == 0 {
			progAutoID = latest.ProgAutoID
		}
		progID := context.ProgID
		if progID == "" {
			progID = latest.ProgID
		}
		chapterID := context.ChapterID
		if chapterID == 0 {
			chapterID = latest.ChapterID
		}
		excerpt := ""
		if question, ok := index[qid]; ok {
			excerpt = truncateExcerpt(question.Stem)
		}
		items = append(items, Item{
			QID:          qid,
			ProgAutoID:   progAutoID,
			ProgID:       progID,
			ChapterID:    chapterID,
			Excerpt:      excerpt,
			LastSubmitAt: latest.Time,
			WrongCount:   wrongCount,
			Verdict:      state,
			Hint:         hint,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].LastSubmitAt.After(items[j].LastSubmitAt) })
	return Book{
		SchemaVersion: schemaVersion,
		LastSyncedAt:  time.Now(),
		Partial:       !complete,
		FailedPages:   append([]int{}, failed...),
		Items:         items,
	}
}

func (s *Service) storeBook(book Book) {
	s.mu.Lock()
	s.book = book
	s.mu.Unlock()
	if err := writeBook(s.path, book); err != nil {
		s.logger.Warn("写入错题本缓存失败", "err", err)
	}
}

func loadBook(path string) (Book, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Book{SchemaVersion: schemaVersion, Items: []Item{}, FailedPages: []int{}}, nil
		}
		return Book{}, fmt.Errorf("读取错题本缓存: %w", err)
	}
	var book Book
	if err := json.Unmarshal(data, &book); err != nil || book.SchemaVersion != schemaVersion {
		_ = os.Rename(path, fmt.Sprintf("%s.corrupt-%d", path, time.Now().Unix()))
		return Book{SchemaVersion: schemaVersion, Items: []Item{}, FailedPages: []int{}}, nil
	}
	if book.Items == nil {
		book.Items = []Item{}
	}
	if book.FailedPages == nil {
		book.FailedPages = []int{}
	}
	return book, nil
}

func writeBook(path string, book Book) error {
	data, err := json.MarshalIndent(book, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".wrongbook-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func cloneBook(book Book) Book {
	clone := book
	clone.FailedPages = append([]int{}, book.FailedPages...)
	clone.Items = append([]Item{}, book.Items...)
	return clone
}

func truncateExcerpt(text string) string {
	const limit = 120
	runes := []rune(text)
	if len(runes) > limit {
		return string(runes[:limit]) + "..."
	}
	return text
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

