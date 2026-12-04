package leak

import "testing"

func TestMatches(t *testing.T) {
	line := "Alice@Example.COM:PassWord"

	cases := []struct {
		keyword       string
		caseSensitive bool
		want          bool
	}{
		{"example.com", false, true},
		{"EXAMPLE.COM", false, true},
		{"EXAMPLE.COM", true, false},
		{"Example.COM", true, true},
		{"password", false, true},
		{"alice:pass", false, false},
		{"", false, false},
		{"   ", false, false},
	}

	for _, testCase := range cases {
		if got := Matches(line, testCase.keyword, testCase.caseSensitive); got != testCase.want {
			t.Errorf("Matches(%q, caseSensitive=%v) = %v，期望 %v",
				testCase.keyword, testCase.caseSensitive, got, testCase.want)
		}
	}
}

func TestValidateRemoteKeyword(t *testing.T) {
	if err := ValidateRemoteKeyword("abc"); err == nil {
		t.Error("3 字符关键词应被拒绝")
	}

	if err := ValidateRemoteKeyword("   "); err == nil {
		t.Error("空关键词应被拒绝")
	}

	if err := ValidateRemoteKeyword("abcd"); err != nil {
		t.Errorf("4 字符关键词应通过: %v", err)
	}

	// 长度按 rune 计算：四个汉字是 12 字节但只有 4 个字符。
	if err := ValidateRemoteKeyword("测试关键词"); err != nil {
		t.Errorf("多字节关键词应按字符数通过: %v", err)
	}
}
