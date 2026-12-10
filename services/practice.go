package services

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/history"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/verdict"
)

const submitWait = 500 * time.Millisecond

// QuestionState 是题目的最终判定快照。
type QuestionState struct {
	QID             int       `json:"qid"`
	Verdict         string    `json:"verdict"`
	LastTwo         []bool    `json:"lastTwo"`
	SubmissionCount int       `json:"submissionCount"`
	UpdatedAt       time.Time `json:"updatedAt"`
	Hint            string    `json:"hint"`
	SourceTime      string    `json:"sourceTime"`
}

// SubmitFeedback 是一次答题提交的完整反馈。
type SubmitFeedback struct {
	Right         bool          `json:"right"`
	CorrectAnswer string        `json:"correctAnswer"`
	Summary       string        `json:"summary"`
	State         QuestionState `json:"state"`
}

// FindQuestionResult 是通过缓存查找题目的结果。
type FindQuestionResult struct {
	Found    bool                      `json:"found"`
	Question practice.Question         `json:"question"`
	Program  practice.ProgramQuestions `json:"program"`
}

// PracticeService 提供题库浏览、答题提交与最终判定。
type PracticeService struct {
	core *Core

	submitMu   sync.Mutex
	submitting map[int]bool
}

// NewPracticeService 创建题库服务。
func NewPracticeService(core *Core) *PracticeService {
	return &PracticeService{core: core, submitting: make(map[int]bool)}
}

// ServiceName 返回服务名。
func (s *PracticeService) ServiceName() string { return "PracticeService" }

// GetChapters 返回章节列表。
func (s *PracticeService) GetChapters(forceRefresh bool) (practice.ChaptersResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := s.core.Practice.GetChapters(ctx, forceRefresh)
	if err != nil {
		return practice.ChaptersResult{}, userError(err)
	}
	return result, nil
}

// GetPrograms 返回章节内程序列表。
func (s *PracticeService) GetPrograms(chapterID int, forceRefresh bool) (practice.ProgramsResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := s.core.Practice.GetPrograms(ctx, chapterID, forceRefresh)
	if err != nil {
		return practice.ProgramsResult{}, userError(err)
	}
	return result, nil
}

// GetQuestions 返回程序代码与题目列表。
func (s *PracticeService) GetQuestions(progAutoID int, forceRefresh bool) (practice.QuestionsResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := s.core.Practice.GetQuestions(ctx, progAutoID, forceRefresh)
	if err != nil {
		return practice.QuestionsResult{}, userError(err)
	}
	return result, nil
}

// FindQuestion 在本地题目缓存中查找题目，用于历史与统计跳转。
func (s *PracticeService) FindQuestion(qid int) FindQuestionResult {
	question, program, found := s.core.Practice.FindQuestion(qid)
	return FindQuestionResult{Found: found, Question: question, Program: program}
}

// SubmitAnswer 提交答案并返回本次结果与最终判定。
//
// 同一 qid 在途时拒绝第二次提交；结果写入答案解析缓存与提交索引。
func (s *PracticeService) SubmitAnswer(qid int, answer string) (SubmitFeedback, error) {
	normalized := strings.ToUpper(strings.TrimSpace(answer))
	if len(normalized) != 1 || normalized[0] < 'A' || normalized[0] > 'D' {
		return SubmitFeedback{}, fmt.Errorf("请选择 A、B、C、D 中的一个答案")
	}
	if !s.beginSubmit(qid) {
		return SubmitFeedback{}, fmt.Errorf("该题正在提交，请稍候")
	}
	defer s.endSubmit(qid)

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	result, err := s.core.API.SubmitAnswer(ctx, qid, normalized)
	if err != nil {
		return SubmitFeedback{}, userError(err)
	}
	if err := s.core.Answers.Put(qid, result.Answer, result.Summary); err != nil {
		s.core.Logger.Warn("写入答案解析缓存失败", "qid", qid, "err", err)
	}
	submission := submissions.Submission{
		QID:      qid,
		Time:     time.Now(),
		MyAnswer: normalized,
		Correct:  result.Right.Bool(),
	}
	if _, program, found := s.core.Practice.FindQuestion(qid); found {
		submission.ProgAutoID = program.ProgramID
		submission.ProgID = program.ProgID
		submission.ChapterID = s.core.Practice.ChapterIDForProgram(program.ProgramID)
	}
	if err := s.core.Submissions.Append(submission); err != nil {
		s.core.Logger.Warn("写入提交索引失败", "qid", qid, "err", err)
	}
	if s.core.Progress != nil {
		s.core.Progress.Invalidate()
	}

	state := s.refreshVerdict(ctx, qid, true)
	return SubmitFeedback{
		Right:         result.Right.Bool(),
		CorrectAnswer: result.Answer,
		Summary:       result.Summary,
		State:         state,
	}, nil
}

// RefreshVerdict 手动刷新某题的最终判定。
func (s *PracticeService) RefreshVerdict(qid int) (QuestionState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.refreshVerdict(ctx, qid, false), nil
}

// RefreshVerdicts 批量刷新判定，供自动刷题启动时跳过已通过题目。
// 只同步最近两页历史并复用本地提交索引；历史不完整时返回 pending，不误判为通过。
func (s *PracticeService) RefreshVerdicts(qids []int) []QuestionState {
	if len(qids) == 0 {
		return []QuestionState{}
	}
	if len(qids) > 200 {
		qids = qids[:200]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if page, err := s.core.API.GetLog(ctx, 1); err == nil {
		s.mergeRows(page.Rows)
		if page.TotalPage > 1 {
			if second, secondErr := s.core.API.GetLog(ctx, 2); secondErr == nil {
				s.mergeRows(second.Rows)
			}
		}
	} else {
		s.core.Logger.Warn("批量刷新判定失败，使用本地提交索引", "err", err)
	}
	complete := s.core.Submissions.FullySynced()
	result := make([]QuestionState, 0, len(qids))
	for _, qid := range qids {
		result = append(result, stateFromRecords(qid, s.core.Submissions.Records(qid), complete, ""))
	}
	return result
}

func (s *PracticeService) beginSubmit(qid int) bool {
	s.submitMu.Lock()
	defer s.submitMu.Unlock()
	if s.submitting[qid] {
		return false
	}
	s.submitting[qid] = true
	return true
}

func (s *PracticeService) endSubmit(qid int) {
	s.submitMu.Lock()
	defer s.submitMu.Unlock()
	delete(s.submitting, qid)
}

// refreshVerdict 以本地提交索引加平台历史计算最终判定。
// requireServerEcho 为 true 时，若第一页尚未包含本次提交则等待并重试一次，
// 仍不存在则返回 pending，避免用不完整记录误判。
func (s *PracticeService) refreshVerdict(ctx context.Context, qid int, requireServerEcho bool) QuestionState {
	records := s.core.Submissions.Records(qid)
	complete := s.core.Submissions.FullySynced()

	page, err := s.core.API.GetLog(ctx, 1)
	if err != nil {
		return stateFromRecords(qid, records, complete, "平台历史暂不可用，请稍后刷新")
	}
	echoed := containsQID(page.Rows, qid)
	s.mergeRows(page.Rows)
	records = s.core.Submissions.Records(qid)
	if requireServerEcho && !echoed {
		select {
		case <-ctx.Done():
			return stateFromRecords(qid, records, complete, "提交记录同步超时，请稍后刷新")
		case <-time.After(submitWait):
		}
		if retry, retryErr := s.core.API.GetLog(ctx, 1); retryErr == nil {
			echoed = containsQID(retry.Rows, qid)
			s.mergeRows(retry.Rows)
			records = s.core.Submissions.Records(qid)
			page = retry
		}
		if !echoed {
			return stateFromRecords(qid, records, complete, "待定：提交记录尚未同步，请稍后刷新")
		}
	}

	if len(records) == 1 {
		if page.TotalPage <= 1 {
			complete = true
		} else if page.TotalPage > 1 {
			second, secondErr := s.core.API.GetLog(ctx, 2)
			if secondErr == nil {
				s.mergeRows(second.Rows)
				records = s.core.Submissions.Records(qid)
				if len(records) >= 2 || second.TotalPage <= 2 {
					complete = true
				}
			}
		}
	}
	return stateFromRecords(qid, records, complete, "")
}

func (s *PracticeService) mergeRows(rows []api.LogRow) {
	items := make([]submissions.Submission, 0, len(rows))
	for _, row := range rows {
		items = append(items, history.ToSubmission(row))
	}
	if err := s.core.Submissions.Merge(items); err != nil {
		s.core.Logger.Warn("合并提交索引失败", "err", err)
	}
}

func stateFromRecords(qid int, records []submissions.Submission, complete bool, forcedHint string) QuestionState {
	series := verdict.Series{IsComplete: complete, Records: make([]verdict.Record, 0, len(records))}
	lastTwo := make([]bool, 0, 2)
	for index, record := range records {
		series.Records = append(series.Records, verdict.Record{Correct: record.Correct, Time: record.Time})
		if index < 2 {
			lastTwo = append(lastTwo, record.Correct)
		}
	}
	state, hint := verdict.Compute(series)
	if forcedHint != "" {
		hint = forcedHint
		if strings.HasPrefix(forcedHint, "待定") {
			state = verdict.Pending
		}
	}
	sourceTime := "无记录"
	if len(records) > 0 {
		sourceTime = records[0].Time.Format("2006-01-02 15:04:05")
	}
	return QuestionState{
		QID:             qid,
		Verdict:         string(state),
		LastTwo:         lastTwo,
		SubmissionCount: len(records),
		UpdatedAt:       time.Now(),
		Hint:            hint,
		SourceTime:      sourceTime,
	}
}

func containsQID(rows []api.LogRow, qid int) bool {
	for _, row := range rows {
		if row.QID == qid {
			return true
		}
	}
	return false
}
