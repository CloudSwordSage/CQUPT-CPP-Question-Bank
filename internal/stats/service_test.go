package stats

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
)

func TestGetStatsMergesUnpracticedPages(t *testing.T) {
	var mu sync.Mutex
	requested := []int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("pn"))
		mu.Lock()
		requested = append(requested, page)
		mu.Unlock()
		count := 50
		if page == 3 {
			count = 5
		}
		rows := make([]map[string]any, 0, count)
		for i := 0; i < count; i++ {
			rows = append(rows, map[string]any{
				"qid":        1000 + (page-1)*50 + i,
				"progAutoId": 10,
				"progId":     "ch001_001",
				"excerpt":    "题目摘要",
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "code": 0,
			"data": map[string]any{
				"studentView": true,
				"range":       map[string]any{"updateTime": "2026-11-03 08:40"},
				"chapters":    []map[string]any{{"id": 341, "name": "程序设计-01章"}},
				"rows": []map[string]any{{
					"CCHAPTERNAME": "程序设计-01章", "CQUESTIONSUM": 105, "THE_NUMBER_OF": 10, "THE_CORRECTED_RATE": 0.5,
				}},
				"chpId":      341,
				"chapTotal":  105,
				"unpracticed": rows,
			},
		})
	}))
	defer server.Close()

	client, err := api.New(server.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(client)
	page, err := service.GetStats(context.Background(), 341, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Unpracticed) != 105 {
		t.Fatalf("未做清单合并数量 = %d, want 105", len(page.Unpracticed))
	}
	if page.ChapTotal != 105 {
		t.Fatalf("chapTotal = %d, want 105", page.ChapTotal)
	}
	if page.UpdateTime != "2026-11-03 08:40" {
		t.Fatalf("更新时间错误: %q", page.UpdateTime)
	}
	if page.Warning != "" {
		t.Fatalf("不应产生警告: %q", page.Warning)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requested) != 3 {
		t.Fatalf("请求页 = %v, want 1,2,3", requested)
	}
}

func TestGetStatsKeepsDataOnLaterPageFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("pn"))
		if page > 1 {
			http.Error(w, "failure", http.StatusInternalServerError)
			return
		}
		rows := make([]map[string]any, 0, 50)
		for i := 0; i < 50; i++ {
			rows = append(rows, map[string]any{"qid": 1000 + i, "progAutoId": 10, "progId": "ch001_001", "excerpt": "摘要"})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "code": 0,
			"data": map[string]any{
				"chapters": []map[string]any{{"id": 341, "name": "程序设计-01章"}},
				"rows": []map[string]any{{
					"CCHAPTERNAME": "程序设计-01章", "CQUESTIONSUM": 105,
				}},
				"chapTotal": 105, "chpId": 341, "unpracticed": rows,
			},
		})
	}))
	defer server.Close()

	client, err := api.New(server.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	page, err := NewService(client).GetStats(context.Background(), 341, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Unpracticed) != 50 {
		t.Fatalf("应保留第一页数据，实际 %d", len(page.Unpracticed))
	}
	if page.Warning == "" {
		t.Fatal("后续页失败应产生警告")
	}
}

func TestGetOverviewDoesNotFetchUnpracticedPages(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "code": 0,
			"data": map[string]any{
				"range": map[string]any{"updateTime": "2026-11-03 08:40"},
				"chapters": []map[string]any{
					{"id": 341, "name": "程序设计-01章"},
					{"id": 342, "name": "程序设计-02章"},
				},
				"rows": []map[string]any{
					{"CCHAPTERNAME": "程序设计-01章", "CQUESTIONSUM": 2, "THE_NUMBER_OF": 2, "THE_CORRECTED_RATE": 1},
					{"CCHAPTERNAME": "程序设计-02章", "CQUESTIONSUM": 104, "THE_NUMBER_OF": 52, "THE_CORRECTED_RATE": 0.5},
				},
				"chpId": 341, "chapTotal": 2,
				"unpracticed": []map[string]any{},
			},
		})
	}))
	defer server.Close()

	client, err := api.New(server.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	overview, err := NewService(client).GetOverview(context.Background(), 341)
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Rows) != 2 || overview.UpdateTime != "2026-11-03 08:40" {
		t.Fatalf("概览数据错误: %+v", overview)
	}
	if requests != 1 {
		t.Fatalf("概览只应请求一次，实际 %d 次", requests)
	}
}
