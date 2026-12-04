package functions

import (
	"strings"
	"testing"

	"github.com/NezhaCyber/weep/internal/utilities"
)

// TestBannerWordmarkInvariants 钉住 banner 字标的三条约束：
// 纯 ASCII、定宽、行宽一致（否则居中会歪）。
func TestBannerWordmarkInvariants(t *testing.T) {
	if len(bannerWordmark) == 0 {
		t.Fatal("banner 字标为空")
	}

	for index, line := range bannerWordmark {
		for _, char := range line {
			if char > 127 {
				t.Errorf("第 %d 行含非 ASCII 字符 %q：%s", index, char, line)
			}
		}

		if width := len(line); width > bannerWordmarkWidth {
			t.Errorf("第 %d 行宽 %d 超过声明的 %d", index, width, bannerWordmarkWidth)
		}
	}

	widest := 0
	for _, line := range bannerWordmark {
		if width := len(line); width > widest {
			widest = width
		}
	}

	if widest != bannerWordmarkWidth {
		t.Errorf("字标最宽行 %d，声明宽度 %d", widest, bannerWordmarkWidth)
	}
}

// TestCompactBannerFitsNarrowTerminal 保证窄屏 banner 不超宽：
// 40 列是 Termux 竖屏的常见宽度，每一行都必须放得下。
func TestCompactBannerFitsNarrowTerminal(t *testing.T) {
	lines := compactBannerLines("v0.1.0")

	if len(lines) == 0 {
		t.Fatal("紧凑 banner 为空")
	}

	if lines[0] != organizationName {
		t.Errorf("紧凑 banner 首行应是组织名，得到 %q", lines[0])
	}

	for _, line := range lines {
		if width := utilities.Width(line); width > 40 {
			t.Errorf("紧凑 banner 行超宽（%d 列）：%s", width, line)
		}
	}
}

// TestBannerRenders 确认完整 banner 含组织、工具名与版本。
func TestBannerRenders(t *testing.T) {
	output, err := utilities.CaptureOutput(func() error {
		PrintBanner()

		return nil
	})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}

	for _, expected := range []string{organizationName, "weep", displayVersion()} {
		if !strings.Contains(output, expected) {
			t.Errorf("banner 缺少 %q:\n%s", expected, output)
		}
	}
}

// TestUsageTopicsResolvable 保证 `help <topic>` 对每个主题都有内容。
func TestUsageTopicsResolvable(t *testing.T) {
	for _, topic := range HelpTopics() {
		usage, ok := topicUsage(topic)
		if !ok {
			t.Errorf("主题 %q 没有用法文本", topic)

			continue
		}

		if !strings.HasPrefix(strings.TrimSpace(usage), "用法:") {
			t.Errorf("主题 %q 的用法文本缺少「用法:」开头", topic)
		}
	}
}

// TestHelpGroupsCoverRegistry 保证「注册的命令都有帮助入口」：
// 新加子命令却忘了写 help 行，用户只能翻源码。
func TestHelpGroupsCoverRegistry(t *testing.T) {
	documented := make(map[string]bool)

	for _, group := range helpGroups {
		for _, command := range group.Commands {
			fields := strings.Fields(command.Signature)
			if len(fields) > 0 {
				documented[fields[0]] = true
			}
		}
	}

	// 与 internal/app 的注册表对应（app 依赖 functions，测试里不反向引入，
	// 这里显式列出以保持单向依赖）。
	expected := []string{"search", "db", "cache", "update", "man", "version", "help"}

	for _, name := range expected {
		if !documented[name] {
			t.Errorf("命令 %q 没有出现在 helpGroups 里", name)
		}
	}
}

// TestHelpOverviewRenders 确认总览包含三组标题与示例。
func TestHelpOverviewRenders(t *testing.T) {
	output, err := utilities.CaptureOutput(func() error {
		return Help(nil)
	})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}

	for _, expected := range []string{"检索", "本地数据", "数据与维护", "示例", "search"} {
		if !strings.Contains(output, expected) {
			t.Errorf("帮助缺少 %q:\n%s", expected, output)
		}
	}
}

// TestHelpUnknownTopic 确认未知主题会列出可用命令。
func TestHelpUnknownTopic(t *testing.T) {
	_, err := utilities.CaptureOutput(func() error {
		return Help([]string{"nosuch"})
	})
	if err == nil {
		t.Fatal("未知主题应报错")
	}

	if !strings.Contains(err.Error(), "search") {
		t.Errorf("错误信息应列出可用主题: %v", err)
	}
}

// TestManPagesEmbedded 确认手册页确实编进二进制且可读。
func TestManPagesEmbedded(t *testing.T) {
	output, err := utilities.CaptureOutput(func() error {
		return Man([]string{"search"})
	})
	if err != nil {
		t.Fatalf("读取手册失败: %v", err)
	}

	if !strings.Contains(output, "ProxyNova") {
		t.Errorf("手册内容异常:\n%s", output)
	}

	listing, err := utilities.CaptureOutput(func() error {
		return Man(nil)
	})
	if err != nil {
		t.Fatalf("列出手册失败: %v", err)
	}

	for _, page := range []string{"search", "db", "cache", "update", "install"} {
		if !strings.Contains(listing, page) {
			t.Errorf("手册列表缺少 %q:\n%s", page, listing)
		}
	}
}
