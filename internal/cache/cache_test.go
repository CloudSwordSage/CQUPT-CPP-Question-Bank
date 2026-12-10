package cache

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return New(t.TempDir(), 24*time.Hour)
}

func TestWriteAndRead(t *testing.T) {
	store := newTestStore(t)
	if err := Write(store, "chapters", "http://example/api", []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	entry, err := Read[[]string](store, "chapters")
	if err != nil {
		t.Fatal(err)
	}
	if len(entry.Data) != 2 || entry.Data[0] != "a" {
		t.Fatalf("数据不一致: %+v", entry.Data)
	}
	if entry.FetchedAt.IsZero() || entry.SourceURL == "" {
		t.Fatal("fetchedAt 与 sourceUrl 必须存在")
	}
}

func TestExpired(t *testing.T) {
	store := New(t.TempDir(), time.Millisecond)
	if err := Write(store, "chapters", "http://example/api", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	_, err := Read[[]string](store, "chapters")
	if !errors.Is(err, ErrExpired) {
		t.Fatalf("err = %v, want ErrExpired", err)
	}
}

func TestNotFound(t *testing.T) {
	store := newTestStore(t)
	_, err := Read[[]string](store, "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestCorruptFileBackup(t *testing.T) {
	store := newTestStore(t)
	if err := os.WriteFile(store.Path("bad"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Read[[]string](store, "bad")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	matches, globErr := filepath.Glob(store.Path("bad") + ".corrupt-*")
	if globErr != nil || len(matches) != 1 {
		t.Fatalf("损坏文件未备份: %v %v", matches, globErr)
	}
}

func TestSchemaMismatch(t *testing.T) {
	store := newTestStore(t)
	payload := `{"schemaVersion":99,"fetchedAt":"2026-12-10T00:00:00Z","sourceUrl":"x","data":[]}`
	if err := os.WriteFile(store.Path("old"), []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Read[[]string](store, "old")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestConcurrentWrite(t *testing.T) {
	store := newTestStore(t)
	var group sync.WaitGroup
	for i := 0; i < 10; i++ {
		group.Add(1)
		go func(value int) {
			defer group.Done()
			_ = Write(store, "same", "http://example/api", []string{"x"})
		}(i)
	}
	group.Wait()
	entry, err := Read[[]string](store, "same")
	if err != nil {
		t.Fatal(err)
	}
	if len(entry.Data) != 1 {
		t.Fatalf("并发写结果损坏: %+v", entry.Data)
	}
	temps, _ := filepath.Glob(filepath.Join(store.dir, ".cache-*.tmp"))
	if len(temps) != 0 {
		t.Fatalf("临时文件未清理: %v", temps)
	}
}

func TestClear(t *testing.T) {
	store := newTestStore(t)
	if err := Write(store, "chapters", "http://example/api", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Path("chapters")); !os.IsNotExist(err) {
		t.Fatal("缓存文件应被删除")
	}
}

func TestInvalidKey(t *testing.T) {
	store := newTestStore(t)
	if err := Write(store, "../evil", "", []string{}); err == nil {
		t.Fatal("非法缓存键应被拒绝")
	}
}
