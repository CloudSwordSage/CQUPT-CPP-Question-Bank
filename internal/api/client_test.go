package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(payload)
}

func TestGetChaptersParsingAndReferer(t *testing.T) {
	var referer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		referer = r.Header.Get("Referer")
		writeJSON(w, map[string]any{
			"ok":   true,
			"code": 0,
			"data": map[string]any{"rows": []map[string]any{{"id": 341, "name": "程序设计-01章"}}},
		})
	}))
	defer server.Close()

	client, err := New(server.URL, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	chapters, err := client.GetChapters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 1 || chapters[0].ID != 341 {
		t.Fatalf("章节解析错误: %+v", chapters)
	}
	if referer != server.URL+"/practice.html" {
		t.Fatalf("Referer = %q", referer)
	}
}

func TestLoginAndCookie(t *testing.T) {
	var gotBody map[string]string
	var gotCookie string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/captcha":
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "SESSION123", Path: "/", HttpOnly: true})
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte{0x89, 0x50, 0x4e, 0x47})
		case "/api/login":
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			cookie, _ := r.Cookie("JSESSIONID")
			if cookie != nil {
				gotCookie = cookie.Value
			}
			writeJSON(w, map[string]any{"ok": true, "code": 0})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetCaptcha(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := client.Login(context.Background(), "202600111", "pwd-value", "ABCD"); err != nil {
		t.Fatal(err)
	}
	if gotBody["uid"] != "202600111" || gotBody["pwd"] != "pwd-value" || gotBody["captcha"] != "ABCD" {
		t.Fatalf("登录请求体错误: %+v", gotBody)
	}
	if gotCookie != "SESSION123" {
		t.Fatalf("登录未携带 JSESSIONID: %q", gotCookie)
	}
}

func TestErrorMapping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status500":
			http.Error(w, "boom", http.StatusInternalServerError)
		case "/api/business":
			writeJSON(w, map[string]any{"ok": false, "code": 12, "message": "业务失败"})
		case "/api/html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>login</html>"))
		case "/api/plain":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("not json"))
		case "/api/unauthorized":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	var apiErr *APIError
	if err := client.request(ctx, "test", http.MethodGet, "/api/status500", nil, refererPractice, nil, nil); !errors.As(err, &apiErr) || apiErr.Status != 500 {
		t.Fatalf("500 映射错误: %v", err)
	}
	if err := client.request(ctx, "test", http.MethodGet, "/api/business", nil, refererPractice, nil, nil); !errors.As(err, &apiErr) || apiErr.Code != 12 {
		t.Fatalf("业务错误映射错误: %v", err)
	}
	if err := client.request(ctx, "test", http.MethodGet, "/api/html", nil, refererPractice, nil, nil); !IsAuthRequired(err) {
		t.Fatalf("HTML 响应应判定为会话失效: %v", err)
	}
	var decodeErr *DecodeError
	if err := client.request(ctx, "test", http.MethodGet, "/api/plain", nil, refererPractice, nil, nil); !errors.As(err, &decodeErr) {
		t.Fatalf("非 JSON 应映射为 DecodeError: %v", err)
	}
	if err := client.request(ctx, "test", http.MethodGet, "/api/unauthorized", nil, refererPractice, nil, nil); !IsAuthRequired(err) {
		t.Fatalf("401 应映射为 AuthRequiredError: %v", err)
	}
}

func TestReauthReplayAndConcurrency(t *testing.T) {
	var loggedIn atomic.Bool
	var loginCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loggedIn.Load() {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "code": 0, "data": map[string]any{"rows": []any{}}})
	}))
	defer server.Close()

	client, err := New(server.URL, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	client.SetReauthenticator(func(ctx context.Context) error {
		loginCount.Add(1)
		time.Sleep(30 * time.Millisecond)
		loggedIn.Store(true)
		return nil
	})

	var group sync.WaitGroup
	errs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := client.GetChapters(context.Background())
			errs <- err
		}()
	}
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("并发请求失败: %v", err)
		}
	}
	if got := loginCount.Load(); got != 1 {
		t.Fatalf("并发会话过期应只重登一次，实际 %d", got)
	}
}

func TestTimeoutMapping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		writeJSON(w, map[string]any{"ok": true, "code": 0})
	}))
	defer server.Close()
	client, err := New(server.URL, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	err = client.request(ctx, "test", http.MethodGet, "/api/x", nil, refererPractice, nil, nil)
	var netErr *NetworkError
	if !errors.As(err, &netErr) {
		t.Fatalf("超时应映射为 NetworkError: %v", err)
	}
}

func TestBoolIntAndFlexibleTime(t *testing.T) {
	var value struct {
		Right   BoolInt      `json:"right"`
		Time    FlexibleTime `json:"time"`
		Correct BoolInt      `json:"correct"`
	}
	payload := []byte(`{"right":1,"time":"2026-11-18 20:28:15","correct":false}`)
	if err := json.Unmarshal(payload, &value); err != nil {
		t.Fatal(err)
	}
	if !value.Right.Bool() || value.Correct.Bool() {
		t.Fatalf("BoolInt 解析错误: %+v", value)
	}
	if value.Time.Year() != 2026 || value.Time.Month() != time.November {
		t.Fatalf("时间解析错误: %v", value.Time)
	}
}
