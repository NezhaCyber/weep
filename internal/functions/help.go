// help.go 实现 `weep help` 与各子命令的用法总览。
//
// 三档布局（见 utilities.SizeNow）：
//
//	wide   (>=100) banner 带右栏 / 命令双列 + 描述
//	normal (64..99) banner 只留品牌行 / 命令双列
//	compact(<64)   banner 单行 / 命令改为「签名一行、描述换行缩进」
//
// 输出被重定向时（宽度未知）按 normal 处理但不折行：
// 落盘给人看的内容优先保持整行完整。
package functions

import (
	"fmt"
	"sort"
	"strings"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// bannerWordmark 是启动 banner 的字标（WEEP 的 figlet Standard 字形）。
//
// 与原版 LeakSearch / pwncamera 使用同一种 5 行 figlet 风格，满足三条约束：
//   - 纯 ASCII：不依赖 Unicode 框线/块字符，CJK 宽度设置不同的终端也不会错位；
//   - 定宽 30 列：40 列竖屏也能完整显示，更窄时退回单行品牌；
//   - 大写字形：小写 figlet 在 13px 字号与 SSH 低对比度下容易糊。
var bannerWordmark = []string{
	`__        _______ _____ ____`,
	`\ \      / / ____| ____|  _ \`,
	` \ \ /\ / /|  _| |  _| | |_) |`,
	`  \ V  V / | |___| |___|  __/`,
	`   \_/\_/  |_____|_____|_|`,
}

// bannerWordmarkWidth 是字标的显示宽（纯 ASCII，宽度即列数）。
const bannerWordmarkWidth = 30

// organizationName 是项目署名，出现在启动 banner 与 version 命令里。
//
// 唯一来源是 constants.DeveloperMetadata：改名时不应该出现「banner 改了、
// version 没改」的半套署名。
var organizationName = constants.DeveloperMetadata.Organisation

// helpSignatureCap 限定签名列最大显示宽；超过的命令签名独占一行。
const helpSignatureCap = 34

// helpGroup 是一组命令。
type helpGroup struct {
	Title    string
	Note     string
	Commands []helpCommand
}

type helpCommand struct {
	Signature string
	Summary   string
	Usage     string
}

// helpGroups 按使用阶段分组：检索 → 本地数据 → 数据与维护。
var helpGroups = []helpGroup{
	{
		Title: "检索",
		Note:  "泄露库查询",
		Commands: []helpCommand{
			{Signature: "search <关键词> [选项]", Summary: "查泄露记录：ProxyNova 公共库或本地 dump", Usage: searchUsage},
		},
	},
	{
		Title: "本地数据",
		Note:  "离线可用",
		Commands: []helpCommand{
			{Signature: "db stats <文件>", Summary: "统计行数、记录形态、域名与重复行", Usage: dbUsage},
			{Signature: "db grep <文件> <关键词>", Summary: "纯本地流式匹配，不联网也不写缓存", Usage: dbUsage},
		},
	},
	{
		Title: "数据与维护",
		Commands: []helpCommand{
			{Signature: "cache list|show|clear|path|status", Summary: "查看与清理本机缓存", Usage: cacheUsage},
			{Signature: "update [--check]", Summary: "检查并升级到最新版本", Usage: updateUsage},
			{Signature: "man [page]", Summary: "离线手册", Usage: manUsage},
			{Signature: "version", Summary: "版本、平台与数据目录", Usage: versionUsage},
			{Signature: "help [command]", Summary: "本帮助或单命令用法", Usage: helpUsage},
		},
	},
}

// examples 是 help 尾部的常用示例：命令 + 一句话说明。
var examples = [][2]string{
	{"weep test@example.com", "检索邮箱在 COMBO 库里的泄露记录"},
	{"weep search acme.com -n 100 -o leaks.json", "取满接口窗口并落盘 JSON"},
	{"weep search admin -d dumps/combo.txt.gz -n 0", "本地 gzip dump 全量匹配"},
	{"weep db stats dumps/combo.txt", "先看清 dump 的规模与形态"},
	{"weep cache list", "复用 24 小时内的缓存结果"},
	{"weep update --check", "确认是否为新版本"},
}

// PrintBanner 输出启动 banner；由 app.Run 在交互场景调用一次。
//
// 布局：字标居中，下面两行说明（组织、版本与定位），宽屏再加一行许可证。
// 终端窄到放不下字标时退回单行品牌，避免折行把 ASCII 字标打散。
func PrintBanner() {
	version := displayVersion()
	utilities.Println()

	contentWidth := utilities.ContentWidth()

	if utilities.SizeNow() == utilities.SizeCompact || (contentWidth > 0 && contentWidth-4 < bannerWordmarkWidth) {
		printCompactBanner(version)

		return
	}

	indent := 2
	if contentWidth > 0 {
		indent = (contentWidth - bannerWordmarkWidth) / 2
		if indent < 2 {
			indent = 2
		}
	}

	gutter := strings.Repeat(" ", indent)

	for index, line := range bannerWordmark {
		// 顶部两行压暗、中间两行提亮、末行压暗：给字标一点纵深感，
		// 又不至于逐行换色显得花。
		paint := utilities.Cyan
		switch {
		case index < 2, index == len(bannerWordmark)-1:
			paint = utilities.Dim
		}

		utilities.Println(paint(gutter + strings.TrimRight(line, " ")))
	}

	// 署名放在字标正下方：先认组织，再读工具与版本。
	utilities.Println(centered(indent, bannerWordmarkWidth, utilities.Bold(utilities.Red(organizationName))))

	headline := constants.TOOL_NAME + " " + version

	subtitle := "COMBO 泄露检索 · 单文件二进制 · 无外部依赖"
	if utilities.SizeNow() == utilities.SizeWide {
		subtitle += " · 原版 LeakSearch 的 Go 重写"
	}

	utilities.Println(centered(indent, bannerWordmarkWidth, utilities.Bold(headline)))
	utilities.Println(centered(indent, bannerWordmarkWidth, utilities.Dim(subtitle)))

	if utilities.SizeNow() == utilities.SizeWide {
		utilities.Println(centered(indent, bannerWordmarkWidth,
			utilities.Dim("GPLv3 · 仅限合规用途 · 原版 "+constants.ORIGINAL_AUTHOR)))
	}

	utilities.Println()
}

// centered 在给定缩进与宽度内居中一行文本（按显示宽，CJK 占 2 列）。
func centered(indent int, width int, text string) string {
	padding := (width - utilities.Width(stripAnsi(text))) / 2
	if padding < 0 {
		padding = 0
	}

	return strings.Repeat(" ", indent+padding) + text
}

// stripAnsi 去掉 ANSI 转义，只用于计算显示宽（上色后的文本不能直接量宽）。
func stripAnsi(text string) string {
	if !strings.Contains(text, "\x1b[") {
		return text
	}

	var builder strings.Builder

	runes := []rune(text)

	for index := 0; index < len(runes); index++ {
		if runes[index] != 0x1b || index+1 >= len(runes) || runes[index+1] != '[' {
			builder.WriteRune(runes[index])

			continue
		}

		index += 2
		for index < len(runes) && !(runes[index] >= 'a' && runes[index] <= 'z') {
			index++
		}
	}

	return builder.String()
}

// compactBannerLines 返回窄屏 banner 的纯文本行（不含颜色，便于测试宽度）。
func compactBannerLines(version string) []string {
	return []string{
		organizationName,
		constants.TOOL_NAME + " " + version,
		"COMBO 泄露检索 · Termux 可用",
	}
}

// printCompactBanner 是窄屏 banner：组织名 + 品牌行 + 定位行，不占垂直空间。
func printCompactBanner(version string) {
	lines := compactBannerLines(version)

	utilities.Println(utilities.Bold(utilities.Red(lines[0])))

	for _, line := range lines[1:] {
		utilities.Println(utilities.Dim(line))
	}

	utilities.Println()
}

// Help 是 help 子命令的实现。可选参数为命令名，打印该命令的详细用法。
func Help(arguments []string) error {
	if len(arguments) > 0 {
		topic := strings.ToLower(strings.TrimSpace(arguments[0]))

		if topic == "-h" || topic == "--help" || topic == "help" {
			printUsage(helpUsage)

			return nil
		}

		if usage, ok := topicUsage(topic); ok {
			printUsage(usage)

			return nil
		}

		return fmt.Errorf("没有 %q 的帮助页\n可用: %s", topic, strings.Join(HelpTopics(), ", "))
	}

	printOverview()

	return nil
}

// printOverview 输出分组总览。
func printOverview() {
	printUsageLine()

	for _, group := range helpGroups {
		groupHeading(group.Title, group.Note)
		printCommands(group.Commands)
	}

	printExamples()
	printFooter()
}

// printUsageLine 输出最上方的一行式用法。
func printUsageLine() {
	hint := constants.TOOL_NAME + " user@example.com   （等价 search）"

	utilities.Printf("%s  %s <命令> [参数]\n", utilities.Bold("用法"), constants.TOOL_NAME)
	utilities.Printf("      %s\n", utilities.Dim(hint))
}

// groupHeading 输出带填充线的分组标题；窄屏时不画填充线。
func groupHeading(title string, note string) {
	utilities.Println()

	label := "── " + title + " "

	// 填充线不跟随超宽屏：一行 140 个破折号既难看也难分辨边界，
	// 统一封顶在 76 列。
	width := utilities.LayoutWidth()
	if width > 76 {
		width = 76
	}

	if utilities.SizeNow() == utilities.SizeCompact || width-utilities.Width(label)-utilities.Width(note)-1 < 3 {
		if note == "" {
			utilities.Println(utilities.Cyan(label + "──"))

			return
		}

		utilities.Println(utilities.Cyan(label+"──") + " " + utilities.Dim(note))

		return
	}

	filler := strings.Repeat("─", width-utilities.Width(label)-utilities.Width(note)-1)

	if note == "" {
		utilities.Printf("%s\n", utilities.Dim(label+filler))

		return
	}

	utilities.Printf("%s %s\n", utilities.Dim(label+filler), utilities.Dim(note))
}

// printCommands 输出一组命令：宽屏双列，窄屏签名/描述两行。
func printCommands(commands []helpCommand) {
	if utilities.SizeNow() == utilities.SizeCompact {
		for _, command := range commands {
			utilities.Printf("  %s\n", utilities.Green(command.Signature))

			budget := utilities.ContentWidth() - 6
			for _, line := range utilities.Wrap(command.Summary, budget) {
				utilities.Printf("      %s\n", utilities.Dim(line))
			}
		}

		return
	}

	signatureWidth := 0
	for _, command := range commands {
		if width := utilities.Width(command.Signature); width > signatureWidth && width <= helpSignatureCap {
			signatureWidth = width
		}
	}

	for _, command := range commands {
		width := utilities.Width(command.Signature)

		if width > helpSignatureCap {
			utilities.Printf("  %s\n", utilities.Green(command.Signature))

			budget := utilities.ContentWidth() - 6
			for _, line := range utilities.Wrap(command.Summary, budget) {
				utilities.Printf("      %s\n", utilities.Dim(line))
			}

			continue
		}

		padding := strings.Repeat(" ", signatureWidth-width)
		budget := utilities.ContentWidth() - 6 - signatureWidth

		if budget > 0 && utilities.Width(command.Summary) > budget {
			utilities.Printf("  %s%s\n", utilities.Green(command.Signature), padding)

			for _, line := range utilities.Wrap(command.Summary, budget+signatureWidth) {
				utilities.Printf("      %s\n", utilities.Dim(line))
			}

			continue
		}

		utilities.Printf("  %s%s  %s\n",
			utilities.Green(command.Signature), padding,
			utilities.Dim(command.Summary))
	}
}

// printExamples 输出示例段。
func printExamples() {
	groupHeading("示例", "可直接复制")

	width := 0
	for _, example := range examples {
		if value := utilities.Width(example[0]); value > width {
			width = value
		}
	}

	compact := utilities.SizeNow() == utilities.SizeCompact

	for _, example := range examples {
		if compact {
			utilities.Printf("  %s %s\n", utilities.Cyan("$"), example[0])
			utilities.Printf("      %s\n", utilities.Dim(example[1]))

			continue
		}

		padding := strings.Repeat(" ", width-utilities.Width(example[0]))
		utilities.Printf("  %s %s%s  %s\n",
			utilities.Cyan("$"), example[0], padding,
			utilities.Dim(example[1]))
	}
}

// printFooter 输出尾部的进阶入口。
func printFooter() {
	groupHeading("更多", "")

	rows := [][2]string{
		{constants.TOOL_NAME + " man search", "完整手册（search / db / cache / update / install）"},
		{constants.TOOL_NAME + " help search", "单个命令的详细用法"},
		{constants.TOOL_NAME + " -v search acme.com", "输出分页、缓存与判定细节"},
	}

	width := 0
	for _, row := range rows {
		if value := utilities.Width(row[0]); value > width {
			width = value
		}
	}

	compact := utilities.SizeNow() == utilities.SizeCompact

	for _, row := range rows {
		if compact {
			utilities.Printf("  %s\n", utilities.Green(row[0]))
			utilities.Printf("      %s\n", utilities.Dim(row[1]))

			continue
		}

		padding := strings.Repeat(" ", width-utilities.Width(row[0]))
		utilities.Printf("  %s%s  %s\n", utilities.Green(row[0]), padding, utilities.Dim(row[1]))
	}

	utilities.Println()
}

// topicUsage 返回某命令的详细用法文本。
func topicUsage(topic string) (string, bool) {
	usage, ok := map[string]string{
		"search":  searchUsage,
		"db":      dbUsage,
		"cache":   cacheUsage,
		"update":  updateUsage,
		"man":     manUsage,
		"version": versionUsage,
		"install": installUsage,
		"help":    helpUsage,
	}[topic]

	return usage, ok
}

// HelpTopics 返回可查询帮助的命令名。
func HelpTopics() []string {
	topics := []string{"search", "db", "cache", "update", "man", "install", "version", "help"}
	sort.Strings(topics)

	return topics
}
