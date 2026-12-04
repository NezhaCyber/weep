package leak

import (
	"testing"

	"github.com/NezhaCyber/weep/internal/model"
)

func TestParseLine(t *testing.T) {
	cases := []struct {
		input    string
		username string
		password string
		paired   bool
	}{
		{"alice@example.com:pass123", "alice@example.com", "pass123", true},
		// 口令里出现冒号：只按第一个冒号切，口令保持完整。
		{"admin:pa:ss:word", "admin", "pa:ss:word", true},
		// 没有冒号：整行就是口令（纯口令字典）。
		{"plainpassword", "", "plainpassword", false},
		{"alice@example.com:", "alice@example.com", "", true},
		{":secret", "", "secret", true},
		// 行尾 CRLF 与 BOM 由解析层清掉。
		{"bob@example.org:hunter2\r\n", "bob@example.org", "hunter2", true},
		{"\ufeffcarol@example.com:qwerty", "carol@example.com", "qwerty", true},
	}

	for _, testCase := range cases {
		record := ParseLine(testCase.input)

		if record.Username != testCase.username || record.Password != testCase.password || record.Paired != testCase.paired {
			t.Errorf("ParseLine(%q) = (%q, %q, %v)，期望 (%q, %q, %v)",
				testCase.input, record.Username, record.Password, record.Paired,
				testCase.username, testCase.password, testCase.paired)
		}
	}
}

func TestMaskSecret(t *testing.T) {
	cases := map[string]string{
		"":       "",
		"a":      "*",
		"ab":     "**",
		"secret": "s*****",
		"口令abc":  "口****",
	}

	for input, want := range cases {
		if got := MaskSecret(input); got != want {
			t.Errorf("MaskSecret(%q) = %q，期望 %q", input, got, want)
		}
	}
}

func TestMaskRecordMasksLineToo(t *testing.T) {
	record := ParseLine("alice@example.com:pass123")
	masked := MaskRecord(record)

	if masked.Password == "pass123" || masked.Line == record.Line {
		t.Fatalf("遮蔽后仍含明文: %+v", masked)
	}

	expected := "alice@example.com:" + MaskSecret("pass123")
	if masked.Line != expected {
		t.Errorf("MaskRecord line = %q，期望 %q", masked.Line, expected)
	}

	// 裸口令同样要遮蔽。
	bare := MaskRecord(ParseLine("plainpassword"))
	if bare.Line != MaskSecret("plainpassword") {
		t.Errorf("裸口令遮蔽错误: %q", bare.Line)
	}
}

func TestDedupe(t *testing.T) {
	records := []model.Record{
		ParseLine("a@example.com:1"),
		ParseLine("b@example.com:2"),
		ParseLine("a@example.com:1"),
		ParseLine("c@example.com:3"),
	}

	unique, duplicates := Dedupe(records)

	if duplicates != 1 {
		t.Errorf("重复数 = %d，期望 1", duplicates)
	}

	if len(unique) != 3 {
		t.Fatalf("去重后 = %d 条，期望 3", len(unique))
	}

	// 保序：第一条 a 仍在最前。
	if unique[0].Username != "a@example.com" || unique[2].Username != "c@example.com" {
		t.Errorf("去重未保持原始顺序: %+v", unique)
	}
}

func TestDomainAndDisplay(t *testing.T) {
	paired := ParseLine("alice@Example.COM:pass")
	if got := Domain(paired); got != "example.com" {
		t.Errorf("Domain = %q，期望 example.com", got)
	}

	bare := ParseLine("justapassword")
	if got := Domain(bare); got != "" {
		t.Errorf("裸口令不应有域名: %q", got)
	}

	if got := DisplayUsername(bare); got != Placeholder {
		t.Errorf("裸口令账号列 = %q，期望占位符", got)
	}

	if got := DisplayPassword(bare, false); got != "justapassword" {
		t.Errorf("裸口令展示错误: %q", got)
	}

	if got := DisplayPassword(paired, true); got != "p***" {
		t.Errorf("遮蔽展示错误: %q", got)
	}

	if got := DisplayPassword(ParseLine("a:"), false); got != Placeholder {
		t.Errorf("空口令应显示占位符，得到 %q", got)
	}
}
