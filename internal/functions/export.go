// export.go 负责输出规划与三种落盘/标准输出格式：json / csv / txt。
//
// 三种格式的定位：
//
//	json  脚本消费：字段稳定，masked 标志明确；
//	csv   Excel / jq 之间的通用格式：标准转义，无排版空格；
//	txt   人读：固定宽度表格 + 头部元信息，无 ANSI 转义。
//
// 所有写文件都走 storage.WriteFileAtomic（0600）：泄露检索的产物
// 本身就是敏感数据，不应该被同机其他用户读到。
package functions

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/leak"
	"github.com/NezhaCyber/weep/internal/model"
	"github.com/NezhaCyber/weep/internal/storage"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// outputPlan 是解析后的输出意图。
type outputPlan struct {
	// Format 是 table / json / csv / txt。
	Format string
	// Path 为空表示写 stdout。
	Path string
	// Explicit 表示格式是用户显式指定的（--json / --format）。
	//
	// 用途：`--json -o f.json` 的语义是「数据进文件、stdout 不要废话」；
	// 而 `-o f.json`（格式由扩展名推断）仍应给出一份人类摘要。
	// 两种情况都是 json，只有这个标志能区分。
	Explicit bool
}

// Machine 表示输出必须是机器可读的：stdout 上不能混入步骤与日志。
func (p outputPlan) Machine() bool {
	return p.Format != "table"
}

// resolveOutputPlan 决定格式与目标：显式 --format 优先，其次按扩展名推断。
func resolveOutputPlan(options searchOptions) (outputPlan, error) {
	format := strings.ToLower(strings.TrimSpace(options.Format))
	path := strings.TrimSpace(options.Output)
	explicit := format != ""

	if format == "" {
		if path != "" {
			switch strings.ToLower(filepath.Ext(path)) {
			case ".json":
				format = "json"
			case ".csv":
				format = "csv"
			default:
				format = "txt"
			}
		} else {
			format = "table"
		}
	}

	switch format {
	case "table", "json", "csv", "txt":
	default:
		return outputPlan{}, fmt.Errorf("不支持的输出格式: %s（可用 table/json/csv/txt）", format)
	}

	if path != "" {
		// 文件里没有终端宽度可言，「table」落到 txt。
		if format == "table" {
			format = "txt"
		}

		if err := storage.ValidateOutputPath(path); err != nil {
			return outputPlan{}, fmt.Errorf("输出路径不可用: %w", err)
		}
	}

	return outputPlan{Format: format, Path: path, Explicit: explicit}, nil
}

// exportReport 是 JSON 输出的稳定结构。
//
// 字段名一旦发布就不再改：脚本与 jq 表达式依赖它们。
type exportReport struct {
	Tool        string         `json:"tool"`
	Version     string         `json:"version"`
	GeneratedAt time.Time      `json:"generated_at"`
	Keyword     string         `json:"keyword"`
	Source      string         `json:"source"`
	SourceKind  string         `json:"source_kind"`
	Total       int            `json:"total"`
	Returned    int            `json:"returned"`
	Masked      bool           `json:"masked"`
	Records     []model.Record `json:"records"`
}

// encodeResult 把结果编码成目标格式（含末尾换行）。
func encodeResult(result model.Result, options searchOptions, format string) ([]byte, error) {
	records := recordsForExport(result.Records, options.Mask)

	switch format {
	case "json":
		return encodeJSON(result, records, options.Mask)
	case "csv":
		return encodeCSV(records)
	case "txt":
		return encodeText(result, records, options.Mask), nil
	default:
		return nil, fmt.Errorf("不支持的输出格式: %s", format)
	}
}

// recordsForExport 返回导出用记录；--mask 时口径与表格一致。
func recordsForExport(records []model.Record, mask bool) []model.Record {
	exported := make([]model.Record, 0, len(records))

	for _, record := range records {
		if mask {
			exported = append(exported, leak.MaskRecord(record))

			continue
		}

		exported = append(exported, record)
	}

	return exported
}

// encodeJSON 输出缩进 JSON：人也能读，diff 也友好。
func encodeJSON(result model.Result, records []model.Record, masked bool) ([]byte, error) {
	report := exportReport{
		Tool:        constants.TOOL_NAME,
		Version:     displayVersion(),
		GeneratedAt: time.Now().UTC(),
		Keyword:     result.Keyword,
		Source:      result.Source,
		SourceKind:  result.SourceKind,
		Total:       result.Total,
		Returned:    len(records),
		Masked:      masked,
		Records:     records,
	}

	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}

	return append(encoded, '\n'), nil
}

// encodeCSV 输出标准 CSV：带表头，字段由 encoding/csv 负责转义。
//
// 遮蔽时连 line 列一起遮蔽：否则「masked=true 但 line 里是明文口令」
// 会让遮蔽形同虚设。
func encodeCSV(records []model.Record) ([]byte, error) {
	buffer := &bytes.Buffer{}
	writer := csv.NewWriter(buffer)

	if err := writer.Write([]string{"line", "username", "password", "paired"}); err != nil {
		return nil, err
	}

	for _, record := range records {
		if err := writer.Write([]string{
			sanitizeCell(record.Line),
			sanitizeCell(record.Username),
			sanitizeCell(record.Password),
			strconv.FormatBool(record.Paired),
		}); err != nil {
			return nil, err
		}
	}

	writer.Flush()

	if err := writer.Error(); err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

// encodeText 输出人读的纯文本：头部元信息 + 等宽表格。
func encodeText(result model.Result, records []model.Record, masked bool) []byte {
	var builder strings.Builder

	builder.WriteString(constants.TOOL_NAME + " " + displayVersion() + " · COMBO 泄露检索\n")
	builder.WriteString("关键词: " + result.Keyword + "\n")
	builder.WriteString("数据源: " + result.Source + "\n")
	builder.WriteString("生成时间: " + time.Now().UTC().Format(time.RFC3339) + "\n")

	if result.Total >= 0 {
		label := "数据源命中"
		if result.SourceKind == "local" {
			label = "命中行数"
		}

		builder.WriteString(fmt.Sprintf("%s: %d 条\n", label, result.Total))
	}

	builder.WriteString(fmt.Sprintf("本次返回: %d 条\n", len(records)))

	if masked {
		builder.WriteString("口令: 已遮蔽（--mask）\n")
	}

	builder.WriteString("\n")

	rows := make([][]string, 0, len(records))

	for _, record := range records {
		rows = append(rows, []string{
			leak.DisplayUsername(record),
			leak.DisplayPassword(record, false),
		})
	}

	builder.WriteString(renderPlainTable([]string{"账号", "口令"}, rows))
	builder.WriteString("\n")

	return []byte(builder.String())
}

// renderPlainTable 渲染无颜色的等宽表格（数据完整，不做省略）。
//
// 与终端表格分开实现：终端表格会按宽度截断长口令，落盘文件不能
// 悄悄丢数据；这里只按各列自然宽度对齐。
func renderPlainTable(headers []string, rows [][]string) string {
	widths := make([]int, len(headers))

	for index, header := range headers {
		widths[index] = utilities.Width(header)
	}

	for _, row := range rows {
		for index := range headers {
			if index >= len(row) {
				continue
			}

			if width := utilities.Width(row[index]); width > widths[index] {
				widths[index] = width
			}
		}
	}

	var builder strings.Builder

	builder.WriteString(plainRow(headers, widths))
	builder.WriteString("\n")

	separators := make([]string, len(headers))

	for index := range headers {
		separators[index] = strings.Repeat("-", widths[index])
	}

	builder.WriteString(strings.Join(separators, "  "))
	builder.WriteString("\n")

	for _, row := range rows {
		builder.WriteString(plainRow(row, widths))
		builder.WriteString("\n")
	}

	return strings.TrimRight(builder.String(), "\n")
}

// plainRow 按宽度补齐一行，列间两格间隔。
func plainRow(cells []string, widths []int) string {
	parts := make([]string, 0, len(cells))

	for index, cell := range cells {
		width := 0
		if index < len(widths) {
			width = widths[index]
		}

		parts = append(parts, cell+strings.Repeat(" ", width-utilities.Width(cell)))
	}

	return strings.TrimRight(strings.Join(parts, "  "), " ")
}

// sanitizeCell 把会破坏单行表格的字符转义成可见形式。
func sanitizeCell(value string) string {
	value = strings.ReplaceAll(value, "\r", "")
	value = strings.ReplaceAll(value, "\n", "\\n")
	value = strings.ReplaceAll(value, "\t", " ")

	return value
}

// writeResultFile 原子写入结果文件。
func writeResultFile(result model.Result, options searchOptions, plan outputPlan) error {
	payload, err := encodeResult(result, options, plan.Format)
	if err != nil {
		return err
	}

	if err := storage.WriteFileAtomic(plan.Path, payload, constants.FILE_PERMISSION); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", plan.Path, err)
	}

	return nil
}

// emitMachine 把机器可读结果写到 stdout。
func emitMachine(result model.Result, options searchOptions, plan outputPlan) error {
	payload, err := encodeResult(result, options, plan.Format)
	if err != nil {
		return err
	}

	utilities.WriteData(string(payload))

	return nil
}

// notify 输出「已保存」一类提示：静默模式走 stderr，保证 stdout 干净。
func notify(format string, args ...any) {
	message := fmt.Sprintf(format, args...)

	if utilities.Quiet() {
		fmt.Fprintf(os.Stderr, "[+] %s\n", message)

		return
	}

	utilities.Success("%s", message)
}

// MachineOutputRequested 判断原始参数是否要求机器可读输出。
//
// app.Run 与各子命令都要用：前者跳过 banner（否则 JSON 前面多出五颜六色
// 的字标），后者在解析失败时也能决定错误走 stdout 还是 stderr。
// 这里只做「是否」判断，不解析具体格式：宁可少打 banner，也不能污染 JSON。
func MachineOutputRequested(arguments []string) bool {
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]

		switch {
		case argument == "--json" || argument == "-json":
			return true

		case argument == "--format" || argument == "-format":
			if index+1 < len(arguments) && isMachineFormat(arguments[index+1]) {
				return true
			}

			index++

		case strings.HasPrefix(argument, "--format="):
			if isMachineFormat(strings.TrimPrefix(argument, "--format=")) {
				return true
			}

		case strings.HasPrefix(argument, "-format="):
			if isMachineFormat(strings.TrimPrefix(argument, "-format=")) {
				return true
			}
		}
	}

	return false
}

// isMachineFormat 判断格式是否面向脚本。
//
// table 是唯一允许与步骤日志共存的格式；txt 虽然是「纯文本表格」，
// 但它存在的意义就是被管道消费，因此同样要求 stdout 干净。
func isMachineFormat(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "json", "csv", "txt":
		return true
	default:
		return false
	}
}
