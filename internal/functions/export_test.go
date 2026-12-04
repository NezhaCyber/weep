package functions

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/NezhaCyber/weep/internal/leak"
	"github.com/NezhaCyber/weep/internal/model"
)

func sampleResult() model.Result {
	return model.Result{
		Keyword:    "acme.com",
		Source:     "ProxyNova · https://api.proxynova.com/comb",
		SourceKind: model.SourceRemote,
		Total:      10000,
		Records: []model.Record{
			leak.ParseLine("alice@acme.com:secret1"),
			leak.ParseLine("bob@acme.com:sec:ret2"),
		},
	}
}

func TestResolveOutputPlan(t *testing.T) {
	cases := []struct {
		name    string
		options searchOptions
		format  string
		path    string
		wantErr bool
	}{
		{"默认表格", searchOptions{}, "table", "", false},
		{"扩展名推断 json", searchOptions{Output: "leaks.json"}, "json", "leaks.json", false},
		{"扩展名推断 csv", searchOptions{Output: "leaks.csv"}, "csv", "leaks.csv", false},
		{"未知扩展名回落 txt", searchOptions{Output: "leaks.out"}, "txt", "leaks.out", false},
		{"显式格式优先", searchOptions{Output: "leaks.txt", Format: "json"}, "json", "leaks.txt", false},
		{"表格式写到文件转为 txt", searchOptions{Output: "leaks.txt", Format: "table"}, "txt", "leaks.txt", false},
		{"非法格式", searchOptions{Format: "yaml"}, "", "", true},
	}

	for _, testCase := range cases {
		plan, err := resolveOutputPlan(testCase.options)

		if testCase.wantErr {
			if err == nil {
				t.Errorf("%s: 应报错", testCase.name)
			}

			continue
		}

		if err != nil {
			t.Errorf("%s: 意外错误 %v", testCase.name, err)

			continue
		}

		if plan.Format != testCase.format || plan.Path != testCase.path {
			t.Errorf("%s: plan = (%q, %q)，期望 (%q, %q)",
				testCase.name, plan.Format, plan.Path, testCase.format, testCase.path)
		}
	}

	if _, err := resolveOutputPlan(searchOptions{Output: t.TempDir()}); err == nil {
		t.Error("目录作为输出路径应报错")
	}
}

func TestEncodeJSON(t *testing.T) {
	result := sampleResult()

	payload, err := encodeJSON(result, recordsForExport(result.Records, false), false)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}

	var report exportReport
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatalf("JSON 不合法: %v\n%s", err, payload)
	}

	if report.Tool != "weep" || report.Keyword != "acme.com" {
		t.Errorf("元信息错误: %+v", report)
	}

	if report.Returned != 2 || report.Total != 10000 || report.Masked {
		t.Errorf("计数错误: %+v", report)
	}

	if report.Records[1].Password != "sec:ret2" {
		t.Errorf("口令含冒号未保留: %+v", report.Records[1])
	}
}

func TestEncodeJSONMasked(t *testing.T) {
	result := sampleResult()

	payload, err := encodeJSON(result, recordsForExport(result.Records, true), true)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}

	if strings.Contains(string(payload), "secret1") || strings.Contains(string(payload), "sec:ret2") {
		t.Fatalf("遮蔽后 JSON 仍含明文:\n%s", payload)
	}

	var report exportReport
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatalf("JSON 不合法: %v", err)
	}

	if !report.Masked {
		t.Error("masked 标志应为 true")
	}

	if report.Records[0].Line != "alice@acme.com:"+leak.MaskSecret("secret1") {
		t.Errorf("line 未遮蔽: %q", report.Records[0].Line)
	}
}

func TestEncodeCSV(t *testing.T) {
	records := []model.Record{
		leak.ParseLine(`alice@acme.com:pa,ss"word`),
		leak.ParseLine("barepassword"),
	}

	payload, err := encodeCSV(records)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}

	rows, err := csv.NewReader(strings.NewReader(string(payload))).ReadAll()
	if err != nil {
		t.Fatalf("CSV 不合法: %v", err)
	}

	if len(rows) != 3 {
		t.Fatalf("CSV 行数 = %d，期望 3", len(rows))
	}

	if rows[0][0] != "line" || rows[0][3] != "paired" {
		t.Errorf("表头错误: %v", rows[0])
	}

	if rows[1][2] != `pa,ss"word` {
		t.Errorf("逗号/引号未正确转义: %q", rows[1][2])
	}

	if rows[2][3] != "false" {
		t.Errorf("裸口令 paired 应为 false: %v", rows[2])
	}
}

func TestEncodeText(t *testing.T) {
	local := sampleResult()
	local.SourceKind = model.SourceLocal
	local.Source = "dumps/combo.txt"

	text := string(encodeText(local, local.Records, false))

	if strings.Contains(text, "\x1b[") {
		t.Error("落盘文本不应含 ANSI")
	}

	if !strings.Contains(text, "命中行数: 10000 条") {
		t.Errorf("本地结果应标注命中行数:\n%s", text)
	}

	if !strings.Contains(text, "alice@acme.com") || !strings.Contains(text, "sec:ret2") {
		t.Errorf("记录缺失:\n%s", text)
	}

	if !strings.Contains(text, "账号") || !strings.Contains(text, "口令") {
		t.Errorf("表头缺失:\n%s", text)
	}

	// 遮蔽时文本导出也不能留明文。
	maskedText := string(encodeText(local, recordsForExport(local.Records, true), true))

	if strings.Contains(maskedText, "secret1") || strings.Contains(maskedText, "sec:ret2") {
		t.Errorf("遮蔽文本含明文:\n%s", maskedText)
	}

	if !strings.Contains(maskedText, "已遮蔽") {
		t.Errorf("遮蔽文本缺少说明:\n%s", maskedText)
	}
}

func TestRenderPlainTable(t *testing.T) {
	text := renderPlainTable(
		[]string{"账号", "口令"},
		[][]string{
			{"a@x.com", "one"},
			{"longer@example.com", "two"},
		},
	)

	lines := strings.Split(text, "\n")
	if len(lines) != 4 {
		t.Fatalf("行数 = %d，期望 4:\n%s", len(lines), text)
	}

	if strings.Contains(text, "\x1b[") {
		t.Error("应输出纯文本")
	}

	// 列宽按最长内容对齐：第二行口令列起始位置与第一行一致。
	firstIndex := strings.Index(lines[2], "one")
	secondIndex := strings.Index(lines[3], "two")

	if firstIndex < 0 || secondIndex != firstIndex {
		t.Errorf("列未对齐:\n%s", text)
	}
}

func TestWriteResultFile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "nested", "out.json")

	result := sampleResult()
	options := searchOptions{}
	plan := outputPlan{Format: "json", Path: path}

	if err := writeResultFile(result, options, plan); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("文件不存在: %v", err)
	}

	// Windows 不暴露 POSIX 权限位（可写文件统一报 0666）。
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("权限 = %o，期望 600", info.Mode().Perm())
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var report exportReport
	if err := json.Unmarshal(content, &report); err != nil {
		t.Fatalf("文件内容不是合法 JSON: %v", err)
	}
}
