// Package settings 负责应用配置的读取、校验、DPAPI 加密与原子写入。
//
// 配置文件只保存密码与 LLM 密钥密文；明文只在调用内存中短暂存在。
package settings

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// SchemaVersion 是当前配置文件结构版本，不匹配的旧文件会被备份后重建。
const SchemaVersion = 1

// DefaultBaseURL 是平台默认地址。
const DefaultBaseURL = "http://10.16.49.144:8082"

// DefaultCacheTTLHours 是缓存默认有效期。
const DefaultCacheTTLHours = 24

// DefaultLLMTemperature 是 LLM 默认温度。
const DefaultLLMTemperature = 0.2

// DefaultLLMTimeoutSeconds 是 LLM 请求默认超时。
const DefaultLLMTimeoutSeconds = 30

// AutoPracticeRiskPhrase 是首次启用自动刷题时必须原样输入的确认文字。
// 前端展示与后端校验共用该常量，避免两处文案漂移。
const AutoPracticeRiskPhrase = "我已阅读风险提示且自愿承担上述风险"

// SecretStore 抽象密码加解密，生产实现为 Windows DPAPI。
type SecretStore interface {
	Encrypt(plain []byte) ([]byte, error)
	Decrypt(cipher []byte) ([]byte, error)
}

// Settings 是 settings.json 的完整结构，EncryptedPassword 为 DPAPI 密文的 Base64。
type Settings struct {
	SchemaVersion     int    `json:"schemaVersion"`
	BaseURL           string `json:"baseUrl"`
	UID               string `json:"uid"`
	EncryptedPassword string `json:"encryptedPassword"`
	OCREnabled        bool   `json:"ocrEnabled"`
	HighAccuracyModel bool   `json:"highAccuracyModel"`
	CacheTTLHours     int    `json:"cacheTtlHours"`

	LLMBaseURL        string  `json:"llmBaseUrl"`
	LLMModel          string  `json:"llmModel"`
	LLMTemperature    float64 `json:"llmTemperature"`
	LLMTimeoutSeconds int     `json:"llmTimeoutSeconds"`
	EncryptedLLMKey   string  `json:"encryptedLlmKey"`

	AutoPracticeConsent bool `json:"autoPracticeConsent"`
}

// SaveInput 是前端保存设置时提交的字段；Password 为空表示保留原密码。
type SaveInput struct {
	BaseURL           string `json:"baseUrl"`
	UID               string `json:"uid"`
	Password          string `json:"password"`
	OCREnabled        bool   `json:"ocrEnabled"`
	HighAccuracyModel bool   `json:"highAccuracyModel"`
	CacheTTLHours     int    `json:"cacheTtlHours"`
}

// LLMSaveInput 是前端保存 LLM 配置时提交的字段。
// APIKey 为空表示保留原密钥；ClearKey 为 true 时删除已保存的密钥。
type LLMSaveInput struct {
	BaseURL        string  `json:"baseUrl"`
	Model          string  `json:"model"`
	APIKey         string  `json:"apiKey"`
	Temperature    float64 `json:"temperature"`
	TimeoutSeconds int     `json:"timeoutSeconds"`
	ClearKey       bool    `json:"clearKey"`
}

// Store 持有配置文件路径和内存中的当前配置，读写都经过互斥锁。
type Store struct {
	path    string
	secret  SecretStore
	mu      sync.Mutex
	current Settings
}

// NewStore 读取配置文件；文件不存在、损坏或版本不兼容时返回默认配置。
// 损坏文件会重命名为 settings.json.corrupt-<unix>，不会阻止应用启动。
func NewStore(path string, secret SecretStore) (*Store, error) {
	store := &Store{path: path, secret: secret}
	loaded, err := store.load()
	if err != nil {
		return nil, err
	}
	store.current = loaded
	return store, nil
}

func (s *Store) load() (Settings, error) {
	defaults := Settings{
		SchemaVersion: SchemaVersion,
		BaseURL:       DefaultBaseURL,
		OCREnabled:    true,
		CacheTTLHours: DefaultCacheTTLHours,
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaults, nil
		}
		return defaults, fmt.Errorf("读取配置文件: %w", err)
	}
	var loaded Settings
	if err := json.Unmarshal(data, &loaded); err != nil {
		s.backupCorrupt()
		return defaults, nil
	}
	if loaded.SchemaVersion != SchemaVersion {
		s.backupCorrupt()
		return defaults, nil
	}
	if loaded.BaseURL == "" {
		loaded.BaseURL = DefaultBaseURL
	}
	if loaded.CacheTTLHours <= 0 {
		loaded.CacheTTLHours = DefaultCacheTTLHours
	}
	if loaded.LLMBaseURL == "" && loaded.LLMModel == "" {
		loaded.LLMTemperature = DefaultLLMTemperature
	}
	if loaded.LLMTimeoutSeconds <= 0 {
		loaded.LLMTimeoutSeconds = DefaultLLMTimeoutSeconds
	}
	return loaded, nil
}

func (s *Store) backupCorrupt() {
	backup := fmt.Sprintf("%s.corrupt-%d", s.path, time.Now().Unix())
	_ = os.Rename(s.path, backup)
}

// Get 返回当前配置的副本。
func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

// HasPassword 表示是否已保存密码密文。
func (s *Store) HasPassword() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current.EncryptedPassword != ""
}

// Password 解密并返回密码明文；仅应在登录流程中调用。
func (s *Store) Password() (string, error) {
	s.mu.Lock()
	encrypted := s.current.EncryptedPassword
	s.mu.Unlock()
	if encrypted == "" {
		return "", fmt.Errorf("尚未保存密码")
	}
	cipher, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", fmt.Errorf("密码密文格式错误: %w", err)
	}
	plain, err := s.secret.Decrypt(cipher)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// Save 校验并持久化配置。BaseURL 非法或密码加密失败时不修改现有配置。
func (s *Store) Save(in SaveInput) (Settings, error) {
	baseURL, err := NormalizeBaseURL(in.BaseURL)
	if err != nil {
		return Settings{}, err
	}
	ttl := in.CacheTTLHours
	if ttl <= 0 {
		ttl = DefaultCacheTTLHours
	}
	if ttl > 24*30 {
		ttl = 24 * 30
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	next := Settings{
		SchemaVersion:       SchemaVersion,
		BaseURL:             baseURL,
		UID:                 strings.TrimSpace(in.UID),
		EncryptedPassword:   s.current.EncryptedPassword,
		OCREnabled:          in.OCREnabled,
		HighAccuracyModel:   in.HighAccuracyModel,
		CacheTTLHours:       ttl,
		LLMBaseURL:          s.current.LLMBaseURL,
		LLMModel:            s.current.LLMModel,
		LLMTemperature:      s.current.LLMTemperature,
		LLMTimeoutSeconds:   s.current.LLMTimeoutSeconds,
		EncryptedLLMKey:     s.current.EncryptedLLMKey,
		AutoPracticeConsent: s.current.AutoPracticeConsent,
	}
	if in.Password != "" {
		cipher, err := s.secret.Encrypt([]byte(in.Password))
		if err != nil {
			return Settings{}, err
		}
		next.EncryptedPassword = base64.StdEncoding.EncodeToString(cipher)
	}
	if err := writeAtomic(s.path, next); err != nil {
		return Settings{}, err
	}
	s.current = next
	return next, nil
}

// Clear 删除配置文件并恢复默认配置。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("删除配置文件: %w", err)
	}
	s.current = Settings{
		SchemaVersion:     SchemaVersion,
		BaseURL:           DefaultBaseURL,
		OCREnabled:        true,
		CacheTTLHours:     DefaultCacheTTLHours,
		LLMTemperature:    DefaultLLMTemperature,
		LLMTimeoutSeconds: DefaultLLMTimeoutSeconds,
	}
	return nil
}

// HasLLMKey 表示是否已保存 LLM API Key 密文。
func (s *Store) HasLLMKey() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current.EncryptedLLMKey != ""
}

// LLMKey 解密并返回 LLM API Key；未保存时返回空字符串。
func (s *Store) LLMKey() (string, error) {
	s.mu.Lock()
	encrypted := s.current.EncryptedLLMKey
	s.mu.Unlock()
	if encrypted == "" {
		return "", nil
	}
	cipher, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", fmt.Errorf("LLM 密钥密文格式错误: %w", err)
	}
	plain, err := s.secret.Decrypt(cipher)
	if err != nil {
		return "", fmt.Errorf("解密 LLM 密钥: %w", err)
	}
	return string(plain), nil
}

// IsLLMConfigured 表示 API 地址与模型均已填写；密钥可选，兼容本地模型。
func (s *Store) IsLLMConfigured() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current.LLMBaseURL != "" && s.current.LLMModel != ""
}

// SaveLLM 保存 LLM 配置。APIKey 为空时保留现有密文；ClearKey 为 true 时删除密钥。
func (s *Store) SaveLLM(in LLMSaveInput) (Settings, error) {
	baseURL, err := NormalizeLLMBaseURL(in.BaseURL)
	if err != nil {
		return Settings{}, err
	}
	model := strings.TrimSpace(in.Model)
	if baseURL == "" && model != "" {
		return Settings{}, fmt.Errorf("LLM API 地址不能为空")
	}
	if baseURL != "" && model == "" {
		return Settings{}, fmt.Errorf("LLM 模型不能为空")
	}
	if in.Temperature < 0 || in.Temperature > 2 {
		return Settings{}, fmt.Errorf("LLM 温度必须在 0 到 2 之间")
	}
	timeout := in.TimeoutSeconds
	if timeout == 0 {
		timeout = DefaultLLMTimeoutSeconds
	}
	if timeout < 5 || timeout > 120 {
		return Settings{}, fmt.Errorf("LLM 请求超时必须在 5 到 120 秒之间")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if baseURL != "" && in.APIKey == "" && !in.ClearKey && s.current.EncryptedLLMKey != "" && baseURL != s.current.LLMBaseURL {
		return Settings{}, fmt.Errorf("更改 LLM API 地址后需要重新输入 API Key")
	}

	next := s.current
	next.LLMBaseURL = baseURL
	next.LLMModel = model
	next.LLMTemperature = in.Temperature
	next.LLMTimeoutSeconds = timeout
	if in.ClearKey {
		next.EncryptedLLMKey = ""
	}
	if in.APIKey != "" {
		cipher, err := s.secret.Encrypt([]byte(in.APIKey))
		if err != nil {
			return Settings{}, err
		}
		next.EncryptedLLMKey = base64.StdEncoding.EncodeToString(cipher)
	}
	if err := writeAtomic(s.path, next); err != nil {
		return Settings{}, err
	}
	s.current = next
	return next, nil
}

// SetAutoPracticeConsent 记录或撤销自动刷题风险同意状态。
func (s *Store) SetAutoPracticeConsent(value bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.current
	next.AutoPracticeConsent = value
	if err := writeAtomic(s.path, next); err != nil {
		return err
	}
	s.current = next
	return nil
}

// NormalizeLLMBaseURL 校验并规范化 LLM API 地址，允许为空以清除配置。
// 末尾的 /chat/completions 会被去掉，避免客户端重复拼接。
func NormalizeLLMBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("LLM API 地址格式错误: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("LLM API 地址必须以 http:// 或 https:// 开头")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("LLM API 地址缺少主机名")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.Path = strings.TrimSuffix(parsed.Path, "/chat/completions")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

// NormalizeBaseURL 去除首尾空白和尾部斜杠，只接受带主机的 http/https 地址。
func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("服务器地址不能为空")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("服务器地址格式错误: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("服务器地址必须以 http:// 或 https:// 开头")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("服务器地址缺少主机名")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

// NewPlatformSecretStore 返回当前平台的密码加解密实现；Windows 上为 DPAPI。
func NewPlatformSecretStore() SecretStore { return newPlatformSecretStore() }

func writeAtomic(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建配置目录: %w", err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时配置文件: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return fmt.Errorf("设置配置文件权限: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("写入临时配置文件: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("同步临时配置文件: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("关闭临时配置文件: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("替换配置文件: %w", err)
	}
	return nil
}
