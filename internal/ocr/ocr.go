// Package ocr 封装 ddddocr 验证码识别，并在资源缺失时提供明确的降级状态。
//
// onnxruntime 的初始化在进程内只能成功一次，因此运行时路径必须在首次识别前确定。
// 识别器用互斥锁串行化，符合单用户桌面应用的低频调用场景。
package ocr

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	ddddocr "github.com/okatu-loli/ddddocr-go"
)

const confidenceThreshold = 0.5

// Recognizer 是验证码识别接口。
type Recognizer interface {
	// Recognize 返回去除空白后的验证码文本；低置信度或解码失败返回错误。
	Recognize(ctx context.Context, imageBytes []byte) (string, error)
	// Available 表示模型与运行时已就绪。
	Available() bool
	// Status 返回面向用户的能力说明。
	Status() string
	// Warmup 触发模型与运行时初始化。
	Warmup(ctx context.Context) error
	// Close 释放识别器资源；进程退出时调用。
	Close() error
}

// Config 指定资源搜索目录。路径按顺序取第一个存在的组合。
type Config struct {
	ModelDirs   []string
	RuntimeCandidates []string
	HighAccuracy bool
	Logger       *slog.Logger
}

// Engine 是 ddddocr 的识别器实现。
type Engine struct {
	mu           sync.Mutex
	logger       *slog.Logger
	modelDir     string
	runtimePath  string
	highAccuracy bool
	available    bool
	status       string
	client       *ddddocr.Client
}

// New 探测模型与运行时资源；缺失时返回一个不可用但可查询状态的 Engine。
func New(cfg Config) *Engine {
	engine := &Engine{
		logger:       cfg.Logger,
		highAccuracy: cfg.HighAccuracy,
	}
	engine.modelDir = findModelDir(cfg.ModelDirs)
	engine.runtimePath = findRuntime(cfg.RuntimeCandidates)
	if engine.modelDir == "" {
		engine.status = "自动识别不可用：未找到 OCR 模型目录（models/common_old.onnx 与 charsets.json）"
		return engine
	}
	if engine.runtimePath == "" {
		engine.status = "自动识别不可用：未找到 onnxruntime.dll"
		return engine
	}
	engine.available = true
	engine.status = "自动识别可用"
	engine.client = engine.newClient()
	return engine
}

// SetHighAccuracy 切换高精度模型；模型文件缺失时返回错误并保持原状态。
func (e *Engine) SetHighAccuracy(enabled bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.modelDir == "" {
		return fmt.Errorf("OCR 模型目录不可用")
	}
	modelName := "common_old.onnx"
	if enabled {
		modelName = "common.onnx"
	}
	if _, err := os.Stat(filepath.Join(e.modelDir, modelName)); err != nil {
		return fmt.Errorf("模型文件 %s 不存在: %w", modelName, err)
	}
	e.highAccuracy = enabled
	e.client = e.newClient()
	return nil
}

// Available 返回识别能力是否可用。
func (e *Engine) Available() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.available
}

// Status 返回当前识别能力说明。
func (e *Engine) Status() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

// Recognize 识别验证码图片。
//
// 识别在互斥锁内同步执行，ctx 只用于进入前与结束后检查取消；
// ddddocr 不支持中途取消推理。
func (e *Engine) Recognize(ctx context.Context, imageBytes []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.available || e.client == nil {
		return "", fmt.Errorf("%s", e.status)
	}
	img, err := ddddocr.DecodeImage(imageBytes)
	if err != nil {
		return "", fmt.Errorf("解码验证码图片: %w", err)
	}
	start := time.Now()
	output, err := e.client.OCRImage(img, ddddocr.OCROptions{PNGFix: true, Probability: true})
	elapsed := time.Since(start)
	if err != nil {
		e.markUnavailableLocked(err)
		return "", fmt.Errorf("验证码识别失败: %w", err)
	}
	if e.logger != nil {
		e.logger.Info("ocr", "durationMs", elapsed.Milliseconds())
	}
	probability, ok := output.(ddddocr.OCRProbability)
	if !ok {
		if text, isString := output.(string); isString {
			return cleanText(text), nil
		}
		return "", fmt.Errorf("验证码识别返回未知类型 %T", output)
	}
	if probability.Confidence < confidenceThreshold {
		return "", fmt.Errorf("验证码识别置信度过低（%.2f）", probability.Confidence)
	}
	text := cleanText(probability.Text)
	if text == "" {
		return "", fmt.Errorf("验证码识别结果为空")
	}
	return text, nil
}

// Warmup 用一张空白图片触发运行时与模型加载，避免首次登录等待。
func (e *Engine) Warmup(ctx context.Context) error {
	if !e.Available() {
		return fmt.Errorf("%s", e.Status())
	}
	e.mu.Lock()
	if !e.available || e.client == nil {
		e.mu.Unlock()
		return fmt.Errorf("%s", e.status)
	}
	blank := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			blank.Set(x, y, color.White)
		}
	}
	_, err := e.client.OCRImage(blank, ddddocr.OCROptions{Probability: true})
	if err != nil {
		e.markUnavailableLocked(err)
	}
	e.mu.Unlock()
	return err
}

// Close 当前实现不销毁进程级 ONNX Runtime；进程退出时由系统回收。
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.client = nil
	e.available = false
	return nil
}

func (e *Engine) newClient() *ddddocr.Client {
	return ddddocr.NewClient(ddddocr.ClientConfig{
		AssetsDir:    e.modelDir,
		RuntimePath:  e.runtimePath,
		UseBetaModel: e.highAccuracy,
	})
}

func (e *Engine) markUnavailableLocked(err error) {
	e.available = false
	e.status = "自动识别不可用：" + err.Error()
	if e.logger != nil {
		e.logger.Warn("OCR 已降级为手动模式", "err", err)
	}
}

func cleanText(text string) string {
	return strings.Join(strings.Fields(text), "")
}

func findModelDir(candidates []string) string {
	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "charsets.json")); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "common_old.onnx")); err != nil {
			continue
		}
		return dir
	}
	return ""
}

func findRuntime(candidates []string) string {
	if env := os.Getenv("ONNXRUNTIME_SHARED_LIBRARY_PATH"); env != "" {
		if _, err := os.Stat(env); err == nil {
			return env
		}
	}
	for _, path := range candidates {
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}
