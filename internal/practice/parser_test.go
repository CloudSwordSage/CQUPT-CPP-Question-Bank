package practice

import (
	"strings"
	"testing"
)

const sampleHTML = "程序分配几个变量存储空间：<br />A.　0<br />B.　1<br />C.　2<br />D.　3"

func TestParseQuestion(t *testing.T) {
	cases := []struct {
		name        string
		input       string
		wantMode    string
		wantOptions int
		wantStem    string
		wantOptionA string
	}{
		{
			name:        "TC-PARSE-01 标准样例",
			input:       sampleHTML,
			wantMode:    ParseModeStructured,
			wantOptions: 4,
			wantStem:    "程序分配几个变量存储空间：",
			wantOptionA: "0",
		},
		{
			name:        "TC-PARSE-02 全角句点",
			input:       "题干：<br />A．甲<br />B．乙",
			wantMode:    ParseModeStructured,
			wantOptions: 2,
			wantStem:    "题干：",
			wantOptionA: "甲",
		},
		{
			name:        "TC-PARSE-03 顿号",
			input:       "题干：<br />A、甲<br />B、乙",
			wantMode:    ParseModeStructured,
			wantOptions: 2,
			wantStem:    "题干：",
			wantOptionA: "甲",
		},
		{
			name:        "TC-PARSE-04 全角空格",
			input:       "题干：<br />A.　 甲　 <br />B.　乙",
			wantMode:    ParseModeStructured,
			wantOptions: 2,
			wantStem:    "题干：",
			wantOptionA: "甲",
		},
		{
			name:        "TC-PARSE-05 只有题干",
			input:       "只有一个题干，没有选项",
			wantMode:    ParseModePlain,
			wantOptions: 0,
			wantStem:    "只有一个题干，没有选项",
		},
		{
			name:        "TC-PARSE-06 HTML 实体",
			input:       "a &lt; b 是否成立？<br />A. 成立<br />B. 不成立",
			wantMode:    ParseModeStructured,
			wantOptions: 2,
			wantStem:    "a < b 是否成立？",
			wantOptionA: "成立",
		},
		{
			name:        "TC-PARSE-07 空字符串",
			input:       "",
			wantMode:    ParseModePlain,
			wantOptions: 0,
			wantStem:    "",
		},
		{
			name:        "TC-PARSE-08 超过 D 的选项",
			input:       "题干：<br />A. 甲<br />B. 乙<br />C. 丙<br />D. 丁<br />E. 戊",
			wantMode:    ParseModeStructured,
			wantOptions: 4,
			wantStem:    "题干：",
			wantOptionA: "甲",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			question := ParseQuestion(1, 1, testCase.input)
			if question.ParseMode != testCase.wantMode {
				t.Fatalf("ParseMode = %s, want %s", question.ParseMode, testCase.wantMode)
			}
			if len(question.Options) != testCase.wantOptions {
				t.Fatalf("Options = %d, want %d", len(question.Options), testCase.wantOptions)
			}
			if question.Stem != testCase.wantStem {
				t.Fatalf("Stem = %q, want %q", question.Stem, testCase.wantStem)
			}
			if testCase.wantOptions > 0 && question.Options[0].Text != testCase.wantOptionA {
				t.Fatalf("Option A = %q, want %q", question.Options[0].Text, testCase.wantOptionA)
			}
			if question.RawHTML != testCase.input {
				t.Fatal("RawHTML 应保留原始内容")
			}
		})
	}
}

func TestParseQuestionPlainFallback(t *testing.T) {
	question := ParseQuestion(2, 3, "第一行<br />第二行<br />第三行")
	if question.ParseMode != ParseModePlain {
		t.Fatalf("ParseMode = %s, want plain", question.ParseMode)
	}
	if strings.Contains(question.Stem, "<br") {
		t.Fatalf("纯文本回退仍包含标签: %q", question.Stem)
	}
}

func TestSortQuestions(t *testing.T) {
	questions := []Question{{QID: 3, No: 3}, {QID: 1, No: 1}, {QID: 2, No: 2}}
	SortQuestions(questions)
	for index, question := range questions {
		if question.No != index+1 {
			t.Fatalf("排序结果错误: %+v", questions)
		}
	}
}
