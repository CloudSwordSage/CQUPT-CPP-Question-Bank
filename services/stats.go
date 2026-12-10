package services

import (
	"context"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/stats"
)

// StatsService 提供章节统计与未做清单。
type StatsService struct {
	core *Core
}

// NewStatsService 创建统计服务。
func NewStatsService(core *Core) *StatsService {
	return &StatsService{core: core}
}

// ServiceName 返回服务名。
func (s *StatsService) ServiceName() string { return "StatsService" }

// GetStats 返回章节统计与完整未做清单。
func (s *StatsService) GetStats(chapterID, page int) (*stats.Page, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	result, err := s.core.Stats.GetStats(ctx, chapterID, page)
	if err != nil {
		return nil, userError(err)
	}
	return result, nil
}

// GetOverview 返回全部章节的完成率概览，不拉取未做清单。
func (s *StatsService) GetOverview(chapterID int) (*stats.Overview, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := s.core.Stats.GetOverview(ctx, chapterID)
	if err != nil {
		return nil, userError(err)
	}
	return result, nil
}
