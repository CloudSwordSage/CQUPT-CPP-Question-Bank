package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// User 是平台个人信息。
type User struct {
	UID   string `json:"uid"`
	Name  string `json:"uname"`
	Role  int    `json:"role"`
	Organ string `json:"organ"`
}

// Chapter 是章节摘要。
type Chapter struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Program 是章节内的程序摘要。
type Program struct {
	ID            int    `json:"id"`
	ProgID        string `json:"progId"`
	QuestionCount int    `json:"qn"`
}

// RawQuestion 是平台返回的原始题目，HTML 尚未解析。
type RawQuestion struct {
	QID  int    `json:"qid"`
	No   int    `json:"no"`
	HTML string `json:"html"`
}

// RawProgramQuestions 是某程序下的题目列表与共享程序代码。
type RawProgramQuestions struct {
	Questions []RawQuestion `json:"qs"`
	Code      string        `json:"code"`
}

// SubmitResult 是单次答案提交响应；Right 只代表本次对错。
type SubmitResult struct {
	Right   BoolInt `json:"right"`
	Answer  string  `json:"answer"`
	Summary string  `json:"summary"`
}

// LogRow 是一条提交记录。
type LogRow struct {
	QID        int        `json:"qid"`
	ProgAutoID int        `json:"progAutoId"`
	ChapterID  int        `json:"chapterId"`
	ProgID     string     `json:"progId"`
	Time       FlexibleTime `json:"time"`
	MyAnswer   string     `json:"myAnswer"`
	Correct    BoolInt    `json:"correct"`
}

// LogData 是提交历史的一页。
type LogData struct {
	Range      LogRange  `json:"range"`
	WithAnswer bool      `json:"withAnswer"`
	Rows       []LogRow  `json:"rows"`
	Page       int       `json:"pn"`
	TotalPage  int       `json:"totalPage"`
	Total      int       `json:"total"`
}

// LogRange 是平台开放时间与统计更新时间。
type LogRange struct {
	StartDay   string `json:"startDay"`
	EndDay     string `json:"endDay"`
	UpdateTime string `json:"updateTime"`
	UpdateBy   string `json:"updateBy"`
}

// StatsRow 是章节统计行。
type StatsRow struct {
	ChapterName string  `json:"CCHAPTERNAME"`
	QuestionSum int     `json:"CQUESTIONSUM"`
	Done        int     `json:"THE_NUMBER_OF"`
	CorrectRate float64 `json:"THE_CORRECTED_RATE"`
}

// Unpracticed 是未做清单中的一条摘要。
type Unpracticed struct {
	QID        int    `json:"qid"`
	ProgAutoID int    `json:"progAutoId"`
	ProgID     string `json:"progId"`
	Excerpt    string `json:"excerpt"`
}

// StatsData 是统计接口响应；统计每日更新，不能用于最终判定。
type StatsData struct {
	StudentView bool          `json:"studentView"`
	Range       LogRange      `json:"range"`
	Chapters    []Chapter     `json:"chapters"`
	Rows        []StatsRow    `json:"rows"`
	ChapterID   int           `json:"chpId"`
	Unpracticed []Unpracticed `json:"unpracticed"`
	ChapTotal   int           `json:"chapTotal"`
	Page        int           `json:"pn"`
}

// BoolInt 兼容平台以 1/0 或 true/false 返回的布尔字段。
type BoolInt bool

// UnmarshalJSON 解析数字或布尔形式的布尔值。
func (b *BoolInt) UnmarshalJSON(data []byte) error {
	switch strings.TrimSpace(string(data)) {
	case "1", "true":
		*b = true
	case "0", "false", "null", "":
		*b = false
	default:
		return fmt.Errorf("无法解析布尔字段: %s", string(data))
	}
	return nil
}

// MarshalJSON 统一输出 true/false，便于前端绑定。
func (b BoolInt) MarshalJSON() ([]byte, error) {
	if b {
		return []byte("true"), nil
	}
	return []byte("false"), nil
}

// Bool 返回普通布尔值。
func (b BoolInt) Bool() bool { return bool(b) }

// FlexibleTime 兼容平台 "2006-01-02 15:04:05" 与 RFC3339 时间格式。
type FlexibleTime struct {
	time.Time
}

var platformTimeLayouts = []string{
	"2006-01-02 15:04:05",
	time.RFC3339,
	"2006-01-02T15:04:05",
}

// UnmarshalJSON 解析字符串时间；空字符串解析为零值。
func (t *FlexibleTime) UnmarshalJSON(data []byte) error {
	raw := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if raw == "" || raw == "null" {
		t.Time = time.Time{}
		return nil
	}
	for _, layout := range platformTimeLayouts {
		if parsed, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			t.Time = parsed
			return nil
		}
	}
	return fmt.Errorf("无法解析时间: %s", raw)
}

// MarshalJSON 输出 RFC3339 时间，零值输出 null。
func (t FlexibleTime) MarshalJSON() ([]byte, error) {
	if t.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(t.Time)
}

// RawMessage 用于在测试与诊断中保留原始响应。
func decodeData(raw json.RawMessage, out any) error {
	if out == nil || len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	return json.Unmarshal(raw, out)
}
