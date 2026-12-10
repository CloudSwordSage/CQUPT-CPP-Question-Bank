package services

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/exporter"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/verdict"
)

// ExportRequest 是前端的导出参数。
type ExportRequest struct {
	Scope     string `json:"scope"`     // chapter | wrongbook | all
	Format    string `json:"format"`    // markdown | json
	ChapterID int    `json:"chapterId"` // scope=chapter 时必填
}

// ExportResult 是导出结果；用户取消对话框时 Canceled 为 true。
type ExportResult struct {
	Path      string `json:"path"`
	ItemCount int    `json:"itemCount"`
	Skipped   int    `json:"skipped"`
	Canceled  bool   `json:"canceled"`
}

// ExportService 组装导出内容并弹出系统保存对话框。
type ExportService struct {
	core *Core
}

// NewExportService 创建导出服务。
func NewExportService(core *Core) *ExportService {
	return &ExportService{core: core}
}

// ServiceName 返回服务名。
func (s *ExportService) ServiceName() string { return "ExportService" }

type exportCandidate struct {
	question  practice.Question
	program   practice.ProgramQuestions
	chapterID int
	skipped   bool
}

// Export 按范围与格式导出题目、我的答案与最终判定。
func (s *ExportService) Export(request ExportRequest) (ExportResult, error) {
	format, err := parseFormat(request.Format)
	if err != nil {
		return ExportResult{}, err
	}
	candidates, scope, title, skipped, err := s.collect(request)
	if err != nil {
		return ExportResult{}, err
	}
	if len(candidates) == 0 {
		return ExportResult{}, fmt.Errorf("没有可导出的题目缓存，请先浏览对应题目")
	}
	document := exporter.Document{
		SchemaVersion: 1,
		ExportedAt:    time.Now(),
		Scope:         scope,
		Title:         title,
		Items:         s.buildRecords(candidates),
	}

	var payload []byte
	extension := ".json"
	filterName := "JSON 文件"
	pattern := "*.json"
	if format == exporter.FormatMarkdown {
		payload = []byte(exporter.BuildMarkdown(document))
		extension = ".md"
		filterName = "Markdown 文件"
		pattern = "*.md"
	} else {
		payload, err = exporter.BuildJSON(document)
		if err != nil {
			return ExportResult{}, fmt.Errorf("生成 JSON 失败: %w", err)
		}
	}

	if s.core.App == nil {
		return ExportResult{}, fmt.Errorf("应用尚未就绪，无法打开保存对话框")
	}
	defaultName := fmt.Sprintf("cqupt-qb-%s-%s%s", scopeLabel(scope), time.Now().Format("20060102"), extension)
	path, err := s.core.App.Dialog.SaveFile().
		SetFilename(defaultName).
		AddFilter(filterName, pattern).
		PromptForSingleSelection()
	if err != nil {
		return ExportResult{}, fmt.Errorf("无法打开保存对话框: %w", err)
	}
	if strings.TrimSpace(path) == "" {
		return ExportResult{Canceled: true}, nil
	}
	if filepath.Ext(path) == "" {
		path += extension
	}
	if err := exporter.WriteAtomic(path, payload); err != nil {
		return ExportResult{}, fmt.Errorf("无法写入 %s: %w", path, err)
	}
	return ExportResult{Path: path, ItemCount: len(document.Items), Skipped: skipped}, nil
}

func parseFormat(raw string) (exporter.Format, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "markdown", "md":
		return exporter.FormatMarkdown, nil
	case "json":
		return exporter.FormatJSON, nil
	default:
		return "", fmt.Errorf("不支持的导出格式: %s", raw)
	}
}

func (s *ExportService) collect(request ExportRequest) ([]exportCandidate, string, string, int, error) {
	switch strings.ToLower(strings.TrimSpace(request.Scope)) {
	case "chapter":
		if request.ChapterID <= 0 {
			return nil, "", "", 0, fmt.Errorf("导出当前章节需要指定章节 ID")
		}
		programs := s.core.Practice.CachedProgramsInChapter(request.ChapterID)
		if len(programs) == 0 {
			return nil, "", "", 0, fmt.Errorf("当前章节没有题目缓存，请先浏览章节与程序")
		}
		candidates := make([]exportCandidate, 0)
		for _, program := range programs {
			for _, question := range program.Questions {
				candidates = append(candidates, exportCandidate{question: question, program: program, chapterID: request.ChapterID})
			}
		}
		return candidates, fmt.Sprintf("chapter:%d", request.ChapterID), s.chapterName(request.ChapterID), 0, nil

	case "wrongbook":
		book := s.core.WrongBook.List()
		if len(book.Items) == 0 {
			return nil, "", "", 0, fmt.Errorf("错题本为空，请先同步错题本")
		}
		candidates := make([]exportCandidate, 0, len(book.Items))
		skipped := 0
		for _, item := range book.Items {
			question, program, found := s.core.Practice.FindQuestion(item.QID)
			if !found {
				skipped++
				continue
			}
			candidates = append(candidates, exportCandidate{
				question:  question,
				program:   program,
				chapterID: item.ChapterID,
			})
		}
		if len(candidates) == 0 {
			return nil, "", "", skipped, fmt.Errorf("错题本中的题目尚未缓存，请先浏览对应题目后再导出")
		}
		return candidates, "wrongbook", "错题本", skipped, nil

	case "all":
		programs := s.core.Practice.CachedPrograms()
		if len(programs) == 0 {
			return nil, "", "", 0, fmt.Errorf("本地没有题目缓存，请先浏览题目")
		}
		candidates := make([]exportCandidate, 0)
		for _, program := range programs {
			for _, question := range program.Questions {
				candidates = append(candidates, exportCandidate{question: question, program: program})
			}
		}
		return candidates, "all", "全部已缓存", 0, nil

	default:
		return nil, "", "", 0, fmt.Errorf("不支持的导出范围: %s", request.Scope)
	}
}

func (s *ExportService) buildRecords(candidates []exportCandidate) []exporter.Record {
	records := make([]exporter.Record, 0, len(candidates))
	complete := s.core.Submissions.FullySynced()
	for _, candidate := range candidates {
		qid := candidate.question.QID
		history := s.core.Submissions.Records(qid)
		state, hint := computeVerdict(history, complete)
		record := exporter.Record{
			QID:         qid,
			No:          candidate.question.No,
			ProgID:      candidate.program.ProgID,
			ChapterID:   candidate.chapterID,
			Stem:        candidate.question.Stem,
			Options:     candidate.question.Options,
			Code:        candidate.program.Code,
			Verdict:     state,
			VerdictHint: hint,
		}
		if len(history) > 0 {
			latest := history[0]
			record.MyAnswer = latest.MyAnswer
			record.LastSubmitAt = &latest.Time
			if record.ChapterID == 0 {
				record.ChapterID = latest.ChapterID
			}
			if record.ProgID == "" {
				record.ProgID = latest.ProgID
			}
		}
		if answer, ok := s.core.Answers.Get(qid); ok {
			correct := answer.Answer
			summary := answer.Summary
			record.CorrectAnswer = &correct
			record.Summary = &summary
			record.AnswerCaptured = true
		}
		records = append(records, record)
	}
	return records
}

func computeVerdict(records []submissions.Submission, complete bool) (verdict.Verdict, string) {
	series := verdict.Series{IsComplete: complete, Records: make([]verdict.Record, 0, len(records))}
	for _, record := range records {
		series.Records = append(series.Records, verdict.Record{Correct: record.Correct, Time: record.Time})
	}
	return verdict.Compute(series)
}

func (s *ExportService) chapterName(chapterID int) string {
	for _, chapter := range s.core.Practice.CachedChapters() {
		if chapter.ID == chapterID {
			return chapter.Name
		}
	}
	return fmt.Sprintf("章节 %d", chapterID)
}

func scopeLabel(scope string) string {
	if strings.HasPrefix(scope, "chapter:") {
		return "chapter-" + strings.TrimPrefix(scope, "chapter:")
	}
	return scope
}
