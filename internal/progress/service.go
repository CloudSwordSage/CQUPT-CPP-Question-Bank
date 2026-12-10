// Package progress 按章节与程序聚合实时做题进度。
//
// 不依赖每日更新的统计接口：总题数来自章节的程序列表（qn），
// 已做与已通过数量来自本地提交索引；索引不完整时先全量同步提交历史。
package progress

import (
	"context"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/history"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/verdict"
)

const (
	syncWorkers   = 3
	retryAttempts = 3
	cacheTTL      = 60 * time.Second
)

// ChapterProgress 是单个章节的实时进度。
// CompletionRate = Done/Total，CorrectRate = Passed/Done。
type ChapterProgress struct {
	ChapterID      int     `json:"chapterId"`
	ChapterName    string  `json:"chapterName"`
	Total          int     `json:"total"`
	Done           int     `json:"done"`
	Passed         int     `json:"passed"`
	Programs       int     `json:"programs"`
	CompletionRate float64 `json:"completionRate"`
	CorrectRate    float64 `json:"correctRate"`
}

// ProgramProgress 是单个程序的实时进度。
type ProgramProgress struct {
	ProgAutoID     int     `json:"progAutoId"`
	ProgID         string  `json:"progId"`
	ChapterID      int     `json:"chapterId"`
	Total          int     `json:"total"`
	Done           int     `json:"done"`
	Passed         int     `json:"passed"`
	CompletionRate float64 `json:"completionRate"`
	CorrectRate    float64 `json:"correctRate"`
}

// Overview 是全部章节与程序的进度快照。
type Overview struct {
	Chapters     []ChapterProgress `json:"chapters"`
	Programs     []ProgramProgress `json:"programs"`
	FetchedAt    time.Time         `json:"fetchedAt"`
	LogUpdatedAt string            `json:"logUpdatedAt"`
	Partial      bool              `json:"partial"`
	FailedPages  []int             `json:"failedPages"`
	Source       string            `json:"source"`
}

// Service 负责拉取题目结构、同步提交历史并聚合进度。
// 缓存 TTL 为 60 秒；答题、历史或错题本数据变化时调用 Invalidate。
type Service struct {
	api      *api.Client
	subs     *submissions.Store
	practice *practice.Service
	logger   *slog.Logger

	loadMu sync.Mutex
	mu     sync.Mutex
	cache  *Overview
	lastLogUpdatedAt string
	ttl    time.Duration
}

// NewService 创建进度服务。
func NewService(client *api.Client, store *submissions.Store, practiceSvc *practice.Service, logger *slog.Logger) *Service {
	return &Service{
		api:      client,
		subs:     store,
		practice: practiceSvc,
		logger:   logger,
		ttl:      cacheTTL,
	}
}

// Invalidate 清除进度缓存；提交记录或程序缓存变化后调用。
func (s *Service) Invalidate() {
	s.mu.Lock()
	s.cache = nil
	s.mu.Unlock()
}

// GetOverview 返回实时进度。force 为 true 时忽略缓存并强制刷新程序与全量历史。
func (s *Service) GetOverview(ctx context.Context, force bool) (*Overview, error) {
	s.loadMu.Lock()
	defer s.loadMu.Unlock()

	s.mu.Lock()
	if !force && s.cache != nil && time.Since(s.cache.FetchedAt) < s.ttl {
		cached := cloneOverview(s.cache)
		s.mu.Unlock()
		return cached, nil
	}
	s.mu.Unlock()

	chapterResult, err := s.practice.GetChapters(ctx, force)
	if err != nil {
		return nil, err
	}
	chapters := chapterResult.Chapters
	programsByChapter := make(map[int][]api.Program, len(chapters))
	partial := chapterResult.Source.Stale
	for _, chapter := range chapters {
		result, programErr := s.practice.GetPrograms(ctx, chapter.ID, force)
		if programErr != nil {
			s.logger.Warn("加载章节程序列表失败，进度可能不完整", "chapterId", chapter.ID, "err", programErr)
			partial = true
			continue
		}
		programsByChapter[chapter.ID] = result.Programs
		if result.Source.Stale {
			partial = true
		}
	}

	logUpdatedAt := s.lastLogUpdatedAt
	failedPages := []int{}
	source := "local"
	if force || !s.subs.FullySynced() {
		totalPages, failed, updatedAt, syncErr := s.syncAllLogs(ctx)
		_ = totalPages
		if syncErr != nil {
			s.logger.Warn("全量提交历史同步失败，使用本地索引", "err", syncErr)
			partial = true
		} else {
			source = "synced"
			logUpdatedAt = updatedAt
			s.lastLogUpdatedAt = updatedAt
			failedPages = failed
			if len(failed) > 0 {
				partial = true
			}
		}
	}

	overview := s.build(chapters, programsByChapter, partial, failedPages, source, logUpdatedAt)
	overview.FetchedAt = time.Now()
	s.mu.Lock()
	s.cache = overview
	s.mu.Unlock()
	return cloneOverview(overview), nil
}

// syncAllLogs 并发拉取全部提交历史并合并到本地索引。
// 失败页不会丢弃已成功页的数据；全量成功时才标记 FullySynced。
func (s *Service) syncAllLogs(ctx context.Context) (int, []int, string, error) {
	first, err := s.api.GetLog(ctx, 1)
	if err != nil {
		return 0, nil, "", err
	}
	totalPages := first.TotalPage
	if totalPages < 1 {
		totalPages = 1
	}
	rows := make([]submissions.Submission, 0, len(first.Rows)*totalPages)
	for _, row := range first.Rows {
		rows = append(rows, history.ToSubmission(row))
	}
	failed := []int{}
	if totalPages > 1 {
		fetched, pageFailures := s.fetchLogPages(ctx, totalPages)
		rows = append(rows, fetched...)
		failed = pageFailures
	}
	if mergeErr := s.subs.Merge(rows); mergeErr != nil {
		return totalPages, failed, first.Range.UpdateTime, mergeErr
	}
	if len(failed) == 0 {
		if markErr := s.subs.SetFullySynced(true); markErr != nil {
			s.logger.Warn("标记提交索引完整失败", "err", markErr)
		}
	}
	return totalPages, failed, first.Range.UpdateTime, nil
}

type pageResult struct {
	page int
	rows []submissions.Submission
	err  error
}

func (s *Service) fetchLogPages(ctx context.Context, totalPages int) ([]submissions.Submission, []int) {
	jobs := make(chan int)
	results := make(chan pageResult, syncWorkers)
	var workers sync.WaitGroup
	workerCount := syncWorkers
	if totalPages-1 < workerCount {
		workerCount = totalPages - 1
	}
	for i := 0; i < workerCount; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for page := range jobs {
				results <- s.fetchLogPage(ctx, page)
			}
		}()
	}

	go func() {
		defer close(jobs)
		for page := 2; page <= totalPages; page++ {
			select {
			case <-ctx.Done():
				return
			case jobs <- page:
			}
		}
	}()
	go func() {
		workers.Wait()
		close(results)
	}()

	fetched := make([]submissions.Submission, 0)
	failed := make([]int, 0)
	for result := range results {
		if result.err != nil {
			s.logger.Warn("提交历史页同步失败", "page", result.page, "err", result.err)
			failed = append(failed, result.page)
			continue
		}
		fetched = append(fetched, result.rows...)
	}
	if ctx.Err() != nil {
		// 取消时未入队的页没有结果，按失败处理，保留已完成页的数据。
		seen := make(map[int]bool, len(failed))
		for _, page := range failed {
			seen[page] = true
		}
		for page := 2; page <= totalPages; page++ {
			if !seen[page] {
				failed = append(failed, page)
			}
		}
	}
	sort.Ints(failed)
	return fetched, failed
}

func (s *Service) fetchLogPage(ctx context.Context, page int) pageResult {
	var lastErr error
	for attempt := 0; attempt < retryAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return pageResult{page: page, err: ctx.Err()}
			case <-time.After(time.Duration(attempt) * 300 * time.Millisecond):
			}
		}
		data, err := s.api.GetLog(ctx, page)
		if err == nil {
			rows := make([]submissions.Submission, 0, len(data.Rows))
			for _, row := range data.Rows {
				rows = append(rows, history.ToSubmission(row))
			}
			return pageResult{page: page, rows: rows}
		}
		lastErr = err
	}
	return pageResult{page: page, err: lastErr}
}

func (s *Service) build(
	chapters []api.Chapter,
	programsByChapter map[int][]api.Program,
	partial bool,
	failedPages []int,
	source string,
	logUpdatedAt string,
) *Overview {
	chapterMap := make(map[int]*ChapterProgress, len(chapters))
	programMap := make(map[int]*ProgramProgress)
	chapterOrder := make([]int, 0, len(chapters))
	programOrder := make([]int, 0)

	for _, chapter := range chapters {
		entry := &ChapterProgress{ChapterID: chapter.ID, ChapterName: chapter.Name}
		chapterMap[chapter.ID] = entry
		chapterOrder = append(chapterOrder, chapter.ID)
		for _, program := range programsByChapter[chapter.ID] {
			entry.Total += program.QuestionCount
			entry.Programs++
			programEntry := &ProgramProgress{
				ProgAutoID: program.ID,
				ProgID:     program.ProgID,
				ChapterID:  chapter.ID,
				Total:      program.QuestionCount,
			}
			programMap[program.ID] = programEntry
			programOrder = append(programOrder, program.ID)
		}
	}

	progChapter := make(map[int]int, len(programMap))
	for _, program := range programMap {
		progChapter[program.ProgAutoID] = program.ChapterID
	}

	complete := s.subs.FullySynced()
	for _, qid := range s.subs.QIDs() {
		records := s.subs.Records(qid)
		if len(records) == 0 {
			continue
		}
		latest := records[0]
		context := submissions.Context(records)
		chapterID := context.ChapterID
		if context.ChapterID == 0 {
			chapterID = latest.ChapterID
		}
		if _, ok := chapterMap[chapterID]; !ok {
			chapterID = progChapter[context.ProgAutoID]
		}
		state := verdictFor(records, complete)

		if chapter, ok := chapterMap[chapterID]; ok {
			chapter.Done++
			if state == verdict.Pass {
				chapter.Passed++
			}
		}
		if program, ok := programMap[context.ProgAutoID]; ok {
			program.Done++
			if state == verdict.Pass {
				program.Passed++
			}
		}
	}

	chaptersResult := make([]ChapterProgress, 0, len(chapterOrder))
	for _, id := range chapterOrder {
		entry := chapterMap[id]
		entry.CompletionRate = ratio(entry.Done, entry.Total)
		entry.CorrectRate = ratio(entry.Passed, entry.Done)
		chaptersResult = append(chaptersResult, *entry)
	}
	programsResult := make([]ProgramProgress, 0, len(programOrder))
	for _, id := range programOrder {
		entry := programMap[id]
		entry.CompletionRate = ratio(entry.Done, entry.Total)
		entry.CorrectRate = ratio(entry.Passed, entry.Done)
		programsResult = append(programsResult, *entry)
	}
	if failedPages == nil {
		failedPages = []int{}
	}
	return &Overview{
		Chapters:     chaptersResult,
		Programs:     programsResult,
		LogUpdatedAt: logUpdatedAt,
		Partial:      partial,
		FailedPages:  append([]int{}, failedPages...),
		Source:       source,
	}
}

func verdictFor(records []submissions.Submission, complete bool) verdict.Verdict {
	series := verdict.Series{IsComplete: complete, Records: make([]verdict.Record, 0, len(records))}
	for _, record := range records {
		series.Records = append(series.Records, verdict.Record{Correct: record.Correct, Time: record.Time})
	}
	state, _ := verdict.Compute(series)
	return state
}

func ratio(numerator, denominator int) float64 {
	if denominator <= 0 || numerator <= 0 {
		return 0
	}
	value := float64(numerator) / float64(denominator)
	if value > 1 {
		return 1
	}
	return value
}

func cloneOverview(source *Overview) *Overview {
	clone := *source
	clone.Chapters = append([]ChapterProgress{}, source.Chapters...)
	clone.Programs = append([]ProgramProgress{}, source.Programs...)
	clone.FailedPages = append([]int{}, source.FailedPages...)
	return &clone
}
