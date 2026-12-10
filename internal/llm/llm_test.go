package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("路径 = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Fatalf("Authorization = %q", r.Header.Get("Authorization"))
		}
		var request chatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("解析请求失败: %v", err)
		}
		if request.Model != "test-model" || request.Temperature != 0.1 {
			t.Fatalf("请求参数错误: %+v", request)
		}
		if len(request.Messages) != 2 || request.Messages[1].Content != "题目内容" {
			t.Fatalf("消息错误: %+v", request.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"B"}}]}`))
	}))
	defer server.Close()

	client, err := New(Config{
		BaseURL:     server.URL + "/v1/",
		APIKey:      "sk-test",
		Model:       "test-model",
		Temperature: 0.1,
		Timeout:     5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	answer, err := client.Chat(context.Background(), "system", "题目内容")
	if err != nil {
		t.Fatal(err)
	}
	if answer != "B" {
		t.Fatalf("回复 = %q", answer)
	}
}

func TestChatHTTPErrors(t *testing.T) {
	cases := []struct {
		status  int
		message string
	}{
		{http.StatusUnauthorized, "认证失败"},
		{http.StatusForbidden, "认证失败"},
		{http.StatusNotFound, "接口不存在"},
		{http.StatusTooManyRequests, "过于频繁"},
		{http.StatusInternalServerError, "暂时不可用"},
		{http.StatusBadRequest, "请求失败"},
	}
	for _, tc := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
		}))
		client, err := New(Config{BaseURL: server.URL, Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.Chat(context.Background(), "s", "u")
		server.Close()
		if err == nil || !strings.Contains(err.Error(), tc.message) {
			t.Fatalf("HTTP %d 错误 = %v，期望包含 %q", tc.status, err, tc.message)
		}
	}
}

func TestChatInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL, Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Chat(context.Background(), "s", "u"); err == nil {
		t.Fatal("空 choices 应返回错误")
	}
}

func TestEndpoint(t *testing.T) {
	cases := map[string]string{
		"http://example.test/v1/":                 "http://example.test/v1/chat/completions",
		"http://example.test/v1":                  "http://example.test/v1/chat/completions",
		"http://example.test/v1/chat/completions": "http://example.test/v1/chat/completions",
	}
	for input, want := range cases {
		client, err := New(Config{BaseURL: input, Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		if got := client.endpoint(); got != want {
			t.Fatalf("endpoint(%q) = %q，期望 %q", input, got, want)
		}
	}
}

func TestNewValidation(t *testing.T) {
	if _, err := New(Config{Model: "m"}); err == nil {
		t.Fatal("空地址应被拒绝")
	}
	if _, err := New(Config{BaseURL: "http://example.test"}); err == nil {
		t.Fatal("空模型应被拒绝")
	}
	if _, err := New(Config{BaseURL: "http://example.test", Model: "m", Temperature: 3}); err == nil {
		t.Fatal("非法温度应被拒绝")
	}
}
