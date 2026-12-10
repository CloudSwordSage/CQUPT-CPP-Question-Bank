//go:build windows

package auth

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/settings"
)

type mockRecognizer struct {
	text      string
	err       error
	available bool
	calls     atomic.Int32
}

func (m *mockRecognizer) Recognize(context.Context, []byte) (string, error) {
	m.calls.Add(1)
	if m.err != nil {
		return "", m.err
	}
	return m.text, nil
}

func (m *mockRecognizer) Available() bool { return m.available }
func (m *mockRecognizer) Status() string  { return "mock" }
func (m *mockRecognizer) Warmup(context.Context) error { return nil }
func (m *mockRecognizer) Close() error                 { return nil }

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

type loginBehavior struct {
	mu         sync.Mutex
	loginCalls int
	successAt  int
	message    string
}

func (b *loginBehavior) handle(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	b.loginCalls++
	calls := b.loginCalls
	b.mu.Unlock()
	if b.successAt > 0 && calls >= b.successAt {
		writeJSON(w, map[string]any{"ok": true, "code": 0})
		return
	}
	writeJSON(w, map[string]any{"ok": false, "code": 1, "message": b.message})
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(payload)
}

func newTestManager(t *testing.T, recognizer *mockRecognizer, behavior *loginBehavior) (*Manager, *testEmitter) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/captcha":
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "TEST", Path: "/"})
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte{0x89, 0x50, 0x4e, 0x47})
		case "/api/login":
			behavior.handle(w, r)
		case "/api/me":
			writeJSON(w, map[string]any{"ok": true, "code": 0, "data": map[string]any{
				"uid": "202600111", "uname": "测试用户", "role": 3, "organ": "测试班级",
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	store, err := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"), settings.NewPlatformSecretStore())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(settings.SaveInput{
		BaseURL:       server.URL,
		UID:           "202600111",
		Password:      "test-password",
		OCREnabled:    true,
		CacheTTLHours: 24,
	}); err != nil {
		t.Fatal(err)
	}
	client, err := api.New(server.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	emitter := &testEmitter{}
	manager := NewManager(client, store, recognizer, slog.New(slog.NewTextHandler(io.Discard, nil)), emitter)
	return manager, emitter
}

func TestLoginWithOCRSuccess(t *testing.T) {
	recognizer := &mockRecognizer{text: "GOOD", available: true}
	behavior := &loginBehavior{successAt: 1}
	manager, emitter := newTestManager(t, recognizer, behavior)

	state, err := manager.Login(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.State != StateLoggedIn || state.User == nil || state.User.Name != "测试用户" {
		t.Fatalf("登录状态错误: %+v", state)
	}
	if emitter.count("auth:changed") == 0 {
		t.Fatal("登录成功应发送 auth:changed")
	}
}

func TestLoginCaptchaRetry(t *testing.T) {
	recognizer := &mockRecognizer{text: "BAD", available: true}
	behavior := &loginBehavior{successAt: 2, message: "验证码错误"}
	manager, _ := newTestManager(t, recognizer, behavior)

	state, err := manager.Login(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.State != StateLoggedIn {
		t.Fatalf("验证码错误一次后应重试成功: %+v", state)
	}
	behavior.mu.Lock()
	calls := behavior.loginCalls
	behavior.mu.Unlock()
	if calls != 2 {
		t.Fatalf("登录请求次数 = %d, want 2", calls)
	}
}

func TestLoginCredentialErrorNoRetry(t *testing.T) {
	recognizer := &mockRecognizer{text: "GOOD", available: true}
	behavior := &loginBehavior{message: "密码错误"}
	manager, _ := newTestManager(t, recognizer, behavior)

	state, err := manager.Login(context.Background())
	if err == nil {
		t.Fatal("凭据错误应返回错误")
	}
	if state.State != StateAuthFailed {
		t.Fatalf("状态 = %s, want auth_failed", state.State)
	}
	behavior.mu.Lock()
	calls := behavior.loginCalls
	behavior.mu.Unlock()
	if calls != 1 {
		t.Fatalf("凭据错误不应重试，实际请求 %d 次", calls)
	}
	if recognizer.calls.Load() != 1 {
		t.Fatalf("OCR 不应重复识别，实际 %d 次", recognizer.calls.Load())
	}
}

func TestLoginFallsBackToManualCaptcha(t *testing.T) {
	recognizer := &mockRecognizer{available: false}
	behavior := &loginBehavior{successAt: 1}
	manager, _ := newTestManager(t, recognizer, behavior)

	state, err := manager.Login(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.State != StateNeedCaptcha {
		t.Fatalf("OCR 不可用时应进入手动模式: %+v", state)
	}
	challenge, err := manager.GetCaptcha(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if challenge.ID == "" || challenge.ImageBase64 == "" {
		t.Fatalf("挑战数据不完整: %+v", challenge)
	}
	state, err = manager.LoginWithCaptcha(context.Background(), challenge.ID, "GOOD")
	if err != nil {
		t.Fatal(err)
	}
	if state.State != StateLoggedIn {
		t.Fatalf("手动验证码登录失败: %+v", state)
	}
}

func TestLoginOCRFailureFallsBack(t *testing.T) {
	recognizer := &mockRecognizer{available: true, err: io.ErrUnexpectedEOF}
	behavior := &loginBehavior{successAt: 1}
	manager, _ := newTestManager(t, recognizer, behavior)

	state, err := manager.Login(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.State != StateNeedCaptcha {
		t.Fatalf("OCR 失败应转手动: %+v", state)
	}
}
