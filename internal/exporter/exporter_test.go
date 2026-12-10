package exporter

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func sampleDocument() Document {
	answer := "D"
	summary := "程序为每个变量分配 1 存储空间"
	return Document{
		SchemaVersion: 1,
		ExportedAt:    time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local),
		Scope:         "chapter:341",
		Title:         "程序设计-01章",
		Items: []Record{
			{
				QID:           22690,
				No:            1,
				ProgID:        "ch001_001",
				ChapterID:     341,
				Stem:          "程序分配几个变量存储空间：",
				Code:          "#include <iostream>\nint main() { return 0; }",
				MyAnswer:      "D",
				Verdict:       "pass",
				VerdictHint:   "已通过",
				CorrectAnswer: &answer,
				Summary:       &summary,
				AnswerCaptured: true,
			},
			{
				QID:      22691,
				No:       2,
				ProgID:   "ch001_001",
				ChapterID: 341,
				Stem:     "未捕获答案的题目",
				MyAnswer: "A",
				Verdict:  "fail",
			},
		},
	}
}

func TestBuildMarkdown(t *testing.T) {
	markdown := BuildMarkdown(sampleDocument())
	checks := []string{
		"# CQUPT C++ 题库导出",
		"- 范围：程序设计-01章",
		"- 题目数：2",
		"## ch001_001 / 第 1 题",
		"- 状态：已通过",
		"- 正确答案：D",
		"- 解析：程序为每个变量分配 1 存储空间",
		"### 题干",
		"### 选项",
		"### 程序代码",
		"```cpp",
	}
	for _, check := range checks {
		if !strings.Contains(markdown, check) {
			t.Fatalf("Markdown 缺少 %q", check)
		}
	}
	if !strings.Contains(markdown, "正确答案：未获取") {
		t.Fatal("未捕获答案应标注未获取")
	}
}

func TestBuildJSON(t *testing.T) {
	data, err := BuildJSON(sampleDocument())
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	items, ok := parsed["items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("items 字段错误: %v", parsed["items"])
	}
	second := items[1].(map[string]any)
	if second["correctAnswer"] != nil || second["answerCaptured"] != false {
		t.Fatalf("未捕获答案的 JSON 字段错误: %+v", second)
	}
}

func TestEmptyDocument(t *testing.T) {
	document := Document{SchemaVersion: 1, ExportedAt: time.Now(), Scope: "all", Title: "全部已缓存", Items: []Record{}}
	markdown := BuildMarkdown(document)
	if !strings.Contains(markdown, "- 题目数：0") {
		t.Fatal("空范围应生成合法文档")
	}
	data, err := BuildJSON(document)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"items": []`) {
		t.Fatalf("空 JSON 错误: %s", data)
	}
}

func TestWriteAtomic(t *testing.T) {
	path := t.TempDir() + "/export.md"
	if err := WriteAtomic(path, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "hello" {
		t.Fatalf("写入结果错误: %v %q", err, data)
	}
}
