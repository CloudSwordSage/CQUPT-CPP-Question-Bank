package services

import (
	"context"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/progress"
)

// ProgressService 提供按章节与程序聚合的实时进度。
type ProgressService struct {
	core *Core
}

// NewProgressService 创建进度服务。
func NewProgressService(core *Core) *ProgressService {
	return &ProgressService{core: core}
}

// ServiceName 返回服务名。
func (s *ProgressService) ServiceName() string { return "ProgressService" }

// GetOverview 返回实时进度；force 为 true 时强制刷新程序与全量提交历史。
func (s *ProgressService) GetOverview(force bool) (*progress.Overview, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := s.core.Progress.GetOverview(ctx, force)
	if err != nil {
		return nil, userError(err)
	}
	return result, nil
}
