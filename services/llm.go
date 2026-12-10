package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/llm"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/settings"
)

// LLMAnswerResult 是一次 LLM 答题结果。
type LLMAnswerResult struct {
	Answer    string `json:"answer"`
	Model     string `json:"model"`
	LatencyMs int64  `json:"latencyMs"`
}

// LLMConnectionResult 是 LLM 连接测试结果。
type LLMConnectionResult struct {
	OK        bool   `json:"ok"`
	Message   string `json:"message"`
	LatencyMs int64  `json:"latencyMs"`
	Model     string `json:"model"`
}

// LLMService 提供自动刷题所需的 LLM 答题与连接测试。
type LLMService struct {
	core *Core
}

// NewLLMService 创建 LLM 服务。
func NewLLMService(core *Core) *LLMService {
	return &LLMService{core: core}
}

// ServiceName 返回服务名。
func (s *LLMService) ServiceName() string { return "LLMService" }

// AnswerQuestion 读取本地题目，调用已保存的 LLM 配置生成答案。
// 返回值只包含选项字母，不包含模型的解释文本。
func (s *LLMService) AnswerQuestion(qid int) (LLMAnswerResult, error) {
	if qid <= 0 {
		return LLMAnswerResult{}, fmt.Errorf("题目 ID 无效")
	}
	question, _, found := s.core.Practice.FindQuestion(qid)
	if !found {
		return LLMAnswerResult{}, fmt.Errorf("题目尚未缓存，无法调用 LLM")
	}
	saved := s.core.Settings.Get()
	if !s.core.Settings.IsLLMConfigured() {
		return LLMAnswerResult{}, fmt.Errorf("尚未配置 LLM，请先在设置中填写 API 地址与模型")
	}
	apiKey, err := s.core.Settings.LLMKey()
	if err != nil {
		return LLMAnswerResult{}, fmt.Errorf("读取 LLM 密钥失败，请重新保存 API Key")
	}
	timeout := time.Duration(saved.LLMTimeoutSeconds) * time.Second
	client, err := llm.New(llm.Config{
		BaseURL:     saved.LLMBaseURL,
		APIKey:      apiKey,
		Model:       saved.LLMModel,
		Temperature: saved.LLMTemperature,
		Timeout:     timeout,
	})
	if err != nil {
		return LLMAnswerResult{}, err
	}

	prompt := buildQuestionPrompt(question)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	start := time.Now()
	content, err := client.Chat(ctx, "你是 C++ 题库答题助手。只输出一个大写字母 A、B、C 或 D，不要输出解释或其他内容。", prompt)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		s.core.Logger.Warn("LLM 答题失败", "qid", qid, "err", err)
		return LLMAnswerResult{}, err
	}
	answer, err := parseChoice(content, question.Options)
	if err != nil {
		s.core.Logger.Warn("LLM 返回无法解析", "qid", qid, "err", err)
		return LLMAnswerResult{}, err
	}
	s.core.Logger.Info("LLM 答题完成", "qid", qid, "model", saved.LLMModel, "durationMs", latency)
	return LLMAnswerResult{Answer: answer, Model: saved.LLMModel, LatencyMs: latency}, nil
}

// TestConnection 使用表单值测试连接；APIKey 为空时使用已保存的密钥。
// 测试结果通过返回值展示，不写入配置。
func (s *LLMService) TestConnection(input settings.LLMSaveInput) (LLMConnectionResult, error) {
	saved := s.core.Settings.Get()
	baseURL := strings.TrimSpace(input.BaseURL)
	if baseURL == "" {
		baseURL = saved.LLMBaseURL
	}
	normalized, err := settings.NormalizeLLMBaseURL(baseURL)
	if err != nil {
		return LLMConnectionResult{OK: false, Message: err.Error()}, nil
	}
	model := strings.TrimSpace(input.Model)
	if model == "" {
		model = saved.LLMModel
	}
	if normalized == "" || model == "" {
		return LLMConnectionResult{OK: false, Message: "请先填写 LLM API 地址与模型"}, nil
	}
	apiKey := strings.TrimSpace(input.APIKey)
	if apiKey == "" && !input.ClearKey {
		if normalized != saved.LLMBaseURL && s.core.Settings.HasLLMKey() {
			return LLMConnectionResult{OK: false, Message: "API 地址已更改，请重新输入 API Key 或勾选清除已保存的密钥"}, nil
		}
		apiKey, err = s.core.Settings.LLMKey()
		if err != nil {
			return LLMConnectionResult{OK: false, Message: "读取已保存的 API Key 失败，请重新填写"}, nil
		}
	}
	temperature := input.Temperature
	timeoutSeconds := input.TimeoutSeconds
	if timeoutSeconds == 0 {
		timeoutSeconds = saved.LLMTimeoutSeconds
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = settings.DefaultLLMTimeoutSeconds
	}
	timeout := time.Duration(timeoutSeconds) * time.Second
	client, err := llm.New(llm.Config{
		BaseURL:     normalized,
		APIKey:      apiKey,
		Model:       model,
		Temperature: temperature,
		Timeout:     timeout,
	})
	if err != nil {
		return LLMConnectionResult{OK: false, Message: err.Error()}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	start := time.Now()
	if _, err := client.Ping(ctx); err != nil {
		return LLMConnectionResult{OK: false, Message: err.Error(), LatencyMs: time.Since(start).Milliseconds(), Model: model}, nil
	}
	return LLMConnectionResult{OK: true, Message: "连接成功", LatencyMs: time.Since(start).Milliseconds(), Model: model}, nil
}

func buildQuestionPrompt(question practice.Question) string {
	var builder strings.Builder
	builder.WriteString("请阅读题目并选择正确选项。\n\n题目：\n")
	builder.WriteString(question.Stem)
	if len(question.Options) > 0 {
		builder.WriteString("\n\n选项：\n")
		for _, option := range question.Options {
			fmt.Fprintf(&builder, "%s. %s\n", option.Key, option.Text)
		}
	}
	builder.WriteString("\n只回复一个大写字母。")
	return builder.String()
}

// parseChoice 从模型回复中提取第一个 A-D 字母，并校验是否在题目选项范围内。
func parseChoice(content string, options []practice.Option) (string, error) {
	answer := ""
	for _, char := range strings.ToUpper(content) {
		if char >= 'A' && char <= 'D' {
			answer = string(char)
			break
		}
	}
	if answer == "" {
		return "", fmt.Errorf("LLM 未返回 A-D 选项，请重试")
	}
	if len(options) == 0 {
		return answer, nil
	}
	for _, option := range options {
		if strings.EqualFold(option.Key, answer) {
			return answer, nil
		}
	}
	return "", fmt.Errorf("LLM 返回的答案不在题目选项中，请重试")
}
