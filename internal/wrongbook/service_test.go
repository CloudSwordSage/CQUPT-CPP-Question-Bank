package wrongbook

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/cache"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
)

type testEmitter struct {
	mu     sync.Mutex
	events []string
}

func (e *testEmitter) Emit(name string, _ any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.events = append(e.events, name)
}

func (e *testEmitter) count(name string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	total := 0
	for _, event := range e.events {
		if event == name {
			total++
		}
	}
	return total
}

type logServer struct {
	mu       sync.Mutex
	total    int
	failPage int
	requests []int
}

func (s *logServer) handler(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("pn"))
	s.mu.Lock()
	s.requests = append(s.requests, page)
	failPage := s.failPage
	s.mu.Unlock()
	if page == failPage {
		http.Error(w, "temporary failure", http.StatusInternalServerError)
		return
	}
	rows := make([]map[string]any, 0)
	switch page {
	case 1:
		rows = append(rows,
			map[string]any{"qid": 1, "progAutoId": 10, "chapterId": 341, "progId": "ch001_001", "time": "2026-12-10 10:05:00", "myAnswer": "A", "correct": true},
			map[string]any{"qid": 2, "progAutoId": 10, "chapterId": 341, "progId": "ch001_001", "time": "2026-12-10 10:04:00", "myAnswer": "B", "correct": true},
			map[string]any{"qid": 4, "progAutoId": 10, "chapterId": 341, "progId": "ch001_001", "time": "2026-12-10 10:03:00", "myAnswer": "C", "correct": false},
		)
	case 2:
		rows = append(rows,
			map[string]any{"qid": 1, "progAutoId": 10, "chapterId": 341, "progId": "ch001_001", "time": "2026-12-10 10:02:00", "myAnswer": "D", "correct": false},
			map[string]any{"qid": 2, "progAutoId": 10, "chapterId": 341, "progId": "ch001_001", "time": "2026-12-10 10:01:00", "myAnswer": "A", "correct": true},
		)
	case 3:
		rows = append(rows,
			map[string]any{"qid": 3, "progAutoId": 10, "chapterId": 341, "progId": "ch001_001", "time": "2026-12-10 10:00:00", "myAnswer": "B", "correct": true},
		)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "code": 0,
		"data": map[string]any{"rows": rows, "pn": page, "totalPage": s.total, "total": 6, "range": map[string]any{}},
	})
}

func newTestService(t *testing.T, server *httptest.Server) (*Service, *testEmitter) {
	t.Helper()
	client, err := api.New(server.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	subs, err := submissions.Open(filepath.Join(t.TempDir(), "submissions.json"))
	if err != nil {
		t.Fatal(err)
	}
	cacheStore := cache.New(t.TempDir(), 24*time.Hour)
	practiceService := practice.NewService(client, cacheStore, slog.New(slog.NewTextHandler(io.Discard, nil)))
	emitter := &testEmitter{}
	service, err := NewService(client, subs, practiceService, filepath.Join(t.TempDir(), "wrongbook.json"), slog.New(slog.NewTextHandler(io.Discard, nil)), emitter)
	if err != nil {
		t.Fatal(err)
	}
	return service, emitter
}

func TestSyncAggregatesWrongItems(t *testing.T) {
	logSrv := &logServer{total: 3}
	server := httptest.NewServer(http.HandlerFunc(logSrv.handler))
	defer server.Close()
	service, emitter := newTestService(t, server)

	result, err := service.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Partial || len(result.FailedPages) != 0 {
		t.Fatalf("同步不应失败: %+v", result)
	}
	if result.ItemCount != 2 {
		t.Fatalf("错题数量 = %d, want 2", result.ItemCount)
	}
	book := service.List()
	byQID := map[int]Item{}
	for _, item := range book.Items {
		byQID[item.QID] = item
	}
	if byQID[1].Verdict != "fail" || byQID[1].WrongCount != 1 {
		t.Fatalf("qid 1 判定错误: %+v", byQID[1])
	}
	if byQID[4].Verdict != "fail" || byQID[4].WrongCount != 1 {
		t.Fatalf("qid 4 判定错误: %+v", byQID[4])
	}
	if _, exists := byQID[2]; exists {
		t.Fatal("连续两次正确的题目不应进入错题本")
	}
	if emitter.count("sync:done") == 0 || emitter.count("sync:progress") == 0 {
		t.Fatalf("同步事件缺失: %+v", emitter.events)
	}
}

func TestSyncPartialAndContinue(t *testing.T) {
	logSrv := &logServer{total: 3, failPage: 3}
	server := httptest.NewServer(http.HandlerFunc(logSrv.handler))
	defer server.Close()
	service, _ := newTestService(t, server)

	result, err := service.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Partial || len(result.FailedPages) != 1 || result.FailedPages[0] != 3 {
		t.Fatalf("失败页未记录: %+v", result)
	}
	if service.List().Partial != true {
		t.Fatal("缓存应标记为部分完成")
	}

	logSrv.mu.Lock()
	logSrv.failPage = 0
	logSrv.mu.Unlock()
	continued, err := service.ContinueSync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if continued.Partial {
		t.Fatalf("续传后不应再失败: %+v", continued)
	}
	if service.List().Partial {
		t.Fatal("续传后缓存应标记完成")
	}
}
