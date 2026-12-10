package verdict

import (
	"testing"
	"time"
)

func records(values ...bool) []Record {
	result := make([]Record, 0, len(values))
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	for index, value := range values {
		result = append(result, Record{Correct: value, Time: base.Add(time.Duration(-index) * time.Minute)})
	}
	return result
}

func TestCompute(t *testing.T) {
	cases := []struct {
		name     string
		records  []bool
		complete bool
		want     Verdict
	}{
		{"TC-VERD-01 首次答对", []bool{true}, true, Pass},
		{"TC-VERD-02 最近一次错误", []bool{false}, true, Fail},
		{"TC-VERD-03 连续两次正确", []bool{true, true}, true, Pass},
		{"TC-VERD-04 答错后答对一次", []bool{true, false}, true, Fail},
		{"TC-VERD-05 报告案例3", []bool{true, false, true}, true, Fail},
		{"TC-VERD-06 报告案例4", []bool{true, false, true, false}, true, Fail},
		{"TC-VERD-07 报告案例5", []bool{true, true, false, true, false}, true, Pass},
		{"TC-VERD-08 单条且不完整", []bool{true}, false, Pending},
		{"TC-VERD-09 不完整但已见错误", []bool{true, false}, false, Fail},
		{"TC-VERD-10 连续两次正确且不完整", []bool{true, true}, false, Pass},
		{"TC-VERD-11 无记录", []bool{}, true, Pending},
		{"TC-VERD-12 最近正确前一条错误", []bool{false, true}, true, Fail},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, hint := Compute(Series{Records: records(testCase.records...), IsComplete: testCase.complete})
			if got != testCase.want {
				t.Fatalf("Compute() = %s, want %s (hint=%q)", got, testCase.want, hint)
			}
			if hint == "" {
				t.Fatal("提示文案不能为空")
			}
		})
	}
}

func TestComputeHints(t *testing.T) {
	state, hint := Compute(Series{Records: records(true, false), IsComplete: true})
	if state != Fail || hint != "未通过：再连续答对一次即通过" {
		t.Fatalf("答错后答对一次提示错误: %s %q", state, hint)
	}
	state, hint = Compute(Series{Records: records(false), IsComplete: true})
	if state != Fail || hint != "未通过：本题最近一次答错" {
		t.Fatalf("最近答错提示错误: %s %q", state, hint)
	}
	state, hint = Compute(Series{Records: records(true), IsComplete: false})
	if state != Pending || hint != "待定：提交记录尚未同步，请稍后刷新" {
		t.Fatalf("记录不足提示错误: %s %q", state, hint)
	}
}
