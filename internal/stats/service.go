// Package stats 提供章节统计与未做清单。
//
// 统计接口每日更新，只用于展示进度，不参与最终判定。
package stats

import (
	"context"
	"fmt"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
)

const pageSize = 50

// Page 是统计面板的一页完整数据。
type Page struct {
	Chapters    []api.Chapter     `json:"chapters"`
	Rows        []api.StatsRow    `json:"rows"`
	Unpracticed []api.Unpracticed `json:"unpracticed"`
	ChapterID   int               `json:"chapterId"`
	ChapTotal   int               `json:"chapTotal"`
	Page        int               `json:"page"`
	UpdateTime  string            `json:"updateTime"`
	Warning     string            `json:"warning"`
}

// Overview 是全部章节的完成率概览，不包含未做清单。
type Overview struct {
	Chapters   []api.Chapter  `json:"chapters"`
	Rows       []api.StatsRow `json:"rows"`
	UpdateTime string         `json:"updateTime"`
}

// Service 是统计服务。
type Service struct {
	api *api.Client
}

// NewService 创建统计服务。
func NewService(client *api.Client) *Service {
	return &Service{api: client}
}

// GetStats 返回章节统计，并分页拉取当前章节的完整未做清单。
//
// 后续页失败时保留已取得的数据，通过 Warning 字段提示数量可能不完整。
func (s *Service) GetStats(ctx context.Context, chapterID, page int) (*Page, error) {
	if page < 1 {
		page = 1
	}
	data, err := s.api.GetStats(ctx, chapterID, page, pageSize)
	if err != nil {
		return nil, err
	}
	if data.Chapters == nil {
		data.Chapters = []api.Chapter{}
	}
	if data.Rows == nil {
		data.Rows = []api.StatsRow{}
	}
	if data.Unpracticed == nil {
		data.Unpracticed = []api.Unpracticed{}
	}
	result := &Page{
		Chapters:    data.Chapters,
		Rows:        data.Rows,
		Unpracticed: append([]api.Unpracticed{}, data.Unpracticed...),
		ChapterID:   chapterID,
		ChapTotal:   data.ChapTotal,
		Page:        data.Page,
		UpdateTime:  data.Range.UpdateTime,
	}
	if result.Page == 0 {
		result.Page = page
	}
	if data.ChapterID != 0 && chapterID == 0 {
		result.ChapterID = data.ChapterID
	}
	result.ChapTotal = resolveChapterTotal(data, result.ChapterID, result.ChapTotal)

	totalPages := 1
	if result.ChapTotal > 0 {
		totalPages = (result.ChapTotal + pageSize - 1) / pageSize
	}
	// 平台 chapTotal 可能略有偏差；最多拉取 50 页，避免异常值导致死循环。
	if totalPages > 50 {
		totalPages = 50
	}
	for next := 2; next <= totalPages; next++ {
		if len(result.Unpracticed) >= result.ChapTotal {
			break
		}
		extra, extraErr := s.api.GetStats(ctx, chapterID, next, pageSize)
		if extraErr != nil {
			result.Warning = fmt.Sprintf("未做清单第 %d 页加载失败，列表可能不完整", next)
			break
		}
		if len(extra.Unpracticed) == 0 {
			break
		}
		result.Unpracticed = append(result.Unpracticed, extra.Unpracticed...)
	}
	return result, nil
}

// GetOverview 返回全部章节的完成率概览。
//
// 只请求统计接口第一页，不循环拉取未做清单，适合章节/程序列表展示进度。
func (s *Service) GetOverview(ctx context.Context, chapterID int) (*Overview, error) {
	data, err := s.api.GetStats(ctx, chapterID, 1, pageSize)
	if err != nil {
		return nil, err
	}
	if data.Chapters == nil {
		data.Chapters = []api.Chapter{}
	}
	if data.Rows == nil {
		data.Rows = []api.StatsRow{}
	}
	return &Overview{
		Chapters:   data.Chapters,
		Rows:       data.Rows,
		UpdateTime: data.Range.UpdateTime,
	}, nil
}

func resolveChapterTotal(data *api.StatsData, chapterID, fallback int) int {
	name := ""
	for _, chapter := range data.Chapters {
		if chapter.ID == chapterID {
			name = chapter.Name
			break
		}
	}
	if name != "" {
		for _, row := range data.Rows {
			if row.ChapterName == name && row.QuestionSum > 0 {
				return row.QuestionSum
			}
		}
	}
	return fallback
}

