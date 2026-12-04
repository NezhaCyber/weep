// Package leak 实现泄露库的领域逻辑：解析 `账号:口令`、关键词匹配、
// 去重与本地文件的流式读取。
//
// 与 functions 分开的原因：这些规则需要独立单测（一个冒号在口令里、
// 一个 4GB 的 gzip 字典、一行 1MB 的脏数据），而命令层还混着
// 终端排版与网络请求，放进同一个包里很难把边界测干净。
package leak

import (
	"strings"

	"github.com/NezhaCyber/weep/internal/model"
)

// ParseLine 把一行原始文本解析成记录。
//
// COMBO 导出的标准形态是 `账号:口令`，但分隔符只按第一个冒号切：
// 口令里出现冒号非常常见（`admin:pa:ss`），若按全部冒号切，
// 这类记录会被原版 LeakSearch 直接丢掉（它只保留 len(parts)==2 的行）。
//
// 没有冒号的行不丢弃：LeakSearch 的本地文件常被当作纯口令字典使用，
// 命中关键词的行本身就是有效结果，此时 Password 即整行。
func ParseLine(line string) model.Record {
	cleaned := strings.TrimRight(line, "\r\n")
	cleaned = strings.TrimPrefix(cleaned, "\ufeff")

	record := model.Record{Line: cleaned}

	separator := strings.Index(cleaned, ":")
	if separator < 0 {
		record.Password = cleaned

		return record
	}

	record.Username = cleaned[:separator]
	record.Password = cleaned[separator+1:]
	record.Paired = true

	return record
}

// ParseLines 批量解析，保持原始顺序。
func ParseLines(lines []string) []model.Record {
	records := make([]model.Record, 0, len(lines))

	for _, line := range lines {
		records = append(records, ParseLine(line))
	}

	return records
}

// MaskSecret 遮蔽口令，只保留首字符与长度提示。
//
// 用于 `cache show` 与 `--mask`：投屏、截图、录屏时不应让完整口令
// 出现在画面里，但保留首字符与长度仍能帮助核对「是不是这条」。
func MaskSecret(secret string) string {
	runes := []rune(secret)

	switch {
	case len(runes) == 0:
		return ""
	case len(runes) <= 2:
		return strings.Repeat("*", len(runes))
	default:
		return string(runes[0]) + strings.Repeat("*", len(runes)-1)
	}
}

// MaskRecord 返回口令与原始行都已遮蔽的副本。
//
// 原始行必须一起替换：`--mask` 的输出里如果 `line` 还是明文口令，
// 遮蔽就形同虚设（cp / tee / 截图都可能把它带出去）。
func MaskRecord(record model.Record) model.Record {
	masked := record
	masked.Password = MaskSecret(record.Password)

	if record.Paired {
		masked.Line = record.Username + ":" + masked.Password
	} else {
		masked.Line = masked.Password
	}

	return masked
}

// Dedupe 保序去重（按原始行），返回去重后的记录与被合并的重复条数。
//
// 去重默认开启：COMBO 库里同一个 `邮箱:口令` 往往出现在多个 dump 中，
// 不去重的话「拉取 100 条」里可能有 30 条完全重复，看起来像工具出了问题。
func Dedupe(records []model.Record) ([]model.Record, int) {
	seen := make(map[string]struct{}, len(records))
	unique := make([]model.Record, 0, len(records))
	duplicates := 0

	for _, record := range records {
		if _, exists := seen[record.Line]; exists {
			duplicates++

			continue
		}

		seen[record.Line] = struct{}{}
		unique = append(unique, record)
	}

	return unique, duplicates
}

// Domain 返回记录归属的域名；无法判断时返回空串。
//
// 只有成对记录才有「账号」可分析；裸口令没有域名概念，直接跳过，
// 避免把 `p@ssword` 里的 `ssword` 当成域名统计。
func Domain(record model.Record) string {
	if !record.Paired {
		return ""
	}

	at := strings.LastIndex(record.Username, "@")
	if at < 0 || at == len(record.Username)-1 {
		return ""
	}

	return strings.ToLower(record.Username[at+1:])
}

// Placeholder 是空值在表格里的占位符，与 utilities 的排版保持一致。
const Placeholder = "—"

// DisplayUsername 返回用于展示的账号列：裸口令行没有账号，用占位符。
func DisplayUsername(record model.Record) string {
	if record.Paired {
		return record.Username
	}

	return Placeholder
}

// DisplayPassword 返回用于展示的口令列（已按 mask 决定是否遮蔽）。
func DisplayPassword(record model.Record, mask bool) string {
	if record.Password == "" {
		return Placeholder
	}

	if mask {
		return MaskSecret(record.Password)
	}

	return record.Password
}
