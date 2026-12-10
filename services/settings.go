package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/settings"
)

// SettingsView 是返回给前端的设置快照，不包含密码或密文。
type SettingsView struct {
	BaseURL           string `json:"baseUrl"`
	UID               string `json:"uid"`
	HasPassword       bool   `json:"hasPassword"`
	OCREnabled        bool   `json:"ocrEnabled"`
	HighAccuracyModel bool   `json:"highAccuracyModel"`
	CacheTTLHours     int    `json:"cacheTtlHours"`
	DataDir           string `json:"dataDir"`
	LogDir            string `json:"logDir"`
	OCRAvailable      bool   `json:"ocrAvailable"`
	OCRStatus         string `json:"ocrStatus"`
	AppVersion        string `json:"appVersion"`

	LLMBaseURL             string  `json:"llmBaseUrl"`
	LLMModel               string  `json:"llmModel"`
	HasLLMKey              bool    `json:"hasLlmKey"`
	LLMTemperature         float64 `json:"llmTemperature"`
	LLMTimeoutSeconds      int     `json:"llmTimeoutSeconds"`
	LLMConfigured          bool    `json:"llmConfigured"`
	AutoPracticeConsent    bool    `json:"autoPracticeConsent"`
	AutoPracticeRiskPhrase string  `json:"autoPracticeRiskPhrase"`
}

// ConnectionResult 是连接测试结果。
type ConnectionResult struct {
	OK        bool   `json:"ok"`
	Message   string `json:"message"`
	LatencyMs int64  `json:"latencyMs"`
}

// SettingsService 提供配置读写与本地数据管理。
type SettingsService struct {
	core *Core
}

// NewSettingsService 创建设置服务。
func NewSettingsService(core *Core) *SettingsService {
	return &SettingsService{core: core}
}

// ServiceName 返回服务名。
func (s *SettingsService) ServiceName() string { return "SettingsService" }

// GetSettings 返回设置；密码只以 hasPassword 表示。
func (s *SettingsService) GetSettings() SettingsView {
	saved := s.core.Settings.Get()
	return SettingsView{
		BaseURL:           saved.BaseURL,
		UID:               saved.UID,
		HasPassword:       s.core.Settings.HasPassword(),
		OCREnabled:        saved.OCREnabled,
		HighAccuracyModel: saved.HighAccuracyModel,
		CacheTTLHours:     saved.CacheTTLHours,
		DataDir:           s.core.Paths.DataDir,
		LogDir:            s.core.Paths.LogDir,
		OCRAvailable:      s.core.OCR.Available(),
		OCRStatus:         s.core.OCR.Status(),
		AppVersion:        s.core.Version,

		LLMBaseURL:             saved.LLMBaseURL,
		LLMModel:               saved.LLMModel,
		HasLLMKey:              s.core.Settings.HasLLMKey(),
		LLMTemperature:         saved.LLMTemperature,
		LLMTimeoutSeconds:      saved.LLMTimeoutSeconds,
		LLMConfigured:          s.core.Settings.IsLLMConfigured(),
		AutoPracticeConsent:    saved.AutoPracticeConsent,
		AutoPracticeRiskPhrase: settings.AutoPracticeRiskPhrase,
	}
}

// SaveLLMSettings 保存 LLM 连接配置，并返回不包含密钥的设置快照。
func (s *SettingsService) SaveLLMSettings(input settings.LLMSaveInput) (SettingsView, error) {
	if _, err := s.core.Settings.SaveLLM(input); err != nil {
		return s.GetSettings(), err
	}
	return s.GetSettings(), nil
}

// AcceptAutoPracticeRisk 校验确认文字并记录自动刷题风险同意状态。
func (s *SettingsService) AcceptAutoPracticeRisk(phrase string) (SettingsView, error) {
	if strings.TrimSpace(phrase) != settings.AutoPracticeRiskPhrase {
		return s.GetSettings(), fmt.Errorf("确认文字不一致，请完整输入后再继续")
	}
	if err := s.core.Settings.SetAutoPracticeConsent(true); err != nil {
		return s.GetSettings(), fmt.Errorf("保存风险确认状态失败: %w", err)
	}
	return s.GetSettings(), nil
}

// SaveSettings 保存配置并同步 API 地址、缓存 TTL、OCR 模型与会话状态。
func (s *SettingsService) SaveSettings(input settings.SaveInput) (SettingsView, error) {
	old := s.core.Settings.Get()
	updated, err := s.core.Settings.Save(input)
	if err != nil {
		return s.GetSettings(), err
	}
	if err := s.core.ApplySettingsSideEffects(old, updated); err != nil {
		s.core.Logger.Warn("应用设置副作用失败", "err", err)
	}
	if old.BaseURL == updated.BaseURL && (old.UID != updated.UID || input.Password != "") {
		s.core.Auth.ResetSession(updated.UID)
	}
	return s.GetSettings(), nil
}

// TestConnection 只请求验证码接口，验证地址可达，不使用账号密码。
func (s *SettingsService) TestConnection() (ConnectionResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	start := time.Now()
	_, err := s.core.API.GetCaptcha(ctx)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return ConnectionResult{OK: false, Message: api.UserMessage(err), LatencyMs: latency}, nil
	}
	return ConnectionResult{OK: true, Message: "连接成功，已获取验证码", LatencyMs: latency}, nil
}

// ClearCache 清除题库缓存与答案缓存，保留设置与日志。
func (s *SettingsService) ClearCache() error {
	if err := s.core.Cache.Clear(); err != nil {
		return err
	}
	return s.core.Answers.Clear()
}

// ClearAllData 清除配置、缓存、答案、提交索引、错题本与日志内容。
func (s *SettingsService) ClearAllData() error {
	if err := s.core.Cache.Clear(); err != nil {
		return err
	}
	if err := s.core.Answers.Clear(); err != nil {
		return err
	}
	if err := s.core.Submissions.Clear(); err != nil {
		return err
	}
	if s.core.Progress != nil {
		s.core.Progress.Invalidate()
	}
	if err := s.core.WrongBook.Reset(); err != nil {
		return err
	}
	if err := s.core.Settings.Clear(); err != nil {
		return err
	}
	_ = os.RemoveAll(s.core.Paths.ModelsDir)
	for _, name := range []string{"app.log", "app.log.1"} {
		_ = os.Truncate(filepath.Join(s.core.Paths.LogDir, name), 0)
	}
	if err := s.core.API.SetBaseURL(settings.DefaultBaseURL); err != nil {
		return err
	}
	s.core.Cache.SetTTL(time.Duration(settings.DefaultCacheTTLHours) * time.Hour)
	if s.core.OCR != nil {
		_ = s.core.OCR.SetHighAccuracy(false)
	}
	s.core.Auth.ResetSession("")
	return nil
}
