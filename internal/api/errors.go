package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// APIError 表示平台返回了 HTTP 错误或业务失败（ok=false / code!=0）。
type APIError struct {
	Op      string
	Status  int
	Code    int
	Message string
}

// Error 实现 error。
func (e *APIError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("%s: HTTP %d: %s", e.Op, e.Status, e.Message)
	}
	return fmt.Sprintf("%s: 平台错误 %d: %s", e.Op, e.Code, e.Message)
}

// NetworkError 表示连接失败、超时或请求被取消。
type NetworkError struct {
	Op  string
	Err error
}

// Error 实现 error。
func (e *NetworkError) Error() string {
	return fmt.Sprintf("%s: 网络请求失败: %v", e.Op, e.Err)
}

// Unwrap 支持 errors.Is/As 访问底层错误。
func (e *NetworkError) Unwrap() error { return e.Err }

// AuthRequiredError 表示当前会话失效，需要重新登录。
type AuthRequiredError struct {
	Op string
}

// Error 实现 error。
func (e *AuthRequiredError) Error() string {
	return fmt.Sprintf("%s: 登录状态已失效", e.Op)
}

// DecodeError 表示平台响应不是预期的 JSON 结构。
type DecodeError struct {
	Op     string
	Detail string
}

// Error 实现 error。
func (e *DecodeError) Error() string {
	return fmt.Sprintf("%s: 平台响应格式异常: %s", e.Op, e.Detail)
}

// IsAuthRequired 判断错误是否为会话失效。
func IsAuthRequired(err error) bool {
	var target *AuthRequiredError
	return errors.As(err, &target)
}

// IsTimeout 判断错误是否由超时或取消导致。
func IsTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr *NetworkError
	if errors.As(err, &netErr) {
		return errors.Is(netErr.Err, context.DeadlineExceeded)
	}
	return false
}

// UserMessage 将底层错误转换为可直接展示给用户的中文消息。
// 短学号、Cookie 与密码不会出现在错误文本中。
func UserMessage(err error) string {
	if err == nil {
		return ""
	}
	var authErr *AuthRequiredError
	if errors.As(err, &authErr) {
		return "登录状态已失效，请检查设置后重新登录"
	}
	var decodeErr *DecodeError
	if errors.As(err, &decodeErr) {
		return "平台响应格式异常，请稍后重试；若持续出现请查看日志"
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		if apiErr.Status >= 500 {
			return "平台服务异常（HTTP " + fmt.Sprint(apiErr.Status) + "），请稍后重试"
		}
		if apiErr.Message != "" {
			return "平台返回：" + apiErr.Message
		}
		return "平台请求失败，请稍后重试"
	}
	var netErr *NetworkError
	if errors.As(err, &netErr) {
		if IsTimeout(err) {
			return "网络超时，请检查内网连接后重试"
		}
		return "无法连接平台，请检查内网连接与服务器地址"
	}
	return err.Error()
}

// isAuthMessage 按平台返回文案判断是否属于未登录。
func isAuthMessage(message string) bool {
	normalized := strings.ToLower(message)
	for _, keyword := range []string{"未登录", "请登录", "登录失效", "登录已失效", "not login", "unauthorized", "session"} {
		if strings.Contains(normalized, keyword) {
			return true
		}
	}
	return false
}
