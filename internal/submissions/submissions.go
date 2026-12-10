// Package submissions 维护本地提交索引，供最终判定与错题聚合使用。
//
// 记录按 qid 分组并按时间倒序排列；全量历史同步完成后 FullySynced 为 true，
// 判定引擎据此区分"唯一一条记录"与"记录不完整"。
package submissions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const schemaVersion = 1

// Submission 是一条提交记录。
type Submission struct {
	QID        int       `json:"qid"`
	ProgAutoID int       `json:"progAutoId"`
	ChapterID  int       `json:"chapterId"`
	ProgID     string    `json:"progId"`
	Time       time.Time `json:"time"`
	MyAnswer   string    `json:"myAnswer"`
	Correct    bool      `json:"correct"`
}

type fileFormat struct {
	SchemaVersion int          `json:"schemaVersion"`
	FullySynced   bool         `json:"fullySynced"`
	Submissions   []Submission `json:"submissions"`
}

// Store 是线程安全的提交索引。
type Store struct {
	path        string
	mu          sync.Mutex
	byQID       map[int][]Submission
	fullySynced bool
}

// Open 读取提交索引；文件缺失或损坏时返回空索引。
func Open(path string) (*Store, error) {
	store := &Store{path: path, byQID: make(map[int][]Submission)}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return nil, fmt.Errorf("读取提交索引: %w", err)
	}
	var parsed fileFormat
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.SchemaVersion != schemaVersion {
		_ = os.Rename(path, fmt.Sprintf("%s.corrupt-%d", path, time.Now().Unix()))
		return store, nil
	}
	store.fullySynced = parsed.FullySynced
	for _, item := range parsed.Submissions {
		store.insertLocked(item)
	}
	return store, nil
}

// Append 插入一条记录并持久化；已存在相同记录时不重复插入。
func (s *Store) Append(item Submission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insertLocked(item)
	return s.saveLocked()
}

// Merge 合并多条记录并只持久化一次，供历史分页与错题本同步使用。
func (s *Store) Merge(items []Submission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range items {
		s.insertLocked(item)
	}
	return s.saveLocked()
}

// Records 返回某题的记录副本，按时间倒序。
func (s *Store) Records(qid int) []Submission {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.byQID[qid]
	result := make([]Submission, len(items))
	copy(result, items)
	return result
}

// All 返回全部记录副本。
func (s *Store) All() []Submission {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, items := range s.byQID {
		total += len(items)
	}
	result := make([]Submission, 0, total)
	for _, items := range s.byQID {
		result = append(result, items...)
	}
	return result
}

// Count 返回提交记录总数。
func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, items := range s.byQID {
		total += len(items)
	}
	return total
}

// QIDs 返回索引中出现的全部题目 ID。
func (s *Store) QIDs() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]int, 0, len(s.byQID))
	for qid := range s.byQID {
		ids = append(ids, qid)
	}
	return ids
}

// SetFullySynced 标记是否已完成全量历史同步并持久化。
func (s *Store) SetFullySynced(value bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fullySynced = value
	return s.saveLocked()
}

// FullySynced 返回是否已完成全量历史同步。
func (s *Store) FullySynced() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fullySynced
}

func (s *Store) insertLocked(item Submission) {
	if item.QID == 0 || item.Time.IsZero() {
		return
	}
	items := s.byQID[item.QID]
	for _, existing := range items {
		if existing.Time.Equal(item.Time) && existing.MyAnswer == item.MyAnswer && existing.Correct == item.Correct {
			return
		}
	}
	items = append(items, item)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Time.After(items[j].Time) })
	s.byQID[item.QID] = items
}

func (s *Store) saveLocked() error {
	total := 0
	for _, items := range s.byQID {
		total += len(items)
	}
	all := make([]Submission, 0, total)
	for _, items := range s.byQID {
		all = append(all, items...)
	}
	payload := fileFormat{
		SchemaVersion: schemaVersion,
		FullySynced:   s.fullySynced,
		Submissions:   all,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化提交索引: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".submissions-*.tmp")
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
