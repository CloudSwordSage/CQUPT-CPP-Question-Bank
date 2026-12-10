package history

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
)

func TestGetPageCorrectsOutOfRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("pn"))
		rows := []map[string]any{}
		if page == 3 {
			rows = []map[string]any{
				{"qid": 1, "progAutoId": 10, "chapterId": 341, "progId": "ch001_001", "time": "2026-12-10 10:00:00", "myAnswer": "A", "correct": true},
				{"qid": 2, "progAutoId": 10, "chapterId": 341, "progId": "ch001_001", "time": "2026-12-10 10:01:00", "myAnswer": "B", "correct": false},
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "code": 0,
			"data": map[string]any{
				"rows": rows, "pn": page, "totalPage": 3, "total": 6,
				"range": map[string]any{"updateTime": "2026-12-10 08:00"},
			},
		})
	}))
	defer server.Close()

	client, err := api.New(server.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := submissions.Open(filepath.Join(t.TempDir(), "submissions.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(client, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	data, err := service.GetPage(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if data.Page != 3 || len(data.Rows) != 2 {
		t.Fatalf("越界页应修正到末页: pn=%d rows=%d", data.Page, len(data.Rows))
	}
	if store.Count() != 2 {
		t.Fatalf("提交索引数量 = %d, want 2", store.Count())
	}
	if len(store.Records(2)) != 1 || store.Records(2)[0].Correct {
		t.Fatalf("提交记录解析错误: %+v", store.Records(2))
	}
}
