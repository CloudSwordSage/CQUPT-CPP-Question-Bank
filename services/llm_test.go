package services

import (
	"strings"
	"testing"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
)

func TestParseChoice(t *testing.T) {
	options := []practice.Option{
		{Key: "A", Text: "甲"},
		{Key: "B", Text: "乙"},
		{Key: "C", Text: "丙"},
		{Key: "D", Text: "丁"},
	}
	cases := []struct {
		content string
		want    string
		wantErr bool
	}{
		{content: "B", want: "B"},
		{content: "答案：c", want: "C"},
		{content: "选 D。", want: "D"},
		{content: "没有选项", wantErr: true},
		{content: "E", wantErr: true},
	}
	for _, tc := range cases {
		got, err := parseChoice(tc.content, options)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%q 应返回错误", tc.content)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("parseChoice(%q) = %q, %v，期望 %q", tc.content, got, err, tc.want)
		}
	}
	if _, err := parseChoice("B", []practice.Option{{Key: "A"}, {Key: "C"}}); err == nil {
		t.Fatal("选项范围外应返回错误")
	}
	if got, err := parseChoice("D", nil); err != nil || got != "D" {
		t.Fatalf("无选项时应允许 A-D，实际 %q, %v", got, err)
	}
}

func TestBuildQuestionPrompt(t *testing.T) {
	prompt := buildQuestionPrompt(practice.Question{
		Stem: "下列哪个是关键字？",
		Options: []practice.Option{
			{Key: "A", Text: "class"},
			{Key: "B", Text: "function"},
		},
	})
	for _, want := range []string{"下列哪个是关键字", "A. class", "B. function", "只回复一个大写字母"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("提示词缺少 %q：%s", want, prompt)
		}
	}
}
