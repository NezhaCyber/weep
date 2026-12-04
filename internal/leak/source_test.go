package leak

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, name string, content []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("写入 fixture 失败: %v", err)
	}

	return path
}

func compress(t *testing.T, content []byte) []byte {
	t.Helper()

	var buffer bytes.Buffer

	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(content); err != nil {
		t.Fatalf("gzip 写入失败: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("gzip 关闭失败: %v", err)
	}

	return buffer.Bytes()
}

func collectAll(t *testing.T, source *Source) ([]string, ScanStats) {
	t.Helper()

	lines := make([]string, 0, 8)

	stats, err := source.ScanLines(func(line string) bool {
		lines = append(lines, line)

		return true
	})
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}

	return lines, stats
}

func TestScanText(t *testing.T) {
	path := writeFixture(t, "combo.txt", []byte("\ufeffalice@example.com:1\r\nbob@example.com:2\nplain\n"))

	source, err := OpenSource(path)
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	defer func() { _ = source.Close() }()

	if source.Format != FormatText || source.Compressed {
		t.Errorf("格式识别错误: %+v", source)
	}

	lines, stats := collectAll(t, source)

	if len(lines) != 3 || stats.Lines != 3 {
		t.Fatalf("行数错误: lines=%v stats=%+v", lines, stats)
	}

	if lines[0] != "alice@example.com:1" {
		t.Errorf("BOM/CRLF 未清理: %q", lines[0])
	}

	if lines[2] != "plain" {
		t.Errorf("最后一行错误: %q", lines[2])
	}
}

func TestScanTextEarlyStop(t *testing.T) {
	path := writeFixture(t, "combo.txt", []byte("a:1\nb:2\nc:3\nd:4\n"))

	source, err := OpenSource(path)
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	defer func() { _ = source.Close() }()

	count := 0

	stats, err := source.ScanLines(func(line string) bool {
		count++

		return count < 2
	})
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}

	if count != 2 || !stats.Stopped {
		t.Errorf("提前停止失败: count=%d stats=%+v", count, stats)
	}
}

func TestScanLongLine(t *testing.T) {
	// 100KB 单行：bufio.Scanner 的 64KB 上限会在这里失败，
	// 本实现用 bufio.Reader 读整行，必须能扫完。
	longLine := strings.Repeat("x", 100_000)
	path := writeFixture(t, "long.txt", []byte("short\n"+longLine+"\n"))

	source, err := OpenSource(path)
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	defer func() { _ = source.Close() }()

	lines, stats := collectAll(t, source)

	if len(lines) != 2 || len(lines[1]) != 100_000 {
		t.Fatalf("长行读取失败: 行数=%d 长度=%d", len(lines), len(lines[1]))
	}

	if stats.LongestLine != 100_000 {
		t.Errorf("LongestLine = %d，期望 100000", stats.LongestLine)
	}
}

func TestScanGzipByMagic(t *testing.T) {
	// 故意用 .txt 扩展名：扩展名不可信，必须按魔数识别。
	path := writeFixture(t, "combo.txt", compress(t, []byte("a@x.com:1\nb@x.com:2\n")))

	source, err := OpenSource(path)
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	defer func() { _ = source.Close() }()

	if !source.Compressed {
		t.Fatal("gzip 未被识别")
	}

	lines, _ := collectAll(t, source)
	if len(lines) != 2 || lines[1] != "b@x.com:2" {
		t.Errorf("gzip 内容错误: %v", lines)
	}
}

func TestScanJSONObject(t *testing.T) {
	path := writeFixture(t, "combo.json", []byte(`{"count": 3, "lines": ["a@x.com:1", "b@x.com:2", "bare"]}`))

	source, err := OpenSource(path)
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	defer func() { _ = source.Close() }()

	if source.Format != FormatJSON {
		t.Errorf("JSON 未识别: %+v", source)
	}

	lines, _ := collectAll(t, source)
	if len(lines) != 3 || lines[0] != "a@x.com:1" || lines[2] != "bare" {
		t.Errorf("JSON 解析错误: %v", lines)
	}
}

func TestScanJSONArray(t *testing.T) {
	path := writeFixture(t, "combo.json", []byte(`["a@x.com:1", "b@x.com:2"]`))

	source, err := OpenSource(path)
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	defer func() { _ = source.Close() }()

	lines, _ := collectAll(t, source)
	if len(lines) != 2 {
		t.Errorf("裸数组解析错误: %v", lines)
	}
}

func TestScanJSONGzip(t *testing.T) {
	// .json.gz：压缩与格式叠加，两个判断都不能丢。
	path := writeFixture(t, "combo.json.gz", compress(t, []byte(`{"lines": ["a@x.com:1"]}`)))

	source, err := OpenSource(path)
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	defer func() { _ = source.Close() }()

	if source.Format != FormatJSON || !source.Compressed {
		t.Fatalf("json.gz 识别错误: format=%s compressed=%v", source.Format, source.Compressed)
	}

	lines, _ := collectAll(t, source)
	if len(lines) != 1 || lines[0] != "a@x.com:1" {
		t.Errorf("json.gz 解析错误: %v", lines)
	}
}

func TestScanJSONRejectsUnknownShape(t *testing.T) {
	cases := map[string]string{
		"no-lines.json": `{"count": 1}`,
		"object.json":   `{"lines": {"a": 1}}`,
		"number.json":   `42`,
		"bad-type.json": `{"lines": [1, 2]}`,
	}

	for name, content := range cases {
		path := writeFixture(t, name, []byte(content))

		source, err := OpenSource(path)
		if err != nil {
			t.Fatalf("%s 打开失败: %v", name, err)
		}

		_, scanErr := source.ScanLines(func(string) bool { return true })

		_ = source.Close()

		if scanErr == nil {
			t.Errorf("%s 应报错但成功了", name)
		}
	}
}

func TestOpenSourceErrors(t *testing.T) {
	if _, err := OpenSource(filepath.Join(t.TempDir(), "missing.txt")); err == nil {
		t.Error("不存在的文件应报错")
	}

	directory := t.TempDir()
	if _, err := OpenSource(directory); err == nil {
		t.Error("目录应报错")
	}
}
