// Package auth 实现登录状态机、验证码登录与自动重登。
//
// 登录互斥锁保证并发请求只产生一个平台会话；自动重登失败时通过事件通知前端。
package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/ocr"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/settings"
)

const (
	maxCaptchaRetries = 3
	challengeTTL      = 2 * time.Minute

	eventAuthChanged  = "auth:changed"
	eventAuthExpired  = "auth:expired"
	eventAuthProgress = "auth:progress"
)

// State 是认证状态。
type State string

const (
	// StateUnconfigured 表示尚未填写学号。
	StateUnconfigured State = "unconfigured"
	// StateLoggedOut 表示已配置但未登录。
	StateLoggedOut State = "logged_out"
	// StateLoggedIn 表示已登录。
	StateLoggedIn State = "logged_in"
	// StateNeedCaptcha 表示需要用户手动输入验证码。
	StateNeedCaptcha State = "need_captcha"
	// StateAuthFailed 表示登录或重登失败。
	StateAuthFailed State = "auth_failed"
)

// AuthState 是暴露给前端的认证快照。
type AuthState struct {
	State        State     `json:"state"`
	User         *api.User `json:"user,omitempty"`
	Message      string    `json:"message"`
	OCRAvailable bool      `json:"ocrAvailable"`
	OCRStatus    string    `json:"ocrStatus"`
}

// Challenge 是手动验证码挑战；ID 只用于关联客户端内存中的验证码会话。
type Challenge struct {
	ID          string `json:"id"`
	ImageBase64 string `json:"imageBase64"`
	ExpiresAt   int64  `json:"expiresAt"`
}

// Emitter 是事件发送接口，便于在不依赖 Wails 的情况下测试。
type Emitter interface {
	Emit(name string, data any)
}

type noopEmitter struct{}

func (noopEmitter) Emit(string, any) {}

// Manager 负责登录、会话状态与自动重登。
type Manager struct {
	api      *api.Client
	settings *settings.Store
	ocr      ocr.Recognizer
	logger   *slog.Logger
	emitter  Emitter

	loginMu sync.Mutex
	mu      sync.Mutex
	state   State
	user    *api.User
	message string
	challenges map[string]time.Time
	ocrSuppressed bool
}

// NewManager 创建认证管理器并注册为 API 客户端的重登回调。
func NewManager(client *api.Client, store *settings.Store, recognizer ocr.Recognizer, logger *slog.Logger, emitter Emitter) *Manager {
	if emitter == nil {
		emitter = noopEmitter{}
	}
	manager := &Manager{
		api:        client,
		settings:   store,
		ocr:        recognizer,
		logger:     logger,
		emitter:    emitter,
		challenges: make(map[string]time.Time),
	}
	if strings.TrimSpace(store.Get().UID) == "" {
		manager.state = StateUnconfigured
	} else {
		manager.state = StateLoggedOut
	}
	client.SetReauthenticator(manager.Reauthenticate)
	return manager
}

// State 返回当前认证快照。
func (m *Manager) State() AuthState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func (m *Manager) snapshotLocked() AuthState {
	ocrAvailable := m.ocr != nil && m.ocr.Available()
	ocrStatus := "自动识别不可用"
	if m.ocr != nil {
		ocrStatus = m.ocr.Status()
	}
	return AuthState{
		State:        m.state,
		User:         m.user,
		Message:      m.message,
		OCRAvailable: ocrAvailable,
		OCRStatus:    ocrStatus,
	}
}

// Login 使用已保存凭据登录。OCR 与手动验证码都可能触发。
// 返回状态为 need_captcha 时，前端应调用 GetCaptcha 展示图片并调用 LoginWithCaptcha。
func (m *Manager) Login(ctx context.Context) (AuthState, error) {
	m.loginMu.Lock()
	defer m.loginMu.Unlock()

	saved := m.settings.Get()
	if strings.TrimSpace(saved.UID) == "" {
		m.setState(StateUnconfigured, nil, "请先填写学号、密码与服务器地址")
		return m.State(), fmt.Errorf("尚未完成设置")
	}
	password, err := m.settings.Password()
	if err != nil {
		m.setState(StateAuthFailed, nil, "无法读取已保存的密码，请重新输入")
		return m.State(), err
	}
	m.setState(StateLoggedOut, nil, "正在登录")
	m.ocrSuppressed = false

	for attempt := 1; attempt <= maxCaptchaRetries; attempt++ {
		image, challengeErr := m.fetchCaptchaImage(ctx)
		if challengeErr != nil {
			m.setState(StateAuthFailed, nil, api.UserMessage(challengeErr))
			m.emitter.Emit(eventAuthExpired, map[string]string{"reason": api.UserMessage(challengeErr)})
			return m.State(), challengeErr
		}

		captchaText := ""
		if saved.OCREnabled && !m.ocrSuppressed && m.ocr != nil && m.ocr.Available() {
			m.emitter.Emit(eventAuthProgress, map[string]string{"stage": "ocr", "message": "正在识别验证码"})
			text, recognizeErr := m.ocr.Recognize(ctx, image)
			if recognizeErr == nil {
				captchaText = text
			} else {
				m.logger.Warn("验证码识别失败，转手动输入", "err", recognizeErr)
				m.ocrSuppressed = true
			}
		}
		if captchaText == "" {
			return m.setState(StateNeedCaptcha, nil, "自动识别不可用或失败，请输入验证码"), nil
		}

		m.emitter.Emit(eventAuthProgress, map[string]string{"stage": "login", "message": "正在登录"})
		loginErr := m.api.Login(ctx, saved.UID, password, captchaText)
		if loginErr == nil {
			return m.finishLogin(ctx)
		}
		kind := classifyLoginError(loginErr)
		if kind == loginKindCaptcha && attempt < maxCaptchaRetries {
			m.logger.Info("验证码错误，自动重试", "attempt", attempt)
			continue
		}
		if kind == loginKindCaptcha {
			return m.setState(StateNeedCaptcha, nil, "验证码识别连续失败，请手动输入"), nil
		}
		message := loginErrorMessage(kind, loginErr)
		m.setState(StateAuthFailed, nil, message)
		if kind == loginKindCredential {
			return m.State(), errors.New(message)
		}
		return m.State(), loginErr
	}
	return m.setState(StateNeedCaptcha, nil, "请输入验证码"), nil
}

// GetCaptcha 为手动模式刷新验证码图片。
func (m *Manager) GetCaptcha(ctx context.Context) (Challenge, error) {
	m.loginMu.Lock()
	defer m.loginMu.Unlock()
	challenge, err := m.createChallenge(ctx)
	if err != nil {
		return Challenge{}, err
	}
	m.mu.Lock()
	if m.state != StateLoggedIn {
		m.state = StateNeedCaptcha
	}
	m.mu.Unlock()
	return challenge, nil
}

// LoginWithCaptcha 使用手动输入的验证码完成登录。
func (m *Manager) LoginWithCaptcha(ctx context.Context, challengeID, captcha string) (AuthState, error) {
	m.loginMu.Lock()
	defer m.loginMu.Unlock()

	m.mu.Lock()
	createdAt, ok := m.challenges[challengeID]
	m.mu.Unlock()
	if !ok || time.Since(createdAt) > challengeTTL {
		m.setState(StateNeedCaptcha, nil, "验证码已过期，请刷新后重试")
		return m.State(), fmt.Errorf("验证码已过期，请刷新")
	}
	trimmed := strings.TrimSpace(captcha)
	if trimmed == "" {
		return m.State(), fmt.Errorf("请输入验证码")
	}
	saved := m.settings.Get()
	password, err := m.settings.Password()
	if err != nil {
		m.setState(StateAuthFailed, nil, "无法读取已保存的密码，请重新输入")
		return m.State(), err
	}
	m.emitter.Emit(eventAuthProgress, map[string]string{"stage": "login", "message": "正在登录"})
	if err := m.api.Login(ctx, saved.UID, password, trimmed); err != nil {
		if classifyLoginError(err) == loginKindCaptcha {
			m.setState(StateNeedCaptcha, nil, "验证码错误，请刷新后重试")
			return m.State(), fmt.Errorf("验证码错误，请刷新后重试")
		}
		message := api.UserMessage(err)
		if classifyLoginError(err) == loginKindCredential {
			message = "学号或密码错误，请检查设置"
		}
		m.setState(StateAuthFailed, nil, message)
		return m.State(), err
	}
	m.mu.Lock()
	delete(m.challenges, challengeID)
	m.mu.Unlock()
	return m.finishLogin(ctx)
}

// Logout 清空内存会话并回到未登录状态。
func (m *Manager) Logout() error {
	m.loginMu.Lock()
	defer m.loginMu.Unlock()
	m.api.ResetSession()
	m.setState(StateLoggedOut, nil, "已退出登录")
	return nil
}

// ResetSession 在设置变化后重置认证状态：清空 Cookie 与用户信息。
// uid 为空时回到未配置状态，否则为未登录状态。
func (m *Manager) ResetSession(uid string) {
	m.loginMu.Lock()
	defer m.loginMu.Unlock()
	m.api.ResetSession()
	m.mu.Lock()
	m.user = nil
	m.message = ""
	if strings.TrimSpace(uid) == "" {
		m.state = StateUnconfigured
	} else {
		m.state = StateLoggedOut
	}
	snapshot := m.snapshotLocked()
	m.mu.Unlock()
	m.emitter.Emit(eventAuthChanged, snapshot)
}

// Reauthenticate 是 API 客户端的自动重登回调。
// 后台重登无法要求用户输入验证码；OCR 失败即发出 auth:expired。
func (m *Manager) Reauthenticate(ctx context.Context) error {
	m.loginMu.Lock()
	defer m.loginMu.Unlock()

	saved := m.settings.Get()
	if strings.TrimSpace(saved.UID) == "" {
		m.setState(StateUnconfigured, nil, "请先完成设置")
		return fmt.Errorf("尚未完成设置")
	}
	password, err := m.settings.Password()
	if err != nil {
		m.setState(StateAuthFailed, nil, "无法读取已保存的密码，请重新输入")
		m.emitter.Emit(eventAuthExpired, map[string]string{"reason": "无法读取密码，请检查设置"})
		return err
	}

	m.setState(StateLoggedOut, m.user, "正在恢复登录")
	m.emitter.Emit(eventAuthProgress, map[string]string{"stage": "reauth", "message": "登录已失效，正在重新登录"})
	for attempt := 1; attempt <= maxCaptchaRetries; attempt++ {
		image, imageErr := m.api.GetCaptcha(ctx)
		if imageErr != nil {
			m.setState(StateAuthFailed, m.user, api.UserMessage(imageErr))
			m.emitter.Emit(eventAuthExpired, map[string]string{"reason": api.UserMessage(imageErr)})
			return imageErr
		}
		if m.ocr == nil || !m.ocr.Available() || m.ocrSuppressed {
			err := fmt.Errorf("自动识别不可用，无法恢复登录")
			m.setState(StateAuthFailed, m.user, err.Error())
			m.emitter.Emit(eventAuthExpired, map[string]string{"reason": err.Error()})
			return err
		}
		text, recognizeErr := m.ocr.Recognize(ctx, image)
		if recognizeErr != nil {
			m.ocrSuppressed = true
			m.setState(StateAuthFailed, m.user, "自动识别不可用，无法恢复登录")
			m.emitter.Emit(eventAuthExpired, map[string]string{"reason": "自动识别不可用，请手动登录"})
			return recognizeErr
		}
		loginErr := m.api.Login(ctx, saved.UID, password, text)
		if loginErr == nil {
			_, finishErr := m.finishLogin(ctx)
			return finishErr
		}
		if classifyLoginError(loginErr) == loginKindCaptcha {
			continue
		}
		m.setState(StateAuthFailed, m.user, api.UserMessage(loginErr))
		m.emitter.Emit(eventAuthExpired, map[string]string{"reason": api.UserMessage(loginErr)})
		return loginErr
	}
	err = fmt.Errorf("验证码识别连续失败，无法恢复登录")
	m.setState(StateAuthFailed, m.user, err.Error())
	m.emitter.Emit(eventAuthExpired, map[string]string{"reason": "验证码识别连续失败，请手动登录"})
	return err
}

func (m *Manager) fetchCaptchaImage(ctx context.Context) ([]byte, error) {
	m.emitter.Emit(eventAuthProgress, map[string]string{"stage": "captcha", "message": "正在获取验证码"})
	return m.api.GetCaptcha(ctx)
}

func (m *Manager) createChallenge(ctx context.Context) (Challenge, error) {
	image, err := m.fetchCaptchaImage(ctx)
	if err != nil {
		return Challenge{}, err
	}
	id, err := randomID()
	if err != nil {
		return Challenge{}, err
	}
	m.mu.Lock()
	m.challenges[id] = time.Now()
	for key, created := range m.challenges {
		if time.Since(created) > challengeTTL {
			delete(m.challenges, key)
		}
	}
	m.mu.Unlock()
	return Challenge{
		ID:          id,
		ImageBase64: "data:image/png;base64," + base64.StdEncoding.EncodeToString(image),
		ExpiresAt:   time.Now().Add(challengeTTL).UnixMilli(),
	}, nil
}

func (m *Manager) finishLogin(ctx context.Context) (AuthState, error) {
	m.emitter.Emit(eventAuthProgress, map[string]string{"stage": "profile", "message": "正在加载个人信息"})
	user, err := m.api.GetMe(ctx)
	if err != nil {
		m.setState(StateAuthFailed, nil, api.UserMessage(err))
		return m.State(), err
	}
	return m.setState(StateLoggedIn, user, ""), nil
}

func (m *Manager) setState(state State, user *api.User, message string) AuthState {
	m.mu.Lock()
	m.state = state
	if user != nil || state != StateLoggedIn {
		m.user = user
	}
	m.message = message
	snapshot := m.snapshotLocked()
	m.mu.Unlock()
	m.emitter.Emit(eventAuthChanged, snapshot)
	return snapshot
}

func randomID() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

type loginKind int

const (
	loginKindCredential loginKind = iota
	loginKindCaptcha
	loginKindOther
)

func classifyLoginError(err error) loginKind {
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) {
		return loginKindOther
	}
	message := strings.ToLower(apiErr.Message)
	if strings.Contains(message, "验证码") || strings.Contains(message, "captcha") {
		return loginKindCaptcha
	}
	return loginKindCredential
}

func loginErrorMessage(kind loginKind, err error) string {
	if kind == loginKindCredential {
		return "学号或密码错误，请检查设置"
	}
	return api.UserMessage(err)
}
