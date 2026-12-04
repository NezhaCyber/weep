package functions

import (
	"strings"
	"testing"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
)

func TestSplitUsageItem(t *testing.T) {
	cases := []struct {
		line      string
		wantLabel string
		wantDesc  string
		wantOk    bool
	}{
		{"  -n, --number <N>      返回条数", "-n, --number <N>", "返回条数", true},
		{"  --mask             遮蔽口令", "--mask", "遮蔽口令", true},
		{"  --format <table|json|txt|csv>     输出格式", "--format <table|json|txt|csv>", "输出格式", true},
		// 单空格分隔无法与标签内部的逗号+空格区分，约定不拆分。
		{"  -n, --number <N> 返回条数", "", "", false},
		// 单列表：不是两列行。
		{"  <关键词>", "", "", false},
		// 顶格分组名：原样透传。
		{"数据源", "", "", false},
		{"用法: weep search <关键词>", "", "", false},
		// 三个空格缩进是续行，不参与对齐。
		{"   weep <关键词> 等价于 search", "", "", false},
		{"", "", "", false},
	}

	for _, testCase := range cases {
		label, description, ok := splitUsageItem(testCase.line)

		if ok != testCase.wantOk {
			t.Errorf("%q: ok = %v，期望 %v", testCase.line, ok, testCase.wantOk)

			continue
		}

		if !ok {
			continue
		}

		if label != testCase.wantLabel || description != testCase.wantDesc {
			t.Errorf("%q: 得到 (%q, %q)，期望 (%q, %q)",
				testCase.line, label, description, testCase.wantLabel, testCase.wantDesc)
		}
	}
}

func TestSplitArguments(t *testing.T) {
	valueFlags := map[string]bool{"-n": true, "--number": true, "-o": true, "--output": true}

	flags, positional := SplitArguments(
		[]string{"acme.com", "-n", "5", "--mask", "-o", "out.json", "--number=7", "-"},
		valueFlags,
	)

	expectedFlags := []string{"-n", "5", "--mask", "-o", "out.json", "--number=7"}
	if strings.Join(flags, " ") != strings.Join(expectedFlags, " ") {
		t.Errorf("flags = %v，期望 %v", flags, expectedFlags)
	}

	expectedPositional := []string{"acme.com", "-"}
	if strings.Join(positional, " ") != strings.Join(expectedPositional, " ") {
		t.Errorf("positional = %v，期望 %v", positional, expectedPositional)
	}
}

func TestMachineOutputRequested(t *testing.T) {
	cases := []struct {
		arguments []string
		want      bool
	}{
		{[]string{"search", "acme", "--json"}, true},
		{[]string{"search", "acme", "--format", "json"}, true},
		{[]string{"search", "acme", "--format=csv"}, true},
		{[]string{"search", "acme", "-format=txt"}, true},
		{[]string{"search", "acme", "--format", "table"}, false},
		{[]string{"search", "acme"}, false},
		{[]string{"db", "stats", "x", "--json"}, true},
	}

	for _, testCase := range cases {
		if got := MachineOutputRequested(testCase.arguments); got != testCase.want {
			t.Errorf("MachineOutputRequested(%v) = %v，期望 %v", testCase.arguments, got, testCase.want)
		}
	}
}

func TestParseSearchOptions(t *testing.T) {
	options, done, err := parseSearchOptions([]string{"acme.com"})
	if err != nil || done {
		t.Fatalf("解析失败: done=%v err=%v", done, err)
	}

	if options.Keyword != "acme.com" || options.Database != "proxynova" || options.LocalPath != "" {
		t.Errorf("默认值错误: %+v", options)
	}

	if options.Number != constants.DEFAULT_NUMBER || options.Timeout != constants.DEFAULT_TIMEOUT {
		t.Errorf("默认数值错误: %+v", options)
	}

	// 关键词在前、开关在后（SplitArguments 的核心场景）。
	options, _, err = parseSearchOptions([]string{"acme.com", "-n", "5", "-d", "dumps/x.txt", "--mask"})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	if options.Number != 5 || options.LocalPath != "dumps/x.txt" || !options.Mask {
		t.Errorf("参数未生效: %+v", options)
	}

	// -k 形式（原版 LeakSearch 的写法）。
	options, _, err = parseSearchOptions([]string{"-k", "user@example.com", "-n", "0", "--json"})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	if options.Keyword != "user@example.com" || options.Number != 0 || options.Format != "json" {
		t.Errorf("-k 解析错误: %+v", options)
	}

	if options.Number != 0 && options.Number != constants.DEFAULT_NUMBER {
		t.Errorf("number 解析错误: %d", options.Number)
	}
}

func TestParseSearchOptionsErrors(t *testing.T) {
	cases := [][]string{
		{},                              // 缺少关键词
		{"-k", "acme", "extra"},         // 多余位置参数
		{"acme", "-n", "-1"},            // 负数
		{"acme", "--start", "-1"},       // 负数
		{"acme", "--start", "100"},      // 远程窗口越界
		{"acme", "--timeout", "0"},      // 超时下限
		{"acme", "--timeout", "999"},    // 超时上限
		{"acme", "--number", "9999999"}, // 超过上限
	}

	for _, arguments := range cases {
		if _, _, err := parseSearchOptions(arguments); err == nil {
			t.Errorf("参数 %v 应报错", arguments)
		}
	}
}

func TestRemoteWindow(t *testing.T) {
	limit, start := remoteWindow(searchOptions{Number: 20, Start: 0})
	if limit != 20 || start != 0 {
		t.Errorf("默认窗口 = (%d, %d)", limit, start)
	}

	// -n 0 = 取满接口窗口。
	limit, start = remoteWindow(searchOptions{Number: 0, Start: 0})
	if limit != constants.MAX_REMOTE_RESULTS || start != 0 {
		t.Errorf("取满窗口 = (%d, %d)", limit, start)
	}

	// start 平移后窗口被截短。
	limit, start = remoteWindow(searchOptions{Number: 50, Start: 90})
	if limit != 10 || start != 90 {
		t.Errorf("平移窗口 = (%d, %d)，期望 (10, 90)", limit, start)
	}
}

func TestDisplayVersion(t *testing.T) {
	value := displayVersion()

	if value == "" {
		t.Fatal("版本号不应为空")
	}

	if strings.Contains(value, "+") {
		t.Errorf("版本号不应含构建后缀: %q", value)
	}

	if value != "dev" && !strings.HasPrefix(value, "v") {
		t.Errorf("版本号应以 v 开头或为 dev: %q", value)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{
		0:       "0 B",
		999:     "999 B",
		1024:    "1.0 KiB",
		1536:    "1.5 KiB",
		1048576: "1.0 MiB",
	}

	for input, expected := range cases {
		if got := formatBytes(input); got != expected {
			t.Errorf("formatBytes(%d) = %q，期望 %q", input, got, expected)
		}
	}
}

func TestParseSeconds(t *testing.T) {
	if _, err := parseSeconds(0, time.Second, time.Minute); err == nil {
		t.Error("0 秒应被拒绝")
	}

	if _, err := parseSeconds(61, time.Second, time.Minute); err == nil {
		t.Error("超过上限应被拒绝")
	}

	duration, err := parseSeconds(15, time.Second, time.Minute)
	if err != nil || duration != 15*time.Second {
		t.Errorf("parseSeconds(15) = %v %v", duration, err)
	}
}

func TestResolveProxy(t *testing.T) {
	t.Setenv(constants.ENV_PROXY, "http://env-proxy:8080")

	if got := resolveProxy("http://flag-proxy:9090"); got != "http://flag-proxy:9090" {
		t.Errorf("显式参数应优先: %q", got)
	}

	if got := resolveProxy(""); got != "http://env-proxy:8080" {
		t.Errorf("应回落到环境变量: %q", got)
	}
}
