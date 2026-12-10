//go:build windows

package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	store, err := NewStore(path, NewPlatformSecretStore())
	if err != nil {
		t.Fatal(err)
	}
	return store, path
}

func TestSaveAndReload(t *testing.T) {
	store, path := newTestStore(t)
	if _, err := store.Save(SaveInput{
		BaseURL:       "http://10.16.49.144:8082/",
		UID:           "202600111",
		Password:      "s3cret-pwd",
		OCREnabled:    true,
		CacheTTLHours: 12,
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewStore(path, NewPlatformSecretStore())
	if err != nil {
		t.Fatal(err)
	}
	saved := reloaded.Get()
	if saved.BaseURL != "http://10.16.49.144:8082" {
		t.Fatalf("BaseURL = %q", saved.BaseURL)
	}
	if saved.UID != "202600111" || saved.CacheTTLHours != 12 || !saved.OCREnabled {
		t.Fatalf("配置字段不一致: %+v", saved)
	}
	password, err := reloaded.Password()
	if err != nil {
		t.Fatal(err)
	}
	if password != "s3cret-pwd" {
		t.Fatalf("密码解密结果错误: %q", password)
	}
}

func TestPasswordNotPlaintext(t *testing.T) {
	store, path := newTestStore(t)
	if _, err := store.Save(SaveInput{BaseURL: "http://example.test", UID: "202600111", Password: "plain-text-secret"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "plain-text-secret") {
		t.Fatal("配置文件中出现明文密码")
	}
	if !store.HasPassword() {
		t.Fatal("HasPassword 应为 true")
	}
}

func TestEmptyPasswordKeepsExisting(t *testing.T) {
	store, _ := newTestStore(t)
	if _, err := store.Save(SaveInput{BaseURL: "http://example.test", UID: "1", Password: "keep-me"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(SaveInput{BaseURL: "http://example.test", UID: "1", Password: ""}); err != nil {
		t.Fatal(err)
	}
	password, err := store.Password()
	if err != nil {
		t.Fatal(err)
	}
	if password != "keep-me" {
		t.Fatalf("空密码保存不应覆盖原密码: %q", password)
	}
}

func TestInvalidBaseURL(t *testing.T) {
	store, _ := newTestStore(t)
	for _, raw := range []string{"", "ftp://example.test", "not-a-url", "http://"} {
		if _, err := store.Save(SaveInput{BaseURL: raw}); err == nil {
			t.Fatalf("非法地址 %q 应被拒绝", raw)
		}
	}
}

func TestCorruptConfigRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(path, NewPlatformSecretStore())
	if err != nil {
		t.Fatal(err)
	}
	if store.Get().BaseURL != DefaultBaseURL {
		t.Fatalf("损坏配置应回退默认地址，实际 %q", store.Get().BaseURL)
	}
	matches, _ := filepath.Glob(path + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("损坏配置未备份: %v", matches)
	}
}

func TestClear(t *testing.T) {
	store, path := newTestStore(t)
	if _, err := store.Save(SaveInput{BaseURL: "http://example.test", UID: "1", Password: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("配置文件应被删除")
	}
	if store.HasPassword() {
		t.Fatal("清除后不应保留密码")
	}
}
