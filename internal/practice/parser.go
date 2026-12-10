// Package practice 负责题库数据获取与题目 HTML 解析。
package practice

import (
	"html"
	"regexp"
	"sort"
	"strings"
)

// Option 是结构化后的单个选项。
type Option struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// Question 是解析后的题目；ParseMode 为 structured 或 plain。
type Question struct {
	QID       int      `json:"qid"`
	No        int      `json:"no"`
	Stem      string   `json:"stem"`
	Options   []Option `json:"options"`
	ParseMode string   `json:"parseMode"`
	RawHTML   string   `json:"rawHtml"`
}

// ProgramQuestions 是程序代码与题目列表。
type ProgramQuestions struct {
	ProgramID int        `json:"programId"`
	ProgID    string     `json:"progId"`
	Code      string     `json:"code"`
	Questions []Question `json:"questions"`
}

// 解析常量：题目 HTML 以 <br> 分行，选项以 A. / B．/ C、 开头。
const (
	ParseModeStructured = "structured"
	ParseModePlain      = "plain"
)

var (
	breakPattern  = regexp.MustCompile(`(?i)<br\s*/?>`)
	optionPattern = regexp.MustCompile(`^[\s　]*([A-D])[\s　]*[.．、][\s　]*(.*)$`)
	tagPattern    = regexp.MustCompile(`<[^>]*>`)
)

// ParseQuestion 将平台题目 HTML 解析为题干与选项。
//
// 至少识别出两个 A-D 选项时返回 structured；否则回退为去标签纯文本，
// 并保留 RawHTML 供排查。输入为空时返回空题干，不 panic。
func ParseQuestion(qid, no int, rawHTML string) Question {
	question := Question{QID: qid, No: no, RawHTML: rawHTML, ParseMode: ParseModePlain}
	if strings.TrimSpace(rawHTML) == "" {
		return question
	}

	unescaped := html.UnescapeString(rawHTML)
	lines := splitLines(unescaped)
	if len(lines) == 0 {
		question.Stem = plainText(rawHTML)
		return question
	}

	stem := lines[0]
	options := make([]Option, 0, 4)
	for _, line := range lines[1:] {
		match := optionPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		options = append(options, Option{Key: match[1], Text: strings.TrimSpace(match[2])})
	}
	if len(options) >= 2 {
		question.Stem = stem
		question.Options = options
		question.ParseMode = ParseModeStructured
		return question
	}
	question.Stem = plainText(rawHTML)
	return question
}

func splitLines(text string) []string {
	parts := breakPattern.Split(text, -1)
	lines := make([]string, 0, len(parts))
	for _, part := range parts {
		line := strings.TrimSpace(part)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func plainText(rawHTML string) string {
	text := breakPattern.ReplaceAllString(rawHTML, "\n")
	text = tagPattern.ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	lines := strings.Split(text, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	return strings.Join(cleaned, "\n")
}

// SortQuestions 按题目序号排序，序号相同时保持原顺序。
func SortQuestions(questions []Question) {
	sort.SliceStable(questions, func(i, j int) bool {
		return questions[i].No < questions[j].No
	})
}
