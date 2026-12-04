package utilities

import (
	"strings"
	"testing"
	"time"
)

func TestWidth(t *testing.T) {
	cases := map[string]int{
		"":        0,
		"abc":     3,
		"账号":      4,
		"账号abc":   7,
		"a\u0301": 1,
	}

	for input, expected := range cases {
		if got := Width(input); got != expected {
			t.Errorf("Width(%q) = %d，期望 %d", input, got, expected)
		}
	}
}

func TestEllipsis(t *testing.T) {
	if got := Ellipsis("short", 10); got != "short" {
		t.Errorf("未超宽不应截断: %q", got)
	}

	text := "user@verylongexample.com"
	got := Ellipsis(text, 12)

	if Width(got) > 12 {
		t.Errorf("截断后宽度 %d 超过 12: %q", Width(got), got)
	}

	if !strings.Contains(got, "…") {
		t.Errorf("截断结果应含省略号: %q", got)
	}

	if !strings.HasPrefix(got, "use") || !strings.HasSuffix(got, "om") {
		t.Errorf("应保留两端: %q", got)
	}

	if got := Ellipsis("abc", 1); got != "…" {
		t.Errorf("limit=1 应只返回省略号: %q", got)
	}
}

func TestPad(t *testing.T) {
	if got := PadRight("账号", 6); got != "账号  " {
		t.Errorf("PadRight = %q", got)
	}

	if got := PadRight("tools", 3); got != "tools" {
		t.Errorf("超宽应原样返回: %q", got)
	}
}

func TestWrap(t *testing.T) {
	lines := Wrap("alpha beta gamma delta", 11)

	for _, line := range lines {
		if Width(line) > 11 {
			t.Errorf("行超宽: %q (%d)", line, Width(line))
		}
	}

	if strings.Join(lines, " ") != "alpha beta gamma delta" {
		t.Errorf("折行改变了内容: %v", lines)
	}

	// 单个超长单词硬切。
	long := Wrap(strings.Repeat("x", 25), 10)
	if len(long) != 3 {
		t.Errorf("长单词应切成 3 行，实际 %d: %v", len(long), long)
	}

	// limit<=0 时原样返回。
	if got := Wrap("a b", 0); len(got) != 1 {
		t.Errorf("limit=0 不应折行: %v", got)
	}
}

func TestFormatCount(t *testing.T) {
	cases := map[int]string{
		0:       "0",
		999:     "999",
		1000:    "1,000",
		1234567: "1,234,567",
		-1234:   "-1,234",
	}

	for input, expected := range cases {
		if got := FormatCount(input); got != expected {
			t.Errorf("FormatCount(%d) = %q，期望 %q", input, got, expected)
		}
	}
}

func TestFormatDurationAndHuman(t *testing.T) {
	if got := FormatDuration(500 * time.Microsecond); !strings.HasSuffix(got, "µs") {
		t.Errorf("微秒格式错误: %q", got)
	}

	if got := FormatDuration(250 * time.Millisecond); got != "250ms" {
		t.Errorf("毫秒格式错误: %q", got)
	}

	if got := FormatDuration(1500 * time.Millisecond); got != "1.5s" {
		t.Errorf("秒格式错误: %q", got)
	}

	if got := FormatDuration(90 * time.Second); got != "1m30s" {
		t.Errorf("分钟格式错误: %q", got)
	}

	if got := FormatHuman(24 * time.Hour); got != "1 天" {
		t.Errorf("24 小时应显示为 1 天: %q", got)
	}

	if got := FormatHuman(30 * time.Hour); got != "1 天 6 小时" {
		t.Errorf("跨天格式错误: %q", got)
	}

	if got := FormatHuman(23*time.Hour + 59*time.Minute); got != "23 小时 59 分" {
		t.Errorf("小时格式错误: %q", got)
	}

	if got := FormatHuman(90 * time.Minute); got != "1 小时 30 分" {
		t.Errorf("小时格式错误: %q", got)
	}

	if got := FormatHuman(2 * time.Minute); got != "2 分" {
		t.Errorf("整分格式错误: %q", got)
	}
}

func TestCaptureOutput(t *testing.T) {
	output, err := CaptureOutput(func() error {
		Println("hello")
		Printf("%s", "world\n")

		return nil
	})
	if err != nil {
		t.Fatalf("捕获失败: %v", err)
	}

	if !strings.Contains(output, "hello") || !strings.Contains(output, "world") {
		t.Errorf("捕获内容缺失: %q", output)
	}

	if OutputCaptured() {
		t.Error("捕获结束后应恢复")
	}

	if ColorEnabled() {
		t.Error("非 TTY 测试环境不应上色")
	}
}
