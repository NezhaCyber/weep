package storage

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
)

func withHome(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv(constants.ENV_HOME, home)

	return home
}

func TestCacheRoundTrip(t *testing.T) {
	withHome(t)

	entry := Entry{
		Source:  "proxynova",
		Keyword: "test@example.com",
		Start:   0,
		Limit:   20,
		Total:   10000,
		Lines:   []string{"a@example.com:1", "b@example.com:2"},
	}

	if err := SaveCache(entry); err != nil {
		t.Fatalf("写入缓存失败: %v", err)
	}

	key := CacheKey("proxynova", "test@example.com", 0, 20)

	loaded, ok := LoadCache(key)
	if !ok {
		t.Fatal("缓存未命中")
	}

	if loaded.Keyword != entry.Keyword || len(loaded.Lines) != 2 || loaded.Total != 10000 {
		t.Errorf("缓存内容错误: %+v", loaded)
	}

	if loaded.FetchedAt.IsZero() {
		t.Error("FetchedAt 未自动填充")
	}

	info, err := os.Stat(CachePath(key))
	if err != nil {
		t.Fatalf("缓存文件不存在: %v", err)
	}

	// Windows 用 ACL 而不是 POSIX 权限位，os.Stat 会把可写文件报成 0666；
	// 这类断言只在 Unix 上有意义。
	if runtime.GOOS != "windows" {
		if permission := info.Mode().Perm(); permission != constants.FILE_PERMISSION {
			t.Errorf("缓存权限 = %o，期望 %o", permission, constants.FILE_PERMISSION)
		}
	}
}

func TestCacheKeyDependsOnWindow(t *testing.T) {
	keys := map[string]bool{
		CacheKey("proxynova", "acme", 0, 20):  true,
		CacheKey("proxynova", "acme", 0, 100): true,
		CacheKey("proxynova", "acme", 10, 20): true,
		CacheKey("proxynova", "acme2", 0, 20): true,
	}

	if len(keys) != 4 {
		t.Fatalf("窗口/关键词应产生不同缓存键，实际 %d 个", len(keys))
	}

	if CacheKey("proxynova", "acme", 0, 20) != CacheKey("proxynova", "acme", 0, 20) {
		t.Error("相同输入应得到相同缓存键")
	}
}

func TestCacheFreshness(t *testing.T) {
	withHome(t)

	t.Setenv(constants.ENV_CACHE_TTL_HOURS, "2")

	now := time.Now()

	fresh := Entry{FetchedAt: now.Add(-time.Hour)}
	if !IsFresh(fresh, now) {
		t.Error("1 小时前的缓存应在 2 小时有效期内")
	}

	stale := Entry{FetchedAt: now.Add(-3 * time.Hour)}
	if IsFresh(stale, now) {
		t.Error("3 小时前的缓存应已过期")
	}

	if IsFresh(Entry{}, now) {
		t.Error("零值时间不应判为有效")
	}
}

func TestCacheTTLDefaultAndOverride(t *testing.T) {
	t.Setenv(constants.ENV_CACHE_TTL_HOURS, "")

	if got := CacheTTL(); got != constants.DEFAULT_CACHE_TTL_HOURS*time.Hour {
		t.Errorf("默认 TTL = %s", got)
	}

	t.Setenv(constants.ENV_CACHE_TTL_HOURS, "6")

	if got := CacheTTL(); got != 6*time.Hour {
		t.Errorf("覆盖 TTL = %s", got)
	}

	// 非法值回落到默认，而不是变成 0（0 会让所有缓存立即过期）。
	t.Setenv(constants.ENV_CACHE_TTL_HOURS, "not-a-number")

	if got := CacheTTL(); got != constants.DEFAULT_CACHE_TTL_HOURS*time.Hour {
		t.Errorf("非法 TTL 应回落到默认，实际 %s", got)
	}
}

func TestListFindClearCaches(t *testing.T) {
	withHome(t)

	if metas, err := ListCaches(); err != nil || len(metas) != 0 {
		t.Fatalf("空缓存目录应返回空列表: %v %v", metas, err)
	}

	first := Entry{Source: "proxynova", Keyword: "acme.com", Start: 0, Limit: 20, Total: 10, Lines: []string{"a:b"}}
	second := Entry{Source: "proxynova", Keyword: "example.org", Start: 0, Limit: 20, Total: 5, Lines: []string{"c:d"}}

	if err := SaveCache(first); err != nil {
		t.Fatal(err)
	}

	if err := SaveCache(second); err != nil {
		t.Fatal(err)
	}

	metas, err := ListCaches()
	if err != nil {
		t.Fatalf("列缓存失败: %v", err)
	}

	if len(metas) != 2 {
		t.Fatalf("缓存条目 = %d，期望 2", len(metas))
	}

	matched, err := FindCachesByKeyword("ACME.COM")
	if err != nil || len(matched) != 1 {
		t.Fatalf("关键词查找失败: %v %v", matched, err)
	}

	if CountCaches() != 2 {
		t.Errorf("CountCaches = %d", CountCaches())
	}

	deleted, err := ClearCaches()
	if err != nil || deleted != 2 {
		t.Fatalf("清空失败: deleted=%d err=%v", deleted, err)
	}

	if CountCaches() != 0 {
		t.Errorf("清空后仍有 %d 条", CountCaches())
	}
}

func TestLoadCacheRejectsCorrupt(t *testing.T) {
	home := withHome(t)

	key := CacheKey("proxynova", "acme", 0, 20)
	path := CachePath(key)

	if err := os.MkdirAll(filepath.Join(home, constants.CONFIG_DIR_NAME, constants.CACHE_DIR_NAME), constants.DIR_PERMISSION); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, ok := LoadCache(key); ok {
		t.Error("损坏的缓存应视为未命中")
	}
}

func TestWriteFileAtomic(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "sub", "out.json")

	if err := WriteFileAtomic(path, []byte("hello"), constants.FILE_PERMISSION); err != nil {
		t.Fatalf("原子写入失败: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil || string(content) != "hello" {
		t.Fatalf("内容错误: %q %v", content, err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != constants.FILE_PERMISSION {
		t.Errorf("权限 = %o，期望 %o", info.Mode().Perm(), constants.FILE_PERMISSION)
	}
}

func TestValidateOutputPath(t *testing.T) {
	if err := ValidateOutputPath(filepath.Join(t.TempDir(), "new.txt")); err != nil {
		t.Errorf("不存在的文件应可写: %v", err)
	}

	if err := ValidateOutputPath(t.TempDir()); err == nil {
		t.Error("目录应被拒绝")
	}
}

func TestRuntimePaths(t *testing.T) {
	home := withHome(t)

	runtime := Runtime()

	if runtime.Root != filepath.Join(home, constants.CONFIG_DIR_NAME) {
		t.Errorf("Root = %q", runtime.Root)
	}

	if runtime.Cache != filepath.Join(runtime.Root, constants.CACHE_DIR_NAME) {
		t.Errorf("Cache = %q", runtime.Cache)
	}

	created, err := EnsureRuntimeDirs()
	if err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}

	if len(created) != 2 {
		t.Errorf("首次创建目录数 = %d，期望 2", len(created))
	}

	// 二次调用不应重复创建。
	if created, err = EnsureRuntimeDirs(); err != nil || len(created) != 0 {
		t.Errorf("二次调用应无操作: %v %v", created, err)
	}
}

func TestSanitizeComponent(t *testing.T) {
	cases := map[string]string{
		"a/b:c@d e": "a_b_c_d_e",
		"":          "cache",
		".":         "cache",
		"..":        "cache",
		"ok-name_1": "ok-name_1",
	}

	for input, expected := range cases {
		if got := sanitizeComponent(input); got != expected {
			t.Errorf("sanitizeComponent(%q) = %q，期望 %q", input, got, expected)
		}
	}
}
