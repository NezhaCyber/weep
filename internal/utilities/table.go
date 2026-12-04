package utilities

import (
	"strings"

	"github.com/NezhaCyber/weep/internal/constants"
)

// 输出原语：标题 / 分隔线 / 键值块 / 表格。
//
// 三种宽度形态都要能看：
//
//	wide   (>=100) 双列 + 完整边框
//	normal (64..99) 双列，长值列按预算截断
//	compact(<64)   单列堆叠：标签一行、值换行缩进
//
// 所有排版只依赖 ContentWidth()（COLUMNS 或终端宽度）；宽度未知时
// （管道/重定向）不裁剪、不折行，保证落盘数据完整。
//
// 本工具的表格形状固定为「主键 + 长值」（账号 + 口令、目标 + 端口），
// 因此宽度不够时只压缩最后一列；仍放不下才退化为堆叠。

// Heading 输出小节标题：左侧竖条 + 标题 + 暗灰说明。
func Heading(title string, note string) {
	Println()

	bar := Paint("│", constants.ColorCyan)
	label := Bold(title)

	// 窄屏时说明另起一行，避免标题被挤压。
	if note != "" && SizeNow() == SizeCompact {
		Printf("%s %s\n", bar, label)
		Printf("  %s\n", Dim(note))

		return
	}

	if note == "" {
		Printf("%s %s\n", bar, label)

		return
	}

	Printf("%s %s %s\n", bar, label, Dim(note))
}

// KeyValue 是键值块的一行。
type KeyValue struct {
	Key   string
	Value string
}

// Block 输出「标签 : 值」块。
//
// wide/normal：冒号对齐成两列，值过长时在值列内折行（悬挂缩进）；
// compact：标签一行、值缩进换行，避免标签与值互相挤压。
func Block(pairs []KeyValue, indent int) {
	if len(pairs) == 0 {
		return
	}

	prefix := strings.Repeat(" ", indent)

	labelWidth := 0
	for _, pair := range pairs {
		if width := Width(pair.Key); width > labelWidth {
			labelWidth = width
		}
	}

	contentWidth := ContentWidth()
	compact := SizeNow() == SizeCompact

	for _, pair := range pairs {
		value := pair.Value
		if value == "" {
			value = "—"
		}

		if compact {
			Printf("%s%s\n", prefix, Dim(pair.Key))
			Printf("%s  %s\n", prefix, value)

			continue
		}

		padding := strings.Repeat(" ", labelWidth-Width(pair.Key))

		valueBudget := 0
		if contentWidth > 0 {
			valueBudget = contentWidth - indent - labelWidth - 3
		}

		// 值太长：首行与标签同排，续行缩进到值列，保持「块」的视觉整体。
		if valueBudget > 0 && Width(value) > valueBudget {
			lines := Wrap(value, valueBudget)

			Printf("%s%s%s : %s\n", prefix, Dim(pair.Key), padding, lines[0])

			valueIndent := prefix + strings.Repeat(" ", labelWidth+3)
			for _, line := range lines[1:] {
				Printf("%s%s\n", valueIndent, line)
			}

			continue
		}

		Printf("%s%s%s : %s\n", prefix, Dim(pair.Key), padding, value)
	}
}

// KeyValues 是 Block 的语义化别名（不带缩进）。
func KeyValues(pairs []KeyValue) {
	Block(pairs, 2)
}

// Table 输出带标题的表格。
func Table(title string, headers []string, rows [][]string) {
	renderStringTable(title, headers, nil, rows)
}

// ColoredTable 与 Table 相同，但每列可指定着色函数（nil 表示不着色）。
func ColoredTable(title string, headers []string, colorizers []func(string) string, rows [][]string) {
	renderStringTable(title, headers, colorizers, rows)
}

// renderStringTable 是表格入口：宽度不够时先压缩长值列，再退化为堆叠。
func renderStringTable(title string, headers []string, colorizers []func(string) string, rows [][]string) {
	if title != "" {
		Heading(title, "")
	}

	if len(rows) == 0 {
		Println("  " + Dim("(无数据)"))

		return
	}

	widths := columnWidths(headers, rows)

	if budget := ContentWidth(); budget > 0 && tableWidth(widths) > budget {
		// 只压缩最后一列：本工具的表格都是「主键 + 长值」，
		// 主键（账号/文件/关键词）截断后无法辨认，长值截尾仍可用。
		others := tableWidth(widths) - widths[len(widths)-1]
		available := budget - others - 2

		if available < minValueColumnWidth {
			renderStacked(headers, rows)

			return
		}

		widths[len(widths)-1] = available

		for index := range rows {
			last := len(headers) - 1
			if index < len(rows) && last < len(rows[index]) {
				rows[index][last] = Ellipsis(rows[index][last], widths[last])
			}
		}
	}

	Println(Dim(formatRow(headers, widths, nil)))
	Println(Dim(strings.Repeat("─", tableWidth(widths))))

	for _, row := range rows {
		Println(formatRow(row, widths, colorizers))
	}
}

// minValueColumnWidth 是长值列在截断前的下限：再窄就换堆叠布局。
const minValueColumnWidth = 12

// columnWidths 计算每列的显示宽度（表头与内容取最大）。
func columnWidths(headers []string, rows [][]string) []int {
	widths := make([]int, len(headers))
	for index, header := range headers {
		widths[index] = Width(header)
	}

	for _, row := range rows {
		for index := range headers {
			if index >= len(row) {
				continue
			}

			if width := Width(row[index]); width > widths[index] {
				widths[index] = width
			}
		}
	}

	return widths
}

// renderStacked 是窄屏布局：每个主键一行，其余列键值对缩进列出。
//
// 它的可读性依赖「第一列是主体」这个约定（账号、关键词、文件），
// 与 Table 的调用方保持一致。
func renderStacked(headers []string, rows [][]string) {
	for index, row := range rows {
		if index > 0 {
			Println()
		}

		if len(row) == 0 {
			continue
		}

		Printf("  %s\n", Bold(row[0]))

		budget := ContentWidth() - 8
		if budget <= 0 {
			budget = 0
		}

		for column := 1; column < len(row) && column < len(headers); column++ {
			value := row[column]
			if value == "" {
				value = "—"
			}

			if budget > 0 && Width(value) > budget {
				lines := Wrap(value, budget)
				Printf("    %s %s\n", Dim(headers[column]+":"), lines[0])

				for _, line := range lines[1:] {
					Printf("      %s\n", line)
				}

				continue
			}

			Printf("    %s %s\n", Dim(headers[column]+":"), value)
		}
	}
}

// formatRow 把一行单元格补齐成等宽文本，再按列上色。
//
// 两个细节：
//   - 上色必须在补齐之后：先上色再补空格，颜色转义会把补齐部分吞掉，
//     有颜色的行就会整体错位（这是照抄 pwncamera 排版时最容易带进来的坑）；
//   - 最后一列不补空格：行尾空白既没有信息量，也会被 `| tee` 原样记录。
func formatRow(cells []string, widths []int, colorizers []func(string) string) string {
	parts := make([]string, 0, len(cells))

	for index, cell := range cells {
		width := 0
		if index < len(widths) {
			width = widths[index]
		}

		padding := 0
		if index < len(cells)-1 {
			padding = width - Width(cell)
			if padding < 0 {
				padding = 0
			}
		}

		text := cell + strings.Repeat(" ", padding)
		if colorizers != nil && index < len(colorizers) && colorizers[index] != nil {
			text = colorizers[index](text)
		}

		parts = append(parts, text)
	}

	return strings.TrimRight(strings.Join(parts, "  "), " ")
}

// tableWidth 返回表格总宽（列宽之和 + 列间两格间隔）。
func tableWidth(widths []int) int {
	total := 0
	for index, width := range widths {
		if index > 0 {
			total += 2
		}

		total += width
	}

	return total
}

// cellWidth 计算显示宽度：CJK 与全角字符占 2 列，其余按 1 列。
func cellWidth(text string) int {
	width := 0
	for _, char := range text {
		width += runeWidth(char)
	}

	return width
}

func runeWidth(char rune) int {
	if char == 0 {
		return 0
	}

	if isZeroWidth(char) {
		return 0
	}

	if isWideRune(char) {
		return 2
	}

	return 1
}

// isZeroWidth 覆盖组合符、格式字符与变体选择符。
func isZeroWidth(char rune) bool {
	switch {
	case char >= 0x0300 && char <= 0x036F,
		char >= 0x200B && char <= 0x200F,
		char >= 0xFE00 && char <= 0xFE0F,
		char >= 0xFE20 && char <= 0xFE2F:
		return true
	}

	return false
}

// isWideRune 覆盖 East Asian Wide/Fullwidth 的主要区段。
func isWideRune(char rune) bool {
	switch {
	case char >= 0x1100 && char <= 0x115F,
		char >= 0x2E80 && char <= 0x303E,
		char >= 0x3041 && char <= 0x33FF,
		char >= 0x3400 && char <= 0x4DBF,
		char >= 0x4E00 && char <= 0x9FFF,
		char >= 0xA000 && char <= 0xA4CF,
		char >= 0xAC00 && char <= 0xD7A3,
		char >= 0xF900 && char <= 0xFAFF,
		char >= 0xFE30 && char <= 0xFE6F,
		char >= 0xFF00 && char <= 0xFF60,
		char >= 0xFFE0 && char <= 0xFFE6,
		char >= 0x1F300 && char <= 0x1F64F,
		char >= 0x1F900 && char <= 0x1F9FF,
		char >= 0x20000 && char <= 0x3FFFD:
		return true
	}

	return false
}
