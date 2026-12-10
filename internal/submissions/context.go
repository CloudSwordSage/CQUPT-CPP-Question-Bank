package submissions

// Context 从同一题目的提交记录中补齐章节、程序与程序名。
//
// 本地答题提交只包含 qid 与答案，平台稍后才返回带 chapterId/progAutoId
// 的历史记录；因此最新记录可能缺少归属字段。该函数按时间倒序合并
// 各记录中第一个非空字段，供进度聚合与错题本使用。
func Context(records []Submission) Submission {
	var result Submission
	for _, record := range records {
		if result.ChapterID == 0 {
			result.ChapterID = record.ChapterID
		}
		if result.ProgAutoID == 0 {
			result.ProgAutoID = record.ProgAutoID
		}
		if result.ProgID == "" {
			result.ProgID = record.ProgID
		}
		if result.ChapterID != 0 && result.ProgAutoID != 0 && result.ProgID != "" {
			break
		}
	}
	return result
}
