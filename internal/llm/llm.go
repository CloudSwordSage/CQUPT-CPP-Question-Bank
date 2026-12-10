// Package llm 封装 OpenAI Chat Completions 兼容接口。
//
// 该客户端与平台 HTTP 客户端完全分离，不共享 Cookie 或会话；
// API Key 只出现在请求头中，不写入日志。
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	maxResponseBytes = 2 << 20
	defaultTimeout   = 30 * time.Second
)

// Config 是调用 LLM 所需的连接参数。
type Config struct {
	BaseURL     string
	APIKey      string
	Model       string
	Temperature float64
	Timeout     time.Duration
}

// Client 是一次 LLM 配置对应的 HTTP 客户端。
type Client struct {
	baseURL     string
	apiKey      string
	model       string
	temperature float64
	http        *http.Client
}

// New 创建客户端。BaseURL 与 Model 必须非空。
func New(cfg Config) (*Client, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("LLM API 地址未配置")
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return nil, fmt.Errorf("LLM 模型未配置")
	}
	if cfg.Temperature < 0 || cfg.Temperature > 2 {
		return nil, fmt.Errorf("LLM 温度必须在 0 到 2 之间")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &Client{
		baseURL:     baseURL,
		apiKey:      strings.TrimSpace(cfg.APIKey),
		model:       model,
		temperature: cfg.Temperature,
		http:        &http.Client{Timeout: timeout},
	}, nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Chat 发送一次对话请求并返回首条回复文本。
func (c *Client) Chat(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: c.temperature,
		MaxTokens:   32,
	})
	if err != nil {
		return "", fmt.Errorf("编码 LLM 请求: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("创建 LLM 请求: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if c.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("LLM 请求超时")
		}
		return "", fmt.Errorf("连接 LLM 服务失败: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return "", fmt.Errorf("读取 LLM 响应失败: %w", err)
	}
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return "", fmt.Errorf("LLM 认证失败，请检查 API Key")
	case response.StatusCode == http.StatusNotFound:
		return "", fmt.Errorf("LLM 接口不存在，请检查 API 地址")
	case response.StatusCode == http.StatusTooManyRequests:
		return "", fmt.Errorf("LLM 请求过于频繁，请稍后重试")
	case response.StatusCode >= 500:
		return "", fmt.Errorf("LLM 服务暂时不可用（HTTP %d）", response.StatusCode)
	case response.StatusCode >= 400:
		return "", fmt.Errorf("LLM 请求失败（HTTP %d）", response.StatusCode)
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("解析 LLM 响应失败")
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("LLM 未返回可用回复")
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", fmt.Errorf("LLM 返回了空回复")
	}
	return content, nil
}

// Ping 发送一个最小请求，用于设置页测试连接。
func (c *Client) Ping(ctx context.Context) (string, error) {
	return c.Chat(ctx, "你是连接测试助手。", "请只回复 OK。")
}

func (c *Client) endpoint() string {
	base := strings.TrimRight(c.baseURL, "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}
