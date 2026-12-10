// Package cache 实现 JSON 文件缓存：TTL、原子写、损坏文件备份重建。
//
// 缓存条目统一带 schemaVersion、fetchedAt 与 sourceUrl，
// 调用方据此判断数据来源与新鲜度。
package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// SchemaVersion 是缓存条目结构版本。
const SchemaVersion = 1

var (
	// ErrNotFound 表示缓存不存在、已损坏或版本不兼容。
	ErrNotFound = errors.New("缓存不存在")
	// ErrExpired 表示缓存存在但已超过 TTL，调用方应重新请求。
	ErrExpired = errors.New("缓存已过期")
)

var validKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Entry 是缓存条目的统一外壳。
type Entry[T any] struct {
	SchemaVersion int       `json:"schemaVersion"`
	FetchedAt     time.Time `json:"fetchedAt"`
	SourceURL     string    `json:"sourceUrl"`
	Data          T         `json:"data"`
}

// Store 管理一个目录下的缓存文件。
type Store struct {
	dir string
	ttl time.Duration
	mu  sync.Mutex
}

// New 创建缓存 Store；dir 不存在时由首次写入创建。
func New(dir string, ttl time.Duration) *Store {
	return &Store{dir: dir, ttl: ttl}
}

// SetTTL 更新缓存有效期，调用方在设置变化时同步。
func (s *Store) SetTTL(ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ttl = ttl
}

// TTL 返回当前缓存有效期。
func (s *Store) TTL() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ttl
}

// Path 返回键对应的文件路径，供导出与诊断使用。
func (s *Store) Path(key string) string {
	return filepath.Join(s.dir, key+".json")
}

// Read 读取并校验缓存条目。
//
// 返回 ErrNotFound 表示文件不存在、损坏或版本不兼容；返回 ErrExpired 表示
// 数据仍在磁盘上但已过期。损坏或版本不兼容的文件会被重命名为 .corrupt-<unix>。
func Read[T any](s *Store, key string) (Entry[T], error) {
	if !validKey.MatchString(key) {
		return Entry[T]{}, fmt.Errorf("非法缓存键: %q", key)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.Path(key)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Entry[T]{}, ErrNotFound
		}
		return Entry[T]{}, fmt.Errorf("读取缓存 %s: %w", key, err)
	}
	var entry Entry[T]
	if err := json.Unmarshal(data, &entry); err != nil {
		s.backupCorrupt(path)
		return Entry[T]{}, ErrNotFound
	}
	if entry.SchemaVersion != SchemaVersion {
		s.backupCorrupt(path)
		return Entry[T]{}, ErrNotFound
	}
	if time.Since(entry.FetchedAt) > s.ttl {
		return entry, ErrExpired
	}
	return entry, nil
}

// Write 以临时文件加同目录重命名的方式原子写入缓存。
func Write[T any](s *Store, key, sourceURL string, data T) error {
	if !validKey.MatchString(key) {
		return fmt.Errorf("非法缓存键: %q", key)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("创建缓存目录: %w", err)
	}
	entry := Entry[T]{
		SchemaVersion: SchemaVersion,
		FetchedAt:     time.Now(),
		SourceURL:     sourceURL,
		Data:          data,
	}
	payload, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化缓存 %s: %w", key, err)
	}
	temp, err := os.CreateTemp(s.dir, ".cache-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时缓存文件: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(payload); err != nil {
		temp.Close()
		return fmt.Errorf("写入临时缓存文件: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("同步临时缓存文件: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("关闭临时缓存文件: %w", err)
	}
	if err := os.Rename(tempName, s.Path(key)); err != nil {
		return fmt.Errorf("替换缓存文件: %w", err)
	}
	return nil
}

// Remove 删除单个缓存键，不存在时返回 nil。
func (s *Store) Remove(key string) error {
	if !validKey.MatchString(key) {
		return fmt.Errorf("非法缓存键: %q", key)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.Path(key)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Keys 返回目录中所有缓存键（不含扩展名），用于遍历已缓存题目。
func (s *Store) Keys() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	keys := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		key := strings.TrimSuffix(name, ".json")
		if validKey.MatchString(key) {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

// Clear 删除缓存目录下的全部内容，只应在用户主动清缓存时调用。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.RemoveAll(s.dir); err != nil {
		return err
	}
	return os.MkdirAll(s.dir, 0o755)
}

func (s *Store) backupCorrupt(path string) {
	backup := fmt.Sprintf("%s.corrupt-%d", path, time.Now().Unix())
	_ = os.Rename(path, backup)
}
