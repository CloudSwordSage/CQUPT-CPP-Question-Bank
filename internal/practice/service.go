package practice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/cache"
)

// Source 描述数据的来源与新鲜度。
type Source struct {
	FromCache bool      `json:"fromCache"`
	Stale     bool      `json:"stale"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// ChaptersResult 是章节列表及来源信息。
type ChaptersResult struct {
	Source   Source        `json:"source"`
	Chapters []api.Chapter `json:"chapters"`
}

// ProgramsResult 是程序列表及来源信息。
type ProgramsResult struct {
	Source    Source        `json:"source"`
	ChapterID int           `json:"chapterId"`
	Programs  []api.Program `json:"programs"`
}

// QuestionsResult 是题目列表、程序代码及来源信息。
type QuestionsResult struct {
	Source  Source           `json:"source"`
	Program ProgramQuestions `json:"program"`
}

// Service 组合平台接口与本地缓存，提供题库浏览用例。
type Service struct {
	api    *api.Client
	cache  *cache.Store
	logger *slog.Logger
}

// NewService 创建题库服务。
func NewService(client *api.Client, store *cache.Store, logger *slog.Logger) *Service {
	return &Service{api: client, cache: store, logger: logger}
}

// GetChapters 返回章节列表。force 为 true 时忽略未过期缓存。
// 网络失败时若存在过期缓存，返回过期缓存并标记 Stale。
func (s *Service) GetChapters(ctx context.Context, force bool) (ChaptersResult, error) {
	const key = "chapters"
	entry, hasEntry, fresh, err := readCache[[]api.Chapter](s.cache, key)
	if err != nil {
		return ChaptersResult{}, err
	}
	if hasEntry && fresh && !force {
		return ChaptersResult{Source: sourceFromCache(entry.FetchedAt), Chapters: entry.Data}, nil
	}

	chapters, err := s.api.GetChapters(ctx)
	if err != nil {
		if hasEntry {
			s.logger.Warn("章节请求失败，使用过期缓存", "err", err)
			return ChaptersResult{Source: sourceStale(entry.FetchedAt), Chapters: entry.Data}, nil
		}
		return ChaptersResult{}, err
	}
	if chapters == nil {
		chapters = []api.Chapter{}
	}
	if writeErr := cache.Write(s.cache, key, s.api.BaseURL()+"/api/practice/chapters", chapters); writeErr != nil {
		s.logger.Warn("写入章节缓存失败", "err", writeErr)
	}
	return ChaptersResult{Source: Source{FetchedAt: time.Now()}, Chapters: chapters}, nil
}

// GetPrograms 返回章节内程序列表。
func (s *Service) GetPrograms(ctx context.Context, chapterID int, force bool) (ProgramsResult, error) {
	key := "programs-" + strconv.Itoa(chapterID)
	entry, hasEntry, fresh, err := readCache[[]api.Program](s.cache, key)
	if err != nil {
		return ProgramsResult{}, err
	}
	if hasEntry && fresh && !force {
		return ProgramsResult{Source: sourceFromCache(entry.FetchedAt), ChapterID: chapterID, Programs: entry.Data}, nil
	}

	programs, err := s.api.GetPrograms(ctx, chapterID)
	if err != nil {
		if hasEntry {
			s.logger.Warn("程序列表请求失败，使用过期缓存", "chapterId", chapterID, "err", err)
			return ProgramsResult{Source: sourceStale(entry.FetchedAt), ChapterID: chapterID, Programs: entry.Data}, nil
		}
		return ProgramsResult{}, err
	}
	if programs == nil {
		programs = []api.Program{}
	}
	sourceURL := fmt.Sprintf("%s/api/practice/progs?chapter=%d", s.api.BaseURL(), chapterID)
	if writeErr := cache.Write(s.cache, key, sourceURL, programs); writeErr != nil {
		s.logger.Warn("写入程序缓存失败", "err", writeErr)
	}
	return ProgramsResult{Source: Source{FetchedAt: time.Now()}, ChapterID: chapterID, Programs: programs}, nil
}

// GetQuestions 返回程序代码与解析后的题目列表。
func (s *Service) GetQuestions(ctx context.Context, progAutoID int, force bool) (QuestionsResult, error) {
	key := "questions-" + strconv.Itoa(progAutoID)
	entry, hasEntry, fresh, err := readCache[ProgramQuestions](s.cache, key)
	if err != nil {
		return QuestionsResult{}, err
	}
	if hasEntry && fresh && !force {
		return QuestionsResult{Source: sourceFromCache(entry.FetchedAt), Program: entry.Data}, nil
	}

	raw, err := s.api.GetQuestions(ctx, progAutoID)
	if err != nil {
		if hasEntry {
			s.logger.Warn("题目请求失败，使用过期缓存", "progAutoId", progAutoID, "err", err)
			return QuestionsResult{Source: sourceStale(entry.FetchedAt), Program: entry.Data}, nil
		}
		return QuestionsResult{}, err
	}
	program := ProgramQuestions{
		ProgramID: progAutoID,
		ProgID:    s.lookupProgID(progAutoID),
		Code:      raw.Code,
		Questions: make([]Question, 0, len(raw.Questions)),
	}
	for _, item := range raw.Questions {
		program.Questions = append(program.Questions, ParseQuestion(item.QID, item.No, item.HTML))
	}
	SortQuestions(program.Questions)
	sourceURL := fmt.Sprintf("%s/api/practice/questions?prog=%d", s.api.BaseURL(), progAutoID)
	if writeErr := cache.Write(s.cache, key, sourceURL, program); writeErr != nil {
		s.logger.Warn("写入题目缓存失败", "err", writeErr)
	}
	return QuestionsResult{Source: Source{FetchedAt: time.Now()}, Program: program}, nil
}

// FindQuestion 在题目缓存中按 qid 查找题目及其所属程序。
func (s *Service) FindQuestion(qid int) (Question, ProgramQuestions, bool) {
	keys, err := s.cache.Keys()
	if err != nil {
		return Question{}, ProgramQuestions{}, false
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !strings.HasPrefix(key, "questions-") {
			continue
		}
		entry, _, _, readErr := readCache[ProgramQuestions](s.cache, key)
		if readErr != nil {
			continue
		}
		for _, question := range entry.Data.Questions {
			if question.QID == qid {
				return question, entry.Data, true
			}
		}
	}
	return Question{}, ProgramQuestions{}, false
}

// CachedPrograms 返回缓存中的所有程序题目，供导出与错题摘要使用。
func (s *Service) CachedPrograms() []ProgramQuestions {
	keys, err := s.cache.Keys()
	if err != nil {
		return nil
	}
	result := make([]ProgramQuestions, 0, len(keys))
	for _, key := range keys {
		if !strings.HasPrefix(key, "questions-") {
			continue
		}
		entry, _, _, readErr := readCache[ProgramQuestions](s.cache, key)
		if readErr != nil {
			continue
		}
		result = append(result, entry.Data)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ProgramID < result[j].ProgramID })
	return result
}

// CachedProgramIDs 返回章节缓存中的程序自动 ID 列表，供导出收集使用。
func (s *Service) CachedProgramIDs(chapterID int) []int {
	entry, hasEntry, _, err := readCache[[]api.Program](s.cache, "programs-"+strconv.Itoa(chapterID))
	if err != nil || !hasEntry {
		return nil
	}
	ids := make([]int, 0, len(entry.Data))
	for _, program := range entry.Data {
		ids = append(ids, program.ID)
	}
	return ids
}

// CachedChapters 返回章节缓存，供导出标题与题目缓存可用性提示使用。
func (s *Service) CachedChapters() []api.Chapter {
	entry, hasEntry, _, err := readCache[[]api.Chapter](s.cache, "chapters")
	if err != nil || !hasEntry {
		return nil
	}
	return entry.Data
}

// CachedProgramsInChapter 返回章节内的题目缓存，导出当前章节时使用。
func (s *Service) CachedProgramsInChapter(chapterID int) []ProgramQuestions {
	ids := s.CachedProgramIDs(chapterID)
	if len(ids) == 0 {
		return nil
	}
	wanted := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}
	result := make([]ProgramQuestions, 0, len(ids))
	for _, program := range s.CachedPrograms() {
		if _, ok := wanted[program.ProgramID]; ok {
			result = append(result, program)
		}
	}
	return result
}

// ChapterIDForProgram 返回程序所属章节 ID；程序缓存缺失时返回 0。
func (s *Service) ChapterIDForProgram(progAutoID int) int {
	keys, err := s.cache.Keys()
	if err != nil {
		return 0
	}
	for _, key := range keys {
		if !strings.HasPrefix(key, "programs-") {
			continue
		}
		chapterID, err := strconv.Atoi(strings.TrimPrefix(key, "programs-"))
		if err != nil {
			continue
		}
		entry, _, _, readErr := readCache[[]api.Program](s.cache, key)
		if readErr != nil {
			continue
		}
		for _, program := range entry.Data {
			if program.ID == progAutoID {
				return chapterID
			}
		}
	}
	return 0
}

func (s *Service) lookupProgID(progAutoID int) string {
	keys, err := s.cache.Keys()
	if err != nil {
		return ""
	}
	for _, key := range keys {
		if !strings.HasPrefix(key, "programs-") {
			continue
		}
		entry, _, _, readErr := readCache[[]api.Program](s.cache, key)
		if readErr != nil {
			continue
		}
		for _, program := range entry.Data {
			if program.ID == progAutoID {
				return program.ProgID
			}
		}
	}
	return ""
}

// readCache 读取缓存；hasEntry 表示磁盘上存在可降级使用的数据，
// fresh 表示数据未过期。损坏与版本不兼容由缓存层处理为 ErrNotFound。
func readCache[T any](store *cache.Store, key string) (entry cache.Entry[T], hasEntry, fresh bool, err error) {
	entry, err = cache.Read[T](store, key)
	switch {
	case err == nil:
		return entry, true, true, nil
	case errors.Is(err, cache.ErrExpired):
		return entry, true, false, nil
	case errors.Is(err, cache.ErrNotFound):
		return cache.Entry[T]{}, false, false, nil
	default:
		return cache.Entry[T]{}, false, false, err
	}
}

func sourceFromCache(fetchedAt time.Time) Source {
	return Source{FromCache: true, FetchedAt: fetchedAt}
}

func sourceStale(fetchedAt time.Time) Source {
	return Source{FromCache: true, Stale: true, FetchedAt: fetchedAt}
}
