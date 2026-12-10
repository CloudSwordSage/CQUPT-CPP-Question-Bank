// Package verdict 实现平台最终判定规则。
//
// 平台规则：首次答对即通过；答错后必须连续两次答对才通过。
// Records 必须按时间倒序排列，Records[0] 为最新提交。
package verdict

import "time"

// Verdict 是题目最终判定状态。
type Verdict string

const (
	// Pass 表示已通过。
	Pass Verdict = "pass"
	// Fail 表示未通过。
	Fail Verdict = "fail"
	// Pending 表示记录不足或尚未同步，无法确定。
	Pending Verdict = "pending"
)

// Record 是判定所需的最小提交记录。
type Record struct {
	Correct bool
	Time    time.Time
}

// Series 是某题的提交序列。IsComplete 表示已覆盖该题全部记录。
type Series struct {
	Records    []Record
	IsComplete bool
}

// Compute 按平台规则计算最终判定与提示文案。
//
// 记录不足时返回 Pending，不得把"最近一次正确"当作通过。
func Compute(series Series) (Verdict, string) {
	records := series.Records
	if len(records) == 0 {
		return Pending, "待定：本题没有可用的提交记录，请刷新后重试"
	}
	if !records[0].Correct {
		return Fail, "未通过：本题最近一次答错"
	}

	consecutive := 0
	for _, record := range records {
		if !record.Correct {
			break
		}
		consecutive++
	}
	if consecutive >= 2 {
		return Pass, "已通过"
	}
	if len(records) >= 2 {
		return Fail, "未通过：再连续答对一次即通过"
	}
	if series.IsComplete {
		return Pass, "已通过"
	}
	return Pending, "待定：提交记录尚未同步，请稍后刷新"
}
