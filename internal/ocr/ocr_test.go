package ocr

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"
)

// TestEngineWarmup 验证本机模型与 ONNX Runtime 可加载；资源缺失时跳过，
// 保证没有大文件的 CI 仍可运行单元测试。
func TestEngineWarmup(t *testing.T) {
	if _, err := os.Stat("../../assets/models/common_old.onnx"); err != nil {
		t.Skip("本机未提供 OCR 模型，跳过集成测试")
	}
	if _, err := os.Stat("../../third_party/onnxruntime/win64/onnxruntime.dll"); err != nil {
		t.Skip("本机未提供 onnxruntime.dll，跳过集成测试")
	}
	engine := New(Config{
		ModelDirs:         []string{"../../assets/models"},
		RuntimeCandidates: []string{"../../third_party/onnxruntime/win64/onnxruntime.dll"},
		Logger:            slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if !engine.Available() {
		t.Fatalf("OCR 不可用: %s", engine.Status())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := engine.Warmup(ctx); err != nil {
		t.Fatalf("OCR 预热失败: %v", err)
	}
}
