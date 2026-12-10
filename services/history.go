package services

import (
	"context"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
)

// HistoryService 提供提交历史分页。
type HistoryService struct {
	core *Core
}

// NewHistoryService 创建历史服务。
func NewHistoryService(core *Core) *HistoryService {
	return &HistoryService{core: core}
}

// ServiceName 返回服务名。
func (s *HistoryService) ServiceName() string { return "HistoryService" }

// GetPage 返回指定页历史；越界页由服务层修正到末页。
func (s *HistoryService) GetPage(page int) (*api.LogData, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	data, err := s.core.History.GetPage(ctx, page)
	if err != nil {
		return nil, userError(err)
	}
	if s.core.Progress != nil {
		s.core.Progress.Invalidate()
	}
	return data, nil
}
