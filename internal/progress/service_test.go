package progress

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/cache"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
)

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(payload)
}

func TestGetOverviewAggregatesChaptersAndPrograms(t *testing.T) {
	var logRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/practice/chapters":
			writeJSON(w, map[string]any{
				"ok": true, "code": 0,
				"data": map[string]any{"rows": []map[string]any{
					{"id": 1, "name": "第一章"},
					{"id": 2, "name": "第二章"},
				}},
			})
		case "/api/practice/progs":
			chapter, _ := strconv.Atoi(r.URL.Query().Get("chapter"))
			var rows []map[string]any
			if chapter == 1 {
				rows = []map[string]any{
					{"id": 10, "progId": "p10", "qn": 2},
					{"id": 11, "progId": "p11", "qn": 1},
				}
			} else {
				rows = []map[string]any{{"id": 20, "progId": "p20", "qn": 2}}
			}
			writeJSON(w, map[string]any{"ok": true, "code": 0, "data": map[string]any{"rows": rows}})
		case "/api/practice/log":
			logRequests.Add(1)
			page, _ := strconv.Atoi(r.URL.Query().Get("pn"))
			rows := []map[string]any{}
			if page == 1 {
				rows = []map[string]any{
					{"qid": 1, "progAutoId": 10, "chapterId": 1, "progId": "p10", "time": "2026-12-10 10:00:01", "myAnswer": "A", "correct": true},
					{"qid": 2, "progAutoId": 10, "chapterId": 1, "progId": "p10", "time": "2026-12-10 10:00:02", "myAnswer": "B", "correct": false},
					{"qid": 3, "progAutoId": 11, "chapterId": 1, "progId": "p11", "time": "2026-12-10 10:00:03", "myAnswer": "C", "correct": true},
				}
			} else {
				rows = []map[string]any{
					{"qid": 4, "progAutoId": 20, "chapterId": 2, "progId": "p20", "time": "2026-12-10 10:00:04", "myAnswer": "A", "correct": true},
					{"qid": 5, "progAutoId": 20, "chapterId": 2, "progId": "p20", "time": "2026-12-10 10:00:05", "myAnswer": "D", "correct": true},
				}
			}
			writeJSON(w, map[string]any{
				"ok": true, "code": 0,
				"data": map[string]any{
					"rows": rows, "pn": page, "totalPage": 2, "total": 5,
					"range": map[string]any{"updateTime": "2026-12-10 08:00"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	client, err := api.New(server.URL, logger)
	if err != nil {
		t.Fatal(err)
	}
	subs, err := submissions.Open(filepath.Join(t.TempDir(), "submissions.json"))
	if err != nil {
		t.Fatal(err)
	}
	// 模拟本地答题提交：最新记录缺少章节/程序归属，需从平台历史记录补齐。
	if err := subs.Append(submissions.Submission{
		QID:      2,
		Time:     time.Now(),
		MyAnswer: "B",
		Correct:  true,
	}); err != nil {
		t.Fatal(err)
	}
	practiceSvc := practice.NewService(client, cache.New(t.TempDir(), 24*time.Hour), logger)
	service := NewService(client, subs, practiceSvc, logger)
	service.ttl = 0

	overview, err := service.GetOverview(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if overview.Partial || overview.Source != "synced" {
		t.Fatalf("同步状态错误: %+v", overview)
	}
	if overview.LogUpdatedAt != "2026-12-10 08:00" {
		t.Fatalf("日志更新时间错误: %q", overview.LogUpdatedAt)
	}

	chapterByID := map[int]ChapterProgress{}
	for _, chapter := range overview.Chapters {
		chapterByID[chapter.ChapterID] = chapter
	}
	if chapterByID[1].Total != 3 || chapterByID[1].Done != 3 || chapterByID[1].Passed != 2 {
		t.Fatalf("第一章统计错误: %+v", chapterByID[1])
	}
	if chapterByID[1].CompletionRate != 1 || math.Abs(chapterByID[1].CorrectRate-2.0/3.0) > 1e-9 {
		t.Fatalf("第一章比率错误: %+v", chapterByID[1])
	}
	if chapterByID[2].Total != 2 || chapterByID[2].Done != 2 || chapterByID[2].Passed != 2 || chapterByID[2].CompletionRate != 1 {
		t.Fatalf("第二章统计错误: %+v", chapterByID[2])
	}

	programByID := map[int]ProgramProgress{}
	for _, program := range overview.Programs {
		programByID[program.ProgAutoID] = program
	}
	if programByID[10].Total != 2 || programByID[10].Done != 2 || programByID[10].Passed != 1 || programByID[10].CorrectRate != 0.5 {
		t.Fatalf("程序 10 统计错误: %+v", programByID[10])
	}
	if programByID[11].Passed != 1 || programByID[20].Passed != 2 {
		t.Fatalf("程序通过数错误: %+v", programByID)
	}

	if got := logRequests.Load(); got != 2 {
		t.Fatalf("首次加载应请求两页历史，实际 %d", got)
	}
	if _, err := service.GetOverview(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if got := logRequests.Load(); got != 2 {
		t.Fatalf("完整索引后不应重复拉取历史，实际 %d", got)
	}
	service.Invalidate()
	if _, err := service.GetOverview(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if got := logRequests.Load(); got != 2 {
		t.Fatalf("缓存失效后仍应复用完整索引，实际 %d", got)
	}
}
