package services

import (
	"context"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/auth"
)

// AuthService 提供登录、验证码与退出登录。
type AuthService struct {
	core *Core
}

// NewAuthService 创建认证服务。
func NewAuthService(core *Core) *AuthService {
	return &AuthService{core: core}
}

// ServiceName 返回服务名。
func (s *AuthService) ServiceName() string { return "AuthService" }

// GetState 返回当前认证状态。
func (s *AuthService) GetState() auth.AuthState {
	return s.core.Auth.State()
}

// Login 使用已保存凭据登录；需要手动验证码时返回 need_captcha。
func (s *AuthService) Login() (auth.AuthState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	state, err := s.core.Auth.Login(ctx)
	if err != nil {
		return state, userError(err)
	}
	return state, nil
}

// GetCaptcha 获取手动登录验证码。
func (s *AuthService) GetCaptcha() (auth.Challenge, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	challenge, err := s.core.Auth.GetCaptcha(ctx)
	if err != nil {
		return auth.Challenge{}, userError(err)
	}
	return challenge, nil
}

// LoginWithCaptcha 使用手动输入的验证码登录。
func (s *AuthService) LoginWithCaptcha(challengeID, captcha string) (auth.AuthState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	state, err := s.core.Auth.LoginWithCaptcha(ctx, challengeID, captcha)
	if err != nil {
		return state, userError(err)
	}
	return state, nil
}

// Logout 清空内存会话。
func (s *AuthService) Logout() error {
	return s.core.Auth.Logout()
}
