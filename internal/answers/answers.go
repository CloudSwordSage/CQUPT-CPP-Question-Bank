// Package answers 保存答题过程中捕获的正确答案与解析，键为题目 qid。
//
// 该缓存只用于本地展示与导出，不主动请求平台获取答案。
package answers

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const schemaVersion = 1

// Answer 是单题的正确答案与解析。
type Answer struct {
	Answer     string    `json:"answer"`
	Summary    string    `json:"summary"`
	CapturedAt time.Time `json:"capturedAt"`
}

type fileFormat struct {
	SchemaVersion int              `json:"schemaVersion"`
	Answers       map[int]Answer   `json:"answers"`
}

// Store 负责答案解析的内存索引与原子持久化。
type Store struct {
	path string
	mu   sync.Mutex
	data map[int]Answer
}

// Open 读取答案缓存。文件不存在时返回空 Store；损坏文件备份后重建，
// 不阻止应用启动。
func Open(path string) (*Store, error) {
	store := &Store{path: path, data: make(map[int]Answer)}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return nil, fmt.Errorf("读取答案缓存: %w", err)
	}
	var parsed fileFormat
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.SchemaVersion != schemaVersion {
		_ = os.Rename(path, fmt.Sprintf("%s.corrupt-%d", path, time.Now().Unix()))
		return store, nil
	}
	if parsed.Answers != nil {
		store.data = parsed.Answers
	}
	return store, nil
}

// Get 返回某题已捕获的答案。
func (s *Store) Get(qid int) (Answer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer, ok := s.data[qid]
	return answer, ok
}

// All 返回答案缓存的副本。
func (s *Store) All() map[int]Answer {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make(map[int]Answer, len(s.data))
	for qid, answer := range s.data {
		result[qid] = answer
	}
	return result
}

// Put 记录答案并立即持久化；写盘失败时内存数据仍保留，返回错误供调用方记录。
func (s *Store) Put(qid int, answer, summary string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[qid] = Answer{Answer: answer, Summary: summary, CapturedAt: time.Now()}
	return s.saveLocked()
}

// Clear 删除答案缓存文件并清空内存。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = make(map[int]Answer)
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Store) saveLocked() error {
	payload := fileFormat{SchemaVersion: schemaVersion, Answers: s.data}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化答案缓存: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".answers-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, s.path)
}
