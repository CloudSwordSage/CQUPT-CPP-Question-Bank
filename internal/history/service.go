// Package history 提供提交历史分页查询，并同步更新本地提交索引。
package history

import (
	"context"
	"log/slog"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
)

// Service 是提交历史服务。
type Service struct {
	api         *api.Client
	submissions *submissions.Store
	logger      *slog.Logger
}

// NewService 创建历史服务。
func NewService(client *api.Client, store *submissions.Store, logger *slog.Logger) *Service {
	return &Service{api: client, submissions: store, logger: logger}
}

// GetPage 返回指定页的提交历史。
//
// page 小于 1 时修正为 1；超出 totalPage 时自动请求末页。
// 成功后把本页记录合并进本地提交索引，供最终判定使用。
func (s *Service) GetPage(ctx context.Context, page int) (*api.LogData, error) {
	if page < 1 {
		page = 1
	}
	data, err := s.api.GetLog(ctx, page)
	if err != nil {
		return nil, err
	}
	if data.TotalPage > 0 && data.Page > data.TotalPage {
		data, err = s.api.GetLog(ctx, data.TotalPage)
		if err != nil {
			return nil, err
		}
	}
	if err := s.merge(data.Rows); err != nil {
		s.logger.Warn("合并提交索引失败", "err", err)
	}
	return data, nil
}

func (s *Service) merge(rows []api.LogRow) error {
	items := make([]submissions.Submission, 0, len(rows))
	for _, row := range rows {
		items = append(items, ToSubmission(row))
	}
	return s.submissions.Merge(items)
}

// ToSubmission 把平台历史行转换为本地提交记录。
func ToSubmission(row api.LogRow) submissions.Submission {
	return submissions.Submission{
		QID:        row.QID,
		ProgAutoID: row.ProgAutoID,
		ChapterID:  row.ChapterID,
		ProgID:     row.ProgID,
		Time:       row.Time.Time,
		MyAnswer:   row.MyAnswer,
		Correct:    row.Correct.Bool(),
	}
}
