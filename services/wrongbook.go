package services

import (
	"context"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/wrongbook"
)

// WrongBookView 是错题本页面数据。
type WrongBookView struct {
	Items        []wrongbook.Item `json:"items"`
	LastSyncedAt time.Time        `json:"lastSyncedAt"`
	Partial      bool             `json:"partial"`
	FailedPages  []int            `json:"failedPages"`
}

// WrongBookService 提供错题本同步与查询。
type WrongBookService struct {
	core *Core
}

// NewWrongBookService 创建错题本服务。
func NewWrongBookService(core *Core) *WrongBookService {
	return &WrongBookService{core: core}
}

// ServiceName 返回服务名。
func (s *WrongBookService) ServiceName() string { return "WrongBookService" }

// Sync 全量同步提交历史并重建错题本；进度通过 sync:progress 事件上报。
func (s *WrongBookService) Sync() (wrongbook.SyncResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	result, err := s.core.WrongBook.Sync(ctx)
	if err != nil {
		return wrongbook.SyncResult{}, userError(err)
	}
	if s.core.Progress != nil {
		s.core.Progress.Invalidate()
	}
	return result, nil
}

// ContinueSync 从失败页继续同步。
func (s *WrongBookService) ContinueSync() (wrongbook.SyncResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	result, err := s.core.WrongBook.ContinueSync(ctx)
	if err != nil {
		return wrongbook.SyncResult{}, userError(err)
	}
	if s.core.Progress != nil {
		s.core.Progress.Invalidate()
	}
	return result, nil
}

// List 返回缓存的错题本。
func (s *WrongBookService) List() WrongBookView {
	book := s.core.WrongBook.List()
	return WrongBookView{
		Items:        book.Items,
		LastSyncedAt: book.LastSyncedAt,
		Partial:      book.Partial,
		FailedPages:  book.FailedPages,
	}
}
