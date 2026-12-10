// Package exporter 组装并原子写入 Markdown / JSON 导出文件。
//
// 未捕获的正确答案在 Markdown 中标注"未获取"，在 JSON 中为 null，
// 不虚构答案，也不为获取答案额外提交请求。
package exporter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/verdict"
)

const schemaVersion = 1

// Format 是导出格式。
type Format string

const (
	FormatMarkdown Format = "markdown"
	FormatJSON     Format = "json"
)

// Record 是导出的单题数据。
type Record struct {
	QID            int               `json:"qid"`
	No             int               `json:"no"`
	ProgID         string            `json:"progId"`
	ChapterID      int               `json:"chapterId"`
	Stem           string            `json:"stem"`
	Options        []practice.Option `json:"options"`
	Code           string            `json:"code"`
	MyAnswer       string            `json:"myAnswer"`
	Verdict        verdict.Verdict   `json:"verdict"`
	VerdictHint    string            `json:"verdictHint"`
	CorrectAnswer  *string           `json:"correctAnswer"`
	Summary        *string           `json:"summary"`
	AnswerCaptured bool              `json:"answerCaptured"`
	LastSubmitAt   *time.Time        `json:"lastSubmitAt"`
}

// Document 是导出的完整内容。
type Document struct {
	SchemaVersion int       `json:"schemaVersion"`
	ExportedAt    time.Time `json:"exportedAt"`
	Scope         string    `json:"scope"`
	Title         string    `json:"title"`
	Items         []Record  `json:"items"`
}

// BuildMarkdown 生成设计约定的 Markdown 结构。
func BuildMarkdown(document Document) string {
	var builder strings.Builder
	builder.WriteString("# CQUPT C++ 题库导出\n\n")
	builder.WriteString("- 范围：" + document.Title + "\n")
	builder.WriteString("- 导出时间：" + document.ExportedAt.Format("2006-01-02 15:04") + "\n")
	builder.WriteString("- 题目数：" + fmt.Sprint(len(document.Items)) + "\n\n")
	for _, item := range document.Items {
		builder.WriteString("## " + displayProgID(item) + " / 第 " + fmt.Sprint(item.No) + " 题\n\n")
		builder.WriteString("- 状态：" + verdictText(item.Verdict, item.VerdictHint) + "\n")
		builder.WriteString("- 我的答案：" + emptyAs(item.MyAnswer, "未提交") + "\n")
		if item.AnswerCaptured && item.CorrectAnswer != nil {
			builder.WriteString("- 正确答案：" + *item.CorrectAnswer + "\n")
		} else {
			builder.WriteString("- 正确答案：未获取\n")
		}
		if item.Summary != nil && *item.Summary != "" {
			builder.WriteString("- 解析：" + *item.Summary + "\n")
		} else {
			builder.WriteString("- 解析：未获取\n")
		}
		builder.WriteString("\n### 题干\n\n" + item.Stem + "\n\n")
		builder.WriteString("### 选项\n\n")
		if len(item.Options) == 0 {
			builder.WriteString("（无结构化选项）\n")
		} else {
			for _, option := range item.Options {
				builder.WriteString("- " + option.Key + ". " + option.Text + "\n")
			}
		}
		builder.WriteString("\n### 程序代码\n\n")
		if item.Code == "" {
			builder.WriteString("（无程序代码）\n\n")
		} else {
			fence := "```"
			if strings.Contains(item.Code, "```") {
				fence = "````"
			}
			builder.WriteString(fence + "cpp\n" + item.Code + "\n" + fence + "\n\n")
		}
	}
	return builder.String()
}

// BuildJSON 生成格式化 JSON，字段与设计文档一致。
func BuildJSON(document Document) ([]byte, error) {
	return json.MarshalIndent(document, "", "  ")
}

// WriteAtomic 使用临时文件加同目录重命名写入，避免半写文件。
func WriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建导出目录: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".export-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时导出文件: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("写入导出文件: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("同步导出文件: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("关闭导出文件: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("替换导出文件: %w", err)
	}
	return nil
}

func displayProgID(item Record) string {
	if item.ProgID != "" {
		return item.ProgID
	}
	return fmt.Sprintf("qid-%d", item.QID)
}

func verdictText(state verdict.Verdict, hint string) string {
	if hint != "" {
		return hint
	}
	switch state {
	case verdict.Pass:
		return "已通过"
	case verdict.Fail:
		return "未通过"
	default:
		return "待定"
	}
}

func emptyAs(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
