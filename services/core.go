// Package services 是 Wails 服务层：参数校验、DTO 转换与错误映射。
//
// 服务方法只暴露给前端稳定的契约，平台细节由 internal 包负责。
package services

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/answers"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/api"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/auth"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/cache"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/history"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/logging"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/ocr"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/paths"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/practice"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/progress"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/settings"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/stats"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/submissions"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/wrongbook"
)

// Core 汇总所有后端依赖，由 main 构造一次并注入各个服务。
type Core struct {
	App     *application.App
	Version string

	Paths     paths.Paths
	Logger    *slog.Logger
	logCloser io.Closer

	Settings    *settings.Store
	API         *api.Client
	Auth        *auth.Manager
	Cache       *cache.Store
	Answers     *answers.Store
	Submissions *submissions.Store
	OCR         *ocr.Engine

	Practice   *practice.Service
	History    *history.Service
	Stats      *stats.Service
	Progress   *progress.Service
	WrongBook  *wrongbook.Service
}

// NewCore 初始化数据目录、日志、配置与全部业务依赖。
// 调用方必须在 application.New 之后调用 AttachApp。
func NewCore(version string) (*Core, error) {
	resolved, err := paths.Resolve()
	if err != nil {
		return nil, err
	}
	if err := resolved.Ensure(); err != nil {
		return nil, err
	}
	logger, closer, err := logging.New(resolved.LogDir, false)
	if err != nil {
		return nil, err
	}

	store, err := settings.NewStore(resolved.SettingsFile, settings.NewPlatformSecretStore())
	if err != nil {
		closer.Close()
		return nil, err
	}
	saved := store.Get()
	client, err := api.New(saved.BaseURL, logger)
	if err != nil {
		closer.Close()
		return nil, err
	}
	answerStore, err := answers.Open(resolved.AnswersFile)
	if err != nil {
		closer.Close()
		return nil, err
	}
	submissionStore, err := submissions.Open(resolved.SubmissionsFile)
	if err != nil {
		closer.Close()
		return nil, err
	}
	ttl := time.Duration(saved.CacheTTLHours) * time.Hour
	cacheStore := cache.New(resolved.CacheDir, ttl)

	core := &Core{
		Version:     version,
		Paths:       resolved,
		Logger:      logger,
		logCloser:   closer,
		Settings:    store,
		API:         client,
		Cache:       cacheStore,
		Answers:     answerStore,
		Submissions: submissionStore,
	}
	core.OCR = ocr.New(ocr.Config{
		ModelDirs:        modelDirectories(resolved.ModelsDir),
		RuntimeCandidates: runtimeCandidates(),
		HighAccuracy:     saved.HighAccuracyModel,
		Logger:           logger,
	})
	core.Auth = auth.NewManager(client, store, core.OCR, logger, core)
	core.Practice = practice.NewService(client, cacheStore, logger)
	core.History = history.NewService(client, submissionStore, logger)
	core.Stats = stats.NewService(client)
	core.Progress = progress.NewService(client, submissionStore, core.Practice, logger)
	core.WrongBook, err = wrongbook.NewService(client, submissionStore, core.Practice, resolved.WrongBookFile, logger, core)
	if err != nil {
		closer.Close()
		return nil, err
	}
	return core, nil
}

// AttachApp 绑定 Wails 应用实例，之后才能发送事件与打开保存对话框。
func (c *Core) AttachApp(app *application.App) {
	c.App = app
}

// Emit 实现事件发送接口。
func (c *Core) Emit(name string, data any) {
	if c.App == nil {
		return
	}
	c.App.Event.Emit(name, data)
}

// StartBackground 启动非阻塞的 OCR 预热。资源不可用时直接跳过。
func (c *Core) StartBackground() {
	go func() {
		if !c.OCR.Available() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := c.OCR.Warmup(ctx); err != nil {
			c.Logger.Warn("OCR 预热失败，登录时将回退手动验证码", "err", err)
		}
	}()
}

// Close 释放日志文件等进程级资源。
func (c *Core) Close() {
	if c.logCloser != nil {
		_ = c.logCloser.Close()
	}
}

// ApplySettingsSideEffects 在设置保存后同步运行时依赖。
// baseURL 变化会清空会话、题库缓存、答案缓存、提交索引与错题本。
func (c *Core) ApplySettingsSideEffects(old, updated settings.Settings) error {
	if old.BaseURL != updated.BaseURL {
		if err := c.API.SetBaseURL(updated.BaseURL); err != nil {
			return err
		}
		if err := c.Cache.Clear(); err != nil {
			return err
		}
		if err := c.Answers.Clear(); err != nil {
			return err
		}
		if err := c.Submissions.Clear(); err != nil {
			return err
		}
		if err := c.WrongBook.Reset(); err != nil {
			return err
		}
		if c.Progress != nil {
			c.Progress.Invalidate()
		}
		c.Auth.ResetSession(updated.UID)
	}
	ttl := time.Duration(updated.CacheTTLHours) * time.Hour
	c.Cache.SetTTL(ttl)
	if c.OCR != nil {
		if err := c.OCR.SetHighAccuracy(updated.HighAccuracyModel); err != nil {
			c.Logger.Warn("切换高精度模型失败，保持原模型", "err", err)
		}
	}
	return nil
}

func modelDirectories(perUser string) []string {
	result := []string{perUser}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		result = append(result, filepath.Join(exeDir, "models"))
	}
	if cwd, err := os.Getwd(); err == nil {
		result = append(result, filepath.Join(cwd, "models"), filepath.Join(cwd, "assets", "models"))
	}
	return result
}

func runtimeCandidates() []string {
	result := make([]string, 0, 4)
	if exe, err := os.Executable(); err == nil {
		result = append(result, filepath.Join(filepath.Dir(exe), "onnxruntime.dll"))
	}
	if cwd, err := os.Getwd(); err == nil {
		result = append(result, filepath.Join(cwd, "onnxruntime.dll"))
		result = append(result, filepath.Join(cwd, "third_party", "onnxruntime", "win64", "onnxruntime.dll"))
	}
	return result
}
