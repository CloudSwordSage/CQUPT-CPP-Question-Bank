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

func TestSaveLLMAndReload(t *testing.T) {
	store, path := newTestStore(t)
	if _, err := store.SaveLLM(LLMSaveInput{
		BaseURL:        "https://api.deepseek.com/v1/chat/completions/",
		Model:          "deepseek-chat",
		APIKey:         "sk-test",
		Temperature:    0.1,
		TimeoutSeconds: 20,
	}); err != nil {
		t.Fatal(err)
	}
	if !store.IsLLMConfigured() {
		t.Fatal("LLM 应视为已配置")
	}
	if !store.HasLLMKey() {
		t.Fatal("应保存 LLM 密钥")
	}
	key, err := store.LLMKey()
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-test" {
		t.Fatalf("LLM 密钥解密结果错误: %q", key)
	}

	reloaded, err := NewStore(path, NewPlatformSecretStore())
	if err != nil {
		t.Fatal(err)
	}
	saved := reloaded.Get()
	if saved.LLMBaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("LLM 地址 = %q", saved.LLMBaseURL)
	}
	if saved.LLMModel != "deepseek-chat" || saved.LLMTemperature != 0.1 || saved.LLMTimeoutSeconds != 20 {
		t.Fatalf("LLM 配置字段不一致: %+v", saved)
	}
	key, err = reloaded.LLMKey()
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-test" {
		t.Fatalf("重载后 LLM 密钥错误: %q", key)
	}
}

func TestLLMKeyNotPlaintext(t *testing.T) {
	store, path := newTestStore(t)
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://example.test/v1", Model: "local", APIKey: "sk-plain-secret"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sk-plain-secret") {
		t.Fatal("配置文件中出现明文 LLM 密钥")
	}
}

func TestEmptyLLMKeyKeepsExisting(t *testing.T) {
	store, _ := newTestStore(t)
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://example.test/v1", Model: "local", APIKey: "keep-me"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://example.test/v1", Model: "local"}); err != nil {
		t.Fatal(err)
	}
	key, err := store.LLMKey()
	if err != nil {
		t.Fatal(err)
	}
	if key != "keep-me" {
		t.Fatalf("空密钥保存不应覆盖原密钥: %q", key)
	}
}

func TestLLMBaseURLChangeRequiresKey(t *testing.T) {
	store, _ := newTestStore(t)
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://first.test/v1", Model: "m", APIKey: "old-key"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://second.test/v1", Model: "m"}); err == nil {
		t.Fatal("更换地址且未提供新密钥时应拒绝，避免旧密钥泄露到新地址")
	}
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://second.test/v1", Model: "m", APIKey: "new-key"}); err != nil {
		t.Fatal(err)
	}
	key, err := store.LLMKey()
	if err != nil {
		t.Fatal(err)
	}
	if key != "new-key" {
		t.Fatalf("新地址的密钥 = %q", key)
	}
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://third.test/v1", Model: "m", ClearKey: true}); err != nil {
		t.Fatal(err)
	}
	if store.HasLLMKey() {
		t.Fatal("换地址并勾选清除后不应保留密钥")
	}
}

func TestClearLLMKey(t *testing.T) {
	store, _ := newTestStore(t)
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://example.test/v1", Model: "local", APIKey: "remove-me"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://example.test/v1", Model: "local", ClearKey: true}); err != nil {
		t.Fatal(err)
	}
	if store.HasLLMKey() {
		t.Fatal("ClearKey 后不应保留密钥")
	}
}

func TestAccountSaveKeepsLLMAndConsent(t *testing.T) {
	store, _ := newTestStore(t)
	if _, err := store.SaveLLM(LLMSaveInput{BaseURL: "http://example.test/v1", Model: "local", APIKey: "keep-me"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetAutoPracticeConsent(true); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(SaveInput{BaseURL: "http://10.16.49.144:8082", UID: "1", Password: "pwd"}); err != nil {
		t.Fatal(err)
	}
	saved := store.Get()
	if saved.LLMBaseURL != "http://example.test/v1" || saved.LLMModel != "local" {
		t.Fatalf("保存账号不应丢失 LLM 配置: %+v", saved)
	}
	if !saved.AutoPracticeConsent {
		t.Fatal("保存账号不应丢失自动刷题同意状态")
	}
}

func TestAutoPracticeConsentReloadAndClear(t *testing.T) {
	store, path := newTestStore(t)
	if store.Get().AutoPracticeConsent {
		t.Fatal("默认不应同意自动刷题风险")
	}
	if err := store.SetAutoPracticeConsent(true); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStore(path, NewPlatformSecretStore())
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Get().AutoPracticeConsent {
		t.Fatal("同意状态应持久化")
	}
	if err := reloaded.Clear(); err != nil {
		t.Fatal(err)
	}
	if reloaded.Get().AutoPracticeConsent {
		t.Fatal("清除配置后应撤销同意")
	}
}

func TestInvalidLLMConfig(t *testing.T) {
	store, _ := newTestStore(t)
	cases := []LLMSaveInput{
		{BaseURL: "ftp://example.test", Model: "x"},
		{BaseURL: "", Model: "x"},
		{BaseURL: "http://example.test/v1", Model: ""},
		{BaseURL: "http://example.test/v1", Model: "x", Temperature: 3},
		{BaseURL: "http://example.test/v1", Model: "x", Temperature: 0.2, TimeoutSeconds: 3},
	}
	for index, input := range cases {
		if _, err := store.SaveLLM(input); err == nil {
			t.Fatalf("非法 LLM 配置 %d 应被拒绝", index)
		}
	}
}

func TestNormalizeLLMBaseURL(t *testing.T) {
	cases := map[string]string{
		"":                               "",
		" https://api.deepseek.com/v1/ ": "https://api.deepseek.com/v1",
		"https://api.deepseek.com/v1/chat/completions/": "https://api.deepseek.com/v1",
		"http://127.0.0.1:11434/v1":                     "http://127.0.0.1:11434/v1",
	}
	for input, want := range cases {
		got, err := NormalizeLLMBaseURL(input)
		if err != nil {
			t.Fatalf("%q 规范化失败: %v", input, err)
		}
		if got != want {
			t.Fatalf("%q 规范化 = %q，期望 %q", input, got, want)
		}
	}
	if _, err := NormalizeLLMBaseURL("ftp://example.test"); err == nil {
		t.Fatal("非 http/https 地址应被拒绝")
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
