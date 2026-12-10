// Package logging 提供写入应用日志文件的 slog Logger。
//
// 日志文件超过 5MB 时轮转为 app.log.1，只保留一份历史文件。
// 日志字段中的学号统一脱敏，密码、Cookie 与验证码不得进入日志调用。
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

const (
	maxLogSize = 5 * 1024 * 1024
	logName    = "app.log"
)

// rotatingWriter 在每次写入前检查文件大小并在超过阈值时轮转。
// 单进程内用互斥锁串行化，日志量小，无需异步写入。
type rotatingWriter struct {
	mu   sync.Mutex
	path string
	file *os.File
	size int64
}

func newRotatingWriter(dir string) (*rotatingWriter, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建日志目录: %w", err)
	}
	path := filepath.Join(dir, logName)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("打开日志文件: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("读取日志文件状态: %w", err)
	}
	return &rotatingWriter{path: path, file: file, size: info.Size()}, nil
}

func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size+int64(len(p)) > maxLogSize {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingWriter) rotate() error {
	if err := w.file.Close(); err != nil {
		return err
	}
	backup := w.path + ".1"
	_ = os.Remove(backup)
	if err := os.Rename(w.path, backup); err != nil {
		return fmt.Errorf("轮转日志文件: %w", err)
	}
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("重建日志文件: %w", err)
	}
	w.file = file
	w.size = 0
	return nil
}

func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.file.Close()
}

// New 创建文本日志 Logger。dir 为日志目录，debug 为 true 时同时输出到 stderr。
// 返回的 io.Closer 必须在应用退出时关闭。
func New(dir string, debug bool) (*slog.Logger, io.Closer, error) {
	writer, err := newRotatingWriter(dir)
	if err != nil {
		return nil, nil, err
	}
	var output io.Writer = writer
	if debug {
		output = io.MultiWriter(writer, os.Stderr)
	}
	handler := slog.NewTextHandler(output, &slog.HandlerOptions{Level: slog.LevelInfo})
	return slog.New(handler), writer, nil
}

// MaskUID 对学号脱敏：保留前 4 位与后 2 位。
// 长度不足 7 位时整体替换为 ***，避免短 ID 被还原。
func MaskUID(uid string) string {
	if len(uid) < 7 {
		if uid == "" {
			return ""
		}
		return "***"
	}
	return uid[:4] + "***" + uid[len(uid)-2:]
}
