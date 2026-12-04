// options.go 是各子命令共享的参数与输入解析层。
//
// 每个子命令一个独立 FlagSet，而不是一张全局开关表：检索用 search 的
// 开关，清缓存用 cache 的开关，帮助文本因此能贴着动作讲清楚，
// 而不是堆一张 40 项的大表。
package functions

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// NewFlagSet 构造一个静默的 FlagSet：错误信息由我们自己排版，
// 默认的 "flag provided but not defined" 前缀对使用者不友好。
func NewFlagSet(name string) *flag.FlagSet {
	flagSet := flag.NewFlagSet(name, flag.ContinueOnError)
	flagSet.SetOutput(os.Stdout)

	// flag 包在 -h 时会先调用自身 Usage 打一份 "Usage of xxx:" 再返回
	// ErrHelp；那份输出没有分组、没有中文，和本工具的帮助风格冲突。
	// 置空后统一由 printUsage 渲染。
	flagSet.Usage = func() {}

	return flagSet
}

// ParseFlagSet 解析参数并统一处理 -h/--help 与错误。
// 返回 done=true 表示调用方应直接返回（帮助已打印）。
func ParseFlagSet(flagSet *flag.FlagSet, arguments []string, usage string) (done bool, err error) {
	if err := flagSet.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(usage)

			return true, nil
		}

		return true, fmt.Errorf("%v\n提示: 用 -h 查看可用选项", err)
	}

	return false, nil
}

// SplitArguments 把原始参数拆成「开关」与「位置参数」两部分。
//
// 为什么需要它：Go 的 flag 包在遇到第一个非开关参数时就停止解析，
// 而现场习惯是 `weep search acme.com -n 50`——关键词在前、
// 开关在后。若不预先拆分，后面的开关会被当成位置参数静默忽略，
// 这类「命令看起来生效了但没生效」的失败比报错更危险。
//
// valueFlags 列出必须吃掉下一个 token 的开关名；带 "=" 的写法
// （--number=50）不消耗额外 token。
func SplitArguments(arguments []string, valueFlags map[string]bool) ([]string, []string) {
	flags := make([]string, 0, len(arguments))
	positional := make([]string, 0, len(arguments))

	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]

		// 单独的 "-" 通常表示 stdin，按位置参数处理。
		if !strings.HasPrefix(argument, "-") || argument == "-" {
			positional = append(positional, argument)

			continue
		}

		flags = append(flags, argument)

		if strings.Contains(argument, "=") {
			continue
		}

		if valueFlags[argument] && index+1 < len(arguments) {
			index++
			flags = append(flags, arguments[index])
		}
	}

	return flags, positional
}

// printUsage 渲染用法文本。
//
// usage.go 里的文本只负责「内容」，列对齐与折行交给这里：
//   - 两列行（"  标签    描述"）按本段最长标签对齐；
//   - 窄屏（compact）改成「标签一行、描述缩进换行」；
//   - 中等宽度下描述超长时在描述列内折行，保持悬挂缩进。
func printUsage(usage string) {
	lines := strings.Split(strings.TrimSpace(usage), "\n")
	compact := utilities.SizeNow() == utilities.SizeCompact
	contentWidth := utilities.ContentWidth()

	for index := 0; index < len(lines); {
		label, description, ok := splitUsageItem(lines[index])

		if !ok {
			printUsageRawLine(lines[index])
			index++

			continue
		}

		type item struct{ label, description string }

		items := []item{{label: label, description: description}}
		index++

		for index < len(lines) {
			nextLabel, nextDescription, nextOk := splitUsageItem(lines[index])
			if !nextOk {
				break
			}

			items = append(items, item{label: nextLabel, description: nextDescription})
			index++
		}

		width := 0
		for _, entry := range items {
			if current := utilities.Width(entry.label); current > width {
				width = current
			}
		}

		for _, entry := range items {
			if compact {
				utilities.Printf("  %s\n", utilities.Green(entry.label))

				budget := contentWidth - 6
				for _, line := range utilities.Wrap(entry.description, budget) {
					utilities.Printf("      %s\n", utilities.Dim(line))
				}

				continue
			}

			padding := strings.Repeat(" ", width-utilities.Width(entry.label))
			budget := 0
			if contentWidth > 0 {
				budget = contentWidth - 2 - width - 2
			}

			if budget > 0 && utilities.Width(entry.description) > budget {
				utilities.Printf("  %s%s\n", utilities.Green(entry.label), padding)

				for _, line := range utilities.Wrap(entry.description, contentWidth-4) {
					utilities.Printf("    %s\n", utilities.Dim(line))
				}

				continue
			}

			utilities.Printf("  %s%s  %s\n", utilities.Green(entry.label), padding, utilities.Dim(entry.description))
		}
	}

	utilities.Println()
}

// splitUsageItem 把「  标签    描述」拆成两段；不匹配返回 ok=false。
//
// 判定条件刻意保守：必须以两个空格缩进，且标签与描述之间至少两个空格；
// 三个空格缩进视为续行。这样 "用法:"、"ONVIF"、"说明:" 这类整行内容
// 会原样透传，不会被误拆成两列。
func splitUsageItem(line string) (string, string, bool) {
	if !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "   ") {
		return "", "", false
	}

	body := strings.TrimPrefix(line, "  ")

	for offset := 1; offset < len(body)-1; offset++ {
		if body[offset] != ' ' || body[offset+1] != ' ' {
			continue
		}

		label := strings.TrimSpace(body[:offset])
		description := strings.TrimSpace(body[offset:])

		if label == "" || description == "" {
			continue
		}

		return label, description, true
	}

	return "", "", false
}

// printUsageRawLine 输出不需要对齐的单行内容。
func printUsageRawLine(line string) {
	switch {
	case line == "":
		utilities.Println()

	case strings.HasPrefix(line, "用法:"):
		utilities.Printf("%s%s\n", utilities.Bold("用法:"), strings.TrimPrefix(line, "用法:"))

	case !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t"):
		// 分组名：用青色标出，帮助文本里形成层级。
		utilities.Printf("%s\n", utilities.Cyan(line))

	default:
		utilities.Println(line)
	}
}

// parseSeconds 把「秒」形式的参数转成 time.Duration 并校验范围。
func parseSeconds(value int, minimum time.Duration, maximum time.Duration) (time.Duration, error) {
	duration := time.Duration(value) * time.Second

	if duration < minimum || duration > maximum {
		return 0, fmt.Errorf("超时必须在 %d 到 %d 秒之间", int(minimum.Seconds()), int(maximum.Seconds()))
	}

	return duration, nil
}

// parseNonNegative 校验非负整数参数。
func parseNonNegative(name string, value int) (int, error) {
	if value < 0 {
		return 0, fmt.Errorf("%s 不能为负数", name)
	}

	return value, nil
}

// resolveProxy 返回生效的代理地址：显式参数 > 环境变量 > 空（走系统代理）。
func resolveProxy(flagValue string) string {
	if trimmed := strings.TrimSpace(flagValue); trimmed != "" {
		return trimmed
	}

	return strings.TrimSpace(os.Getenv(constants.ENV_PROXY))
}

// resolveEndpoint 返回生效的 ProxyNova 接口地址。
func resolveEndpoint() string {
	if override := strings.TrimSpace(os.Getenv(constants.ENV_PROXYNOVA_ENDPOINT)); override != "" {
		return override
	}

	return constants.PROXYNOVA_ENDPOINT
}

// formatBytes 输出人类可读的字节数（1024 进制）。
func formatBytes(size int64) string {
	const unit = 1024

	if size < unit {
		return fmt.Sprintf("%d B", size)
	}

	divisor, exponent := int64(unit), 0
	for value := size / unit; value >= unit; value /= unit {
		divisor *= unit
		exponent++
	}

	return fmt.Sprintf("%.1f %ciB", float64(size)/float64(divisor), "KMGTPE"[exponent])
}

// displayVersion 归一化展示用版本号：去掉构建后缀，保留 v 前缀。
func displayVersion() string {
	value := constants.EffectiveVersion()

	if value == "" {
		return "dev"
	}

	value = strings.TrimPrefix(value, "v")

	for _, separator := range []string{"+", "-"} {
		if index := strings.Index(value, separator); index >= 0 {
			value = value[:index]
		}
	}

	if value == "dev" || value == "" {
		return "dev"
	}

	return "v" + value
}
