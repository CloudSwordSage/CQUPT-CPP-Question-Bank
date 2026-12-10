// Package api 封装内网刷题平台的 HTTP 接口、Cookie 会话与错误映射。
//
// 所有请求共享一个内存 CookieJar；会话失效时通过注入的重登函数恢复一次。
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	refererIndex      = "index.html"
	refererPractice   = "practice.html"
	refererLog        = "practice-log.html"
	refererStats      = "stats.html"
	userAgent         = "CQUPT-CPP-Question-Bank/0.1.0"
	maxResponseBytes  = 20 << 20
)

// Client 是平台 HTTP 客户端。BaseURL 可在设置页修改，修改时清空 Cookie。
type Client struct {
	mu         sync.RWMutex
	baseURL    *url.URL
	httpClient *http.Client
	jar        http.CookieJar
	logger     *slog.Logger

	reauth       func(context.Context) error
	reauthMu     sync.Mutex
	authRevision atomic.Int64
}

// New 创建客户端。baseURL 必须已经过 settings.NormalizeBaseURL 校验。
func New(baseURL string, logger *slog.Logger) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("解析服务器地址: %w", err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("创建 Cookie 容器: %w", err)
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &Client{
		baseURL: parsed,
		httpClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
			Jar:       jar,
		},
		jar:    jar,
		logger: logger,
	}, nil
}

// SetBaseURL 切换服务器地址并清空内存会话。
func (c *Client) SetBaseURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("解析服务器地址: %w", err)
	}
	c.mu.Lock()
	c.baseURL = parsed
	c.mu.Unlock()
	c.ResetSession()
	return nil
}

// BaseURL 返回当前服务器地址（不含尾部斜杠）。
func (c *Client) BaseURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return strings.TrimRight(c.baseURL.String(), "/")
}

// ResetSession 清空内存 Cookie，下次请求等同未登录。
func (c *Client) ResetSession() {
	// 用 SetCookies 逐域清除会遗漏未知域；直接替换 CookieJar 最可靠。
	jar, err := cookiejar.New(nil)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.jar = jar
	c.httpClient.Jar = jar
	c.mu.Unlock()
}

// SetReauthenticator 注入自动重登函数。业务请求遇到会话失效时最多调用一次并重放请求。
func (c *Client) SetReauthenticator(fn func(context.Context) error) {
	c.reauthMu.Lock()
	defer c.reauthMu.Unlock()
	c.reauth = fn
}

func (c *Client) absoluteURL(path string, query url.Values) string {
	c.mu.RLock()
	base := c.baseURL
	c.mu.RUnlock()
	target := *base
	target.Path = strings.TrimRight(base.Path, "/") + path
	target.RawQuery = query.Encode()
	return target.String()
}

func (c *Client) referer(name string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return strings.TrimRight(c.baseURL.String(), "/") + "/" + name
}

// envelope 是平台统一响应外壳；错误消息字段名兼容 msg/message。
type envelope struct {
	OK      bool            `json:"ok"`
	Code    int             `json:"code"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
	Msg     string          `json:"msg"`
}

func (e envelope) errorMessage() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Msg
}

// request 执行一次业务请求，处理会话重登与 GET 重试。
func (c *Client) request(ctx context.Context, op, method, path string, query url.Values, referer string, body any, out any) error {
	revision := c.authRevision.Load()
	err := c.requestOnce(ctx, op, method, path, query, referer, body, out)
	if err == nil {
		return nil
	}
	if IsAuthRequired(err) && op != "login" && op != "captcha" {
		if reauthErr := c.reauthenticate(ctx, revision); reauthErr != nil {
			return reauthErr
		}
		return c.requestOnce(ctx, op, method, path, query, referer, body, out)
	}
	if method != http.MethodGet {
		return err
	}
	// GET 幂等请求允许两次退避重试；会话失效与业务错误不重试。
	if !isRetryable(err) {
		return err
	}
	for _, delay := range []time.Duration{250 * time.Millisecond, 750 * time.Millisecond} {
		select {
		case <-ctx.Done():
			return &NetworkError{Op: op, Err: ctx.Err()}
		case <-time.After(delay):
		}
		if err = c.requestOnce(ctx, op, method, path, query, referer, body, out); err == nil {
			return nil
		}
		if !isRetryable(err) {
			return err
		}
	}
	return err
}

func isRetryable(err error) bool {
	var netErr *NetworkError
	if errors.As(err, &netErr) {
		return true
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status >= 500
	}
	return false
}

func (c *Client) reauthenticate(ctx context.Context, revision int64) error {
	c.reauthMu.Lock()
	defer c.reauthMu.Unlock()
	// 另一个并发请求已经完成重登时，直接让调用方重放，避免重复登录。
	if c.authRevision.Load() != revision {
		return nil
	}
	if c.reauth == nil {
		return &AuthRequiredError{Op: "reauth"}
	}
	if err := c.reauth(ctx); err != nil {
		return err
	}
	c.authRevision.Add(1)
	return nil
}

func (c *Client) requestOnce(ctx context.Context, op, method, path string, query url.Values, referer string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s: 编码请求体: %w", op, err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.absoluteURL(path, query), reader)
	if err != nil {
		return &NetworkError{Op: op, Err: err}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", c.referer(referer))
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	start := time.Now()
	resp, err := c.httpClient.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		if ctx.Err() != nil {
			return &NetworkError{Op: op, Err: ctx.Err()}
		}
		return &NetworkError{Op: op, Err: err}
	}
	defer resp.Body.Close()
	c.logger.Info("http", "op", op, "method", method, "path", path, "status", resp.StatusCode, "durationMs", elapsed.Milliseconds())

	if resp.StatusCode == http.StatusUnauthorized {
		return &AuthRequiredError{Op: op}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return &NetworkError{Op: op, Err: err}
	}
	if resp.StatusCode >= 500 {
		return &APIError{Op: op, Status: resp.StatusCode, Message: strings.TrimSpace(string(data))}
	}
	if resp.StatusCode >= 400 {
		return &APIError{Op: op, Status: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return &DecodeError{Op: op, Detail: "空响应"}
	}
	contentType := resp.Header.Get("Content-Type")
	if strings.Contains(contentType, "text/html") || trimmed[0] == '<' {
		return &AuthRequiredError{Op: op}
	}

	var env envelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		c.logger.Warn("响应解析失败", "op", op, "status", resp.StatusCode, "bodyPrefix", truncateForLog(trimmed))
		return &DecodeError{Op: op, Detail: truncateForLog(trimmed)}
	}
	if !env.OK || env.Code != 0 {
		message := env.errorMessage()
		if isAuthMessage(message) {
			return &AuthRequiredError{Op: op}
		}
		return &APIError{Op: op, Status: resp.StatusCode, Code: env.Code, Message: message}
	}
	if err := decodeData(env.Data, out); err != nil {
		c.logger.Warn("响应数据解析失败", "op", op, "err", err)
		return &DecodeError{Op: op, Detail: err.Error()}
	}
	return nil
}

// GetCaptcha 获取验证码图片并保存 JSESSIONID。
func (c *Client) GetCaptcha(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.absoluteURL("/api/captcha", nil), nil)
	if err != nil {
		return nil, &NetworkError{Op: "captcha", Err: err}
	}
	req.Header.Set("Accept", "image/*")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", c.referer(refererIndex))
	start := time.Now()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &NetworkError{Op: "captcha", Err: err}
	}
	defer resp.Body.Close()
	c.logger.Info("http", "op", "captcha", "method", http.MethodGet, "path", "/api/captcha", "status", resp.StatusCode, "durationMs", time.Since(start).Milliseconds())
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, &AuthRequiredError{Op: "captcha"}
	}
	if resp.StatusCode >= 400 {
		return nil, &APIError{Op: "captcha", Status: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, &NetworkError{Op: "captcha", Err: err}
	}
	if len(data) == 0 {
		return nil, &DecodeError{Op: "captcha", Detail: "验证码图片为空"}
	}
	if strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		return nil, &AuthRequiredError{Op: "captcha"}
	}
	return data, nil
}

// Login 提交学号、密码与验证码；密码仅存在于本次请求体。
func (c *Client) Login(ctx context.Context, uid, password, captcha string) error {
	payload := map[string]string{
		"uid":     uid,
		"pwd":     password,
		"captcha": captcha,
	}
	return c.request(ctx, "login", http.MethodPost, "/api/login", nil, refererIndex, payload, nil)
}

// GetMe 读取当前登录用户信息。
func (c *Client) GetMe(ctx context.Context) (*User, error) {
	var user User
	if err := c.request(ctx, "getMe", http.MethodGet, "/api/me", nil, refererStats, nil, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// GetChapters 读取章节列表。
func (c *Client) GetChapters(ctx context.Context) ([]Chapter, error) {
	var payload struct {
		Rows []Chapter `json:"rows"`
	}
	if err := c.request(ctx, "getChapters", http.MethodGet, "/api/practice/chapters", nil, refererPractice, nil, &payload); err != nil {
		return nil, err
	}
	return payload.Rows, nil
}

// GetPrograms 读取章节内的程序列表。
func (c *Client) GetPrograms(ctx context.Context, chapterID int) ([]Program, error) {
	query := url.Values{"chapter": {strconv.Itoa(chapterID)}}
	var payload struct {
		Rows []Program `json:"rows"`
	}
	if err := c.request(ctx, "getPrograms", http.MethodGet, "/api/practice/progs", query, refererPractice, nil, &payload); err != nil {
		return nil, err
	}
	return payload.Rows, nil
}

// GetQuestions 读取程序下的题目与共享代码。
func (c *Client) GetQuestions(ctx context.Context, progAutoID int) (*RawProgramQuestions, error) {
	query := url.Values{"prog": {strconv.Itoa(progAutoID)}}
	var payload RawProgramQuestions
	if err := c.request(ctx, "getQuestions", http.MethodGet, "/api/practice/questions", query, refererPractice, nil, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

// SubmitAnswer 提交单个答案；POST 不自动重试。
func (c *Client) SubmitAnswer(ctx context.Context, qid int, answer string) (*SubmitResult, error) {
	payload := map[string]any{"qid": qid, "ans": answer}
	var result SubmitResult
	if err := c.request(ctx, "submitAnswer", http.MethodPost, "/api/practice/answer", nil, refererPractice, payload, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetLog 读取一页提交历史。
func (c *Client) GetLog(ctx context.Context, page int) (*LogData, error) {
	query := url.Values{"pn": {strconv.Itoa(page)}}
	var payload LogData
	if err := c.request(ctx, "getLog", http.MethodGet, "/api/practice/log", query, refererLog, nil, &payload); err != nil {
		return nil, err
	}
	if payload.Rows == nil {
		payload.Rows = []LogRow{}
	}
	return &payload, nil
}

// GetStats 读取章节统计与未做清单的一页。
func (c *Client) GetStats(ctx context.Context, chapterID, page, pageSize int) (*StatsData, error) {
	query := url.Values{
		"chpid": {strconv.Itoa(chapterID)},
		"pn":    {strconv.Itoa(page)},
		"ps":    {strconv.Itoa(pageSize)},
	}
	var payload StatsData
	if err := c.request(ctx, "getStats", http.MethodGet, "/api/stats", query, refererStats, nil, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func truncateForLog(data []byte) string {
	const limit = 200
	text := strings.TrimSpace(string(data))
	if len(text) > limit {
		return text[:limit] + "..."
	}
	return text
}

