package services

import (
	"errors"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
)

// userError 把底层错误转换为面向用户的中文消息。
// 原始错误已由 api 客户端与调用方日志记录，这里只返回可展示文本。
func userError(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(api.UserMessage(err))
}
