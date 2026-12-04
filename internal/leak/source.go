package leak

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// 本地数据源读取。
//
// 三个必须支持的现实形态：
//   - 纯文本 COMBO dump（`账号:口令`），动辄几个 GB；
//   - 纯口令字典（每行一个口令），LeakSearch 原版就支持这种用法；
//   - JSON（ProxyNova 接口的落盘形态 `{"lines":[...]}`，或裸数组）。
//
// 全部按行流式读取：不把文件读进内存，也不依赖 bufio.Scanner 的
// 64KB 单行上限——脏数据里出现一行几百 KB 的口令并不罕见，
// Scanner 遇到会直接 ErrTooLong，把整个检索打断。
//
// gzip 按魔数判断而不是扩展名：dump 被改名成 .txt 的情况太常见。

// Format 是本地数据源的解析格式。
type Format string

const (
	FormatText Format = "text"
	FormatJSON Format = "json"
)

// ScanStats 是一次扫描的计数。
type ScanStats struct {
	// Lines 是回调实际收到的行数（含空行）。
	Lines int
	// Bytes 是读取的字节数（gzip 时为解压后的字节数）。
	Bytes int64
	// LongestLine 是最长一行的字节数，用于提示异常数据。
	LongestLine int
	// Stopped 表示调用方主动提前结束（命中数已够）。
	Stopped bool
}

// Source 是一个打开的本地数据源。
type Source struct {
	Path       string
	Size       int64
	Format     Format
	Compressed bool

	file   *os.File
	gzip   *gzip.Reader
	reader *bufio.Reader
}

// OpenSource 打开本地数据源，自动识别 gzip 与 JSON。
func OpenSource(path string) (*Source, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("本地数据库不存在: %s", path)
		}

		return nil, fmt.Errorf("无法读取本地数据库: %w", err)
	}

	if info.IsDir() {
		return nil, fmt.Errorf("目标是目录而不是文件: %s", path)
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}

	source := &Source{
		Path:   path,
		Size:   info.Size(),
		Format: FormatText,
		file:   file,
		reader: bufio.NewReaderSize(file, 256*1024),
	}

	// 压缩与格式是两件事，可以叠加：dump 常见命名是 .json.gz，
	// 只看 filepath.Ext 会把它当成文本。
	lowered := strings.ToLower(path)

	if strings.HasSuffix(lowered, ".json") ||
		strings.HasSuffix(lowered, ".json.gz") ||
		strings.HasSuffix(lowered, ".json.gzip") {
		source.Format = FormatJSON
	}

	// gzip 魔数：1f 8b。放在 JSON 判断之后：.json.gz 这种命名很常见，
	// 压缩与格式是两件事，可以叠加。
	magic, peekErr := source.reader.Peek(2)
	if peekErr == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		compressed, gzipErr := gzip.NewReader(source.reader)
		if gzipErr != nil {
			_ = file.Close()

			return nil, fmt.Errorf("gzip 解压失败: %w", gzipErr)
		}

		source.gzip = compressed
		source.Compressed = true
		source.reader = bufio.NewReaderSize(compressed, 256*1024)
	}

	return source, nil
}

// Close 关闭底层文件与解压器。
func (s *Source) Close() error {
	var firstError error

	if s.gzip != nil {
		if err := s.gzip.Close(); err != nil {
			firstError = err
		}
	}

	if s.file != nil {
		if err := s.file.Close(); err != nil && firstError == nil {
			firstError = err
		}
	}

	return firstError
}

// ScanLines 逐行回调；fn 返回 false 时提前结束（不视为错误）。
func (s *Source) ScanLines(fn func(line string) bool) (ScanStats, error) {
	if s.Format == FormatJSON {
		return s.scanJSON(fn)
	}

	return s.scanText(fn)
}

// scanText 按行读取纯文本。
func (s *Source) scanText(fn func(line string) bool) (ScanStats, error) {
	stats := ScanStats{}

	for {
		line, err := s.reader.ReadString('\n')

		if len(line) > 0 {
			stats.Lines++

			// Bytes 统计的是解压后内容：gzip 场景下「扫了多少数据」
			// 比「文件占多少字节」更能解释耗时。
			stats.Bytes += int64(len(line))

			cleaned := strings.TrimRight(line, "\r\n")
			cleaned = strings.TrimPrefix(cleaned, "\ufeff")

			// 最长行按去除行尾符后的内容计算：带换行的长度会让
			// 「100000 字节的一行」显示成 100001。
			if len(cleaned) > stats.LongestLine {
				stats.LongestLine = len(cleaned)
			}

			if !fn(cleaned) {
				stats.Stopped = true

				return stats, nil
			}
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				return stats, nil
			}

			return stats, fmt.Errorf("读取第 %d 行失败: %w", stats.Lines+1, err)
		}
	}
}

// scanJSON 流式读取 JSON：支持 {"lines":[...]} 与裸数组两种形态。
//
// 用 Decoder 而不是 json.Unmarshal：一个 300MB 的 JSON dump 全部
// 反序列化会占用等量的内存，而流式解码只需要当前这一行。
func (s *Source) scanJSON(fn func(line string) bool) (ScanStats, error) {
	stats := ScanStats{}

	decoder := json.NewDecoder(s.reader)

	token, err := decoder.Token()
	if err != nil {
		return stats, fmt.Errorf("解析 JSON 失败: %w", err)
	}

	delimiter, ok := token.(json.Delim)
	if !ok {
		return stats, errors.New(`JSON 结构不支持：需要 {"lines": [...]} 或 ["..."]`)
	}

	switch delimiter {
	case '{':
		err = s.scanJSONObject(decoder, fn, &stats)
	case '[':
		err = s.scanJSONArray(decoder, fn, &stats)
	default:
		err = errors.New(`JSON 结构不支持：需要 {"lines": [...]} 或 ["..."]`)
	}

	stats.Bytes = s.Size

	return stats, err
}

// scanJSONObject 遍历对象，遇到 lines 字段时流式消费其数组。
func (s *Source) scanJSONObject(decoder *json.Decoder, fn func(line string) bool, stats *ScanStats) error {
	foundLines := false

	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("解析 JSON 键失败: %w", err)
		}

		key, _ := keyToken.(string)

		if !strings.EqualFold(key, "lines") {
			var skipped json.RawMessage
			if err := decoder.Decode(&skipped); err != nil {
				return fmt.Errorf("跳过字段 %q 失败: %w", key, err)
			}

			continue
		}

		foundLines = true

		open, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("解析 lines 字段失败: %w", err)
		}

		if delim, ok := open.(json.Delim); !ok || delim != '[' {
			return errors.New(`JSON 字段 lines 不是数组：需要 {"lines": [...]}`)
		}

		for decoder.More() {
			line, err := decodeJSONLine(decoder)
			if err != nil {
				return err
			}

			if !deliverLine(line, fn, stats) {
				return nil
			}
		}

		// 消费数组的 ']'，保持 Decoder 处于合法位置。
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("解析 lines 数组结尾失败: %w", err)
		}
	}

	if !foundLines {
		return errors.New(`JSON 里没有 lines 字段：需要 {"lines": [...]}`)
	}

	return nil
}

// scanJSONArray 遍历裸数组。
func (s *Source) scanJSONArray(decoder *json.Decoder, fn func(line string) bool, stats *ScanStats) error {
	for decoder.More() {
		line, err := decodeJSONLine(decoder)
		if err != nil {
			return err
		}

		if !deliverLine(line, fn, stats) {
			return nil
		}
	}

	return nil
}

// decodeJSONLine 读取一个字符串元素；其它类型给出可操作的报错。
func decodeJSONLine(decoder *json.Decoder) (string, error) {
	var value json.RawMessage
	if err := decoder.Decode(&value); err != nil {
		return "", fmt.Errorf("解析 JSON 行失败: %w", err)
	}

	var line string
	if err := json.Unmarshal(value, &line); err != nil {
		return "", fmt.Errorf("lines 元素必须是字符串，实际是: %s", truncateForError(string(value)))
	}

	return line, nil
}

// deliverLine 统计并回调；返回 false 表示调用方要求停止。
func deliverLine(line string, fn func(line string) bool, stats *ScanStats) bool {
	stats.Lines++
	stats.Bytes += int64(len(line))

	if len(line) > stats.LongestLine {
		stats.LongestLine = len(line)
	}

	if !fn(line) {
		stats.Stopped = true

		return false
	}

	return true
}

// truncateForError 截断超长的错误上下文，避免一行脏数据刷满终端。
func truncateForError(value string) string {
	const limit = 80

	if len(value) <= limit {
		return value
	}

	return value[:limit] + "…"
}
