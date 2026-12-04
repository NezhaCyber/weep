package functions

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/storage"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// prepareEnv 把运行期目录指到临时 HOME，避免写进开发者真实家目录。
func prepareEnv(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv(constants.ENV_HOME, home)
	t.Setenv(constants.ENV_NO_UPDATE_CHECK, "1")

	return home
}

// writeFixture 写一个本地 dump。
func writeFixture(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "combo.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写 fixture 失败: %v", err)
	}

	return path
}

func captureSearch(t *testing.T, arguments []string) (string, error) {
	t.Helper()

	return utilities.CaptureOutput(func() error {
		return Search(arguments)
	})
}

func TestSearchLocalHumanOutput(t *testing.T) {
	prepareEnv(t)

	path := writeFixture(t, strings.Join([]string{
		"alice@acme.com:secret1",
		"bob@acme.com:secret2",
		"carol@other.net:secret3",
	}, "\n")+"\n")

	output, err := captureSearch(t, []string{"acme.com", "-d", path, "-n", "1"})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	for _, expected := range []string{"检索结果", "命中记录", "alice@acme.com", "secret1", "≥ 1 条"} {
		if !strings.Contains(output, expected) {
			t.Errorf("输出缺少 %q:\n%s", expected, output)
		}
	}

	// 达到 -n 上限后必须提前结束，不能把 bob 也打出来。
	if strings.Contains(output, "bob@acme.com") {
		t.Errorf("-n 1 不应返回第二条:\n%s", output)
	}
}

func TestSearchLocalJSON(t *testing.T) {
	prepareEnv(t)

	path := writeFixture(t, "alice@acme.com:secret1\nbob@acme.com:secret2\n")

	output, err := captureSearch(t, []string{"acme.com", "-d", path, "--json"})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	var report exportReport
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("stdout 不是纯 JSON: %v\n%s", err, output)
	}

	if report.SourceKind != "local" || report.Returned != 2 {
		t.Errorf("JSON 内容错误: %+v", report)
	}

	if report.Records[0].Username != "alice@acme.com" {
		t.Errorf("记录错误: %+v", report.Records[0])
	}

	// 机器可读输出不允许混入步骤行。
	if strings.Contains(output, "[*]") {
		t.Errorf("JSON 里混入了日志:\n%s", output)
	}
}

func TestSearchLocalMask(t *testing.T) {
	prepareEnv(t)

	path := writeFixture(t, "alice@acme.com:secret1\n")

	output, err := captureSearch(t, []string{"acme.com", "-d", path, "--mask"})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	if strings.Contains(output, "secret1") {
		t.Errorf("--mask 后仍含明文口令:\n%s", output)
	}

	if !strings.Contains(output, "s*****") {
		t.Errorf("遮蔽格式错误:\n%s", output)
	}
}

func TestSearchFailEmpty(t *testing.T) {
	prepareEnv(t)

	path := writeFixture(t, "alice@acme.com:secret1\n")

	output, err := captureSearch(t, []string{"zzz-nothing", "-d", path, "--fail-empty"})

	if !errors.Is(err, ErrNoResults) {
		t.Fatalf("错误 = %v，期望 ErrNoResults", err)
	}

	if !strings.Contains(output, "未找到") {
		t.Errorf("输出应包含未找到提示:\n%s", output)
	}
}

func TestSearchRemoteAgainstFakeAPI(t *testing.T) {
	prepareEnv(t)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		if query.Get("query") != "test@example.com" {
			t.Errorf("查询词错误: %q", query.Get("query"))
		}

		_ = json.NewEncoder(writer).Encode(map[string]any{
			"count": 10000,
			"lines": []string{
				"test@example.com:one",
				"test@example.com:two",
			},
		})
	}))
	defer server.Close()

	t.Setenv(constants.ENV_PROXYNOVA_ENDPOINT, server.URL)

	output, err := captureSearch(t, []string{"test@example.com", "-n", "2"})
	if err != nil {
		t.Fatalf("远程检索失败: %v", err)
	}

	for _, expected := range []string{"数据库命中", "10,000 条", "test@example.com", "one"} {
		if !strings.Contains(output, expected) {
			t.Errorf("输出缺少 %q:\n%s", expected, output)
		}
	}

	// 结果已写入缓存：第二次同窗口检索应命中缓存。
	if storage.CountCaches() != 1 {
		t.Errorf("缓存条目 = %d，期望 1", storage.CountCaches())
	}

	cachedOutput, err := captureSearch(t, []string{"test@example.com", "-n", "2"})
	if err != nil {
		t.Fatalf("缓存检索失败: %v", err)
	}

	if !strings.Contains(cachedOutput, "缓存命中") {
		t.Errorf("第二次检索未命中缓存:\n%s", cachedOutput)
	}
}

func TestSearchRemoteFreshBypassesCache(t *testing.T) {
	prepareEnv(t)

	var requests int

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests++

		_ = json.NewEncoder(writer).Encode(map[string]any{
			"count": 1,
			"lines": []string{"a@example.com:x"},
		})
	}))
	defer server.Close()

	t.Setenv(constants.ENV_PROXYNOVA_ENDPOINT, server.URL)

	if _, err := captureSearch(t, []string{"test", "-n", "1"}); err != nil {
		t.Fatalf("首次检索失败: %v", err)
	}

	if _, err := captureSearch(t, []string{"test", "-n", "1"}); err != nil {
		t.Fatalf("缓存检索失败: %v", err)
	}

	if requests != 1 {
		t.Fatalf("第二次应命中缓存，实际请求 %d 次", requests)
	}

	if _, err := captureSearch(t, []string{"test", "-n", "1", "--fresh"}); err != nil {
		t.Fatalf("--fresh 检索失败: %v", err)
	}

	if requests != 2 {
		t.Errorf("--fresh 应回源，实际请求 %d 次", requests)
	}
}

func TestSearchRemoteNoCache(t *testing.T) {
	prepareEnv(t)

	var requests int

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests++

		_ = json.NewEncoder(writer).Encode(map[string]any{
			"count": 1,
			"lines": []string{"a@example.com:x"},
		})
	}))
	defer server.Close()

	t.Setenv(constants.ENV_PROXYNOVA_ENDPOINT, server.URL)

	if _, err := captureSearch(t, []string{"test", "-n", "1", "--no-cache"}); err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	if _, err := captureSearch(t, []string{"test", "-n", "1", "--no-cache"}); err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	if requests != 2 {
		t.Errorf("--no-cache 应每次回源，实际请求 %d 次", requests)
	}

	if storage.CountCaches() != 0 {
		t.Errorf("--no-cache 不应写缓存，实际 %d 条", storage.CountCaches())
	}
}

func TestSearchJSONToFileKeepsStdoutClean(t *testing.T) {
	prepareEnv(t)

	path := writeFixture(t, "alice@acme.com:secret1\n")
	outputPath := filepath.Join(t.TempDir(), "leaks.json")

	output, err := captureSearch(t, []string{"acme.com", "-d", path, "--json", "-o", outputPath})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	// 显式机器格式 + 写文件：stdout 必须为空。
	if strings.TrimSpace(output) != "" {
		t.Errorf("stdout 应为空，实际:\n%s", output)
	}

	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("输出文件不存在: %v", err)
	}

	var report exportReport
	if err := json.Unmarshal(content, &report); err != nil {
		t.Fatalf("文件不是合法 JSON: %v", err)
	}
}

func TestSearchDefaultsToFileStillHuman(t *testing.T) {
	prepareEnv(t)

	path := writeFixture(t, "alice@acme.com:secret1\n")
	outputPath := filepath.Join(t.TempDir(), "leaks.txt")

	output, err := captureSearch(t, []string{"acme.com", "-d", path, "-o", outputPath})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	// 格式由扩展名推断（未显式指定）：屏幕上仍应给出摘要。
	if !strings.Contains(output, "检索结果") || !strings.Contains(output, "已保存") {
		t.Errorf("应输出人类摘要:\n%s", output)
	}
}

func TestSearchLocalOutputFile(t *testing.T) {
	prepareEnv(t)

	path := writeFixture(t, "alice@acme.com:secret1\n")
	outputPath := filepath.Join(t.TempDir(), "leaks.csv")

	output, err := captureSearch(t, []string{"acme.com", "-d", path, "-o", outputPath})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	if !strings.Contains(output, "已保存") {
		t.Errorf("缺少保存提示:\n%s", output)
	}

	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("输出文件不存在: %v", err)
	}

	if !strings.HasPrefix(string(content), "line,username,password,paired") {
		t.Errorf("CSV 内容错误:\n%s", content)
	}

	if info, err := os.Stat(outputPath); err == nil && runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("文件权限 = %o，期望 600", info.Mode().Perm())
	}
}

func TestDatabaseStatsAndGrep(t *testing.T) {
	prepareEnv(t)

	path := writeFixture(t, "alice@acme.com:s1\nbob@acme.com:s2\nplainpass\n")

	output, err := utilities.CaptureOutput(func() error {
		return Database([]string{"stats", path})
	})
	if err != nil {
		t.Fatalf("stats 失败: %v", err)
	}

	for _, expected := range []string{"本地库统计", "成对记录", "裸口令", "Top 域名", "acme.com"} {
		if !strings.Contains(output, expected) {
			t.Errorf("stats 输出缺少 %q:\n%s", expected, output)
		}
	}

	jsonOutput, err := utilities.CaptureOutput(func() error {
		return Database([]string{"stats", path, "--json"})
	})
	if err != nil {
		t.Fatalf("stats --json 失败: %v", err)
	}

	var report dbStatsReport
	if err := json.Unmarshal([]byte(jsonOutput), &report); err != nil {
		t.Fatalf("stats JSON 不合法: %v\n%s", err, jsonOutput)
	}

	if report.Lines != 3 || report.PairedLines != 2 || report.BareLines != 1 {
		t.Errorf("统计错误: %+v", report)
	}

	grepOutput, err := utilities.CaptureOutput(func() error {
		return Database([]string{"grep", path, "plainpass"})
	})
	if err != nil {
		t.Fatalf("grep 失败: %v", err)
	}

	if !strings.Contains(grepOutput, "plainpass") {
		t.Errorf("grep 未命中:\n%s", grepOutput)
	}

	if _, err := utilities.CaptureOutput(func() error {
		return Database([]string{"bogus"})
	}); err == nil {
		t.Error("未知动作应报错")
	}
}

func TestCacheCommandLifecycle(t *testing.T) {
	prepareEnv(t)

	// 强制非交互：Confirm 不读 stdin，Windows CI 上也不会因控制台输入卡住。
	utilities.SetInteractive(false)
	defer utilities.SetInteractive(true)

	if err := storage.SaveCache(storage.Entry{
		Source:  "proxynova",
		Keyword: "acme.com",
		Start:   0,
		Limit:   20,
		Total:   2,
		Lines:   []string{"a@acme.com:secret1", "b@acme.com:secret2"},
	}); err != nil {
		t.Fatalf("写入缓存失败: %v", err)
	}

	listing, err := utilities.CaptureOutput(func() error { return Cache([]string{"list"}) })
	if err != nil {
		t.Fatalf("cache list 失败: %v", err)
	}

	if !strings.Contains(listing, "acme.com") || !strings.Contains(listing, "有效") {
		t.Errorf("cache list 输出异常:\n%s", listing)
	}

	show, err := utilities.CaptureOutput(func() error { return Cache([]string{"show", "acme.com"}) })
	if err != nil {
		t.Fatalf("cache show 失败: %v", err)
	}

	if strings.Contains(show, "secret1") {
		t.Errorf("cache show 泄露明文口令:\n%s", show)
	}

	if !strings.Contains(show, "s*****") {
		t.Errorf("cache show 遮蔽格式错误:\n%s", show)
	}

	status, err := utilities.CaptureOutput(func() error { return Cache([]string{"status"}) })
	if err != nil {
		t.Fatalf("cache status 失败: %v", err)
	}

	if !strings.Contains(status, "条目") || !strings.Contains(status, "有效期") {
		t.Errorf("cache status 输出异常:\n%s", status)
	}

	// 非交互模式下 clear 会按默认值（否）取消，缓存应保留。
	if _, err := utilities.CaptureOutput(func() error { return Cache([]string{"clear"}) }); err != nil {
		t.Fatalf("cache clear 失败: %v", err)
	}

	if storage.CountCaches() != 1 {
		t.Errorf("非交互确认应取消删除，实际剩 %d 条", storage.CountCaches())
	}

	// 显式自动确认后再清空。
	utilities.SetAutoConfirm(true)
	defer utilities.SetAutoConfirm(false)

	if _, err := utilities.CaptureOutput(func() error { return Cache([]string{"clear"}) }); err != nil {
		t.Fatalf("cache clear 失败: %v", err)
	}

	if storage.CountCaches() != 0 {
		t.Errorf("清空后仍有 %d 条", storage.CountCaches())
	}
}
