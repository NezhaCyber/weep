package version

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		input string
		want  [3]int
		ok    bool
	}{
		{"v0.1.0", [3]int{0, 1, 0}, true},
		{"0.1.2", [3]int{0, 1, 2}, true},
		{"v1.10.3-dirty", [3]int{1, 10, 3}, true},
		{"v0.1.0-3-g1a2b3c4", [3]int{0, 1, 0}, true},
		{"v0.1.1-0.20261204120000-abcdef", [3]int{0, 1, 1}, true},
		{"1.2", [3]int{0, 0, 0}, false},
		{"dev", [3]int{0, 0, 0}, false},
		{"", [3]int{0, 0, 0}, false},
	}

	for _, testCase := range cases {
		major, minor, patch, ok := Parse(testCase.input)

		if ok != testCase.ok {
			t.Errorf("Parse(%q) ok = %v，期望 %v", testCase.input, ok, testCase.ok)

			continue
		}

		if !ok {
			continue
		}

		if [3]int{major, minor, patch} != testCase.want {
			t.Errorf("Parse(%q) = %d.%d.%d，期望 %v", testCase.input, major, minor, patch, testCase.want)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		left  string
		right string
		want  int
	}{
		{"v0.2.0", "v0.1.9", 1},
		{"v0.1.0", "v0.1.0", 0},
		{"v0.1.0", "v0.2.0", -1},
		{"dev", "v0.0.1", -1},
		{"dev", "dev", 0},
		{"v1.0.0", "1.0.0", 0},
	}

	for _, testCase := range cases {
		if got := Compare(testCase.left, testCase.right); got != testCase.want {
			t.Errorf("Compare(%q, %q) = %d，期望 %d", testCase.left, testCase.right, got, testCase.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"v0.1.0":                   "v0.1.0",
		"0.1.2":                    "v0.1.2",
		"v1.2.3-dirty":             "v1.2.3",
		"v0.1.1-0.20261204-abcdef": "v0.1.1",
		"":                         "dev",
		"dev":                      "dev",
		"unexpected":               "unexpected",
	}

	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Errorf("Normalize(%q) = %q，期望 %q", input, got, want)
		}
	}
}

func TestBuildMetadataHelpers(t *testing.T) {
	if !IsDev("") || !IsDev("dev") || !IsDev("(devel)") || !IsDev("nonsense") {
		t.Error("开发构建判定不完整")
	}

	if IsDev("v0.1.0") {
		t.Error("v0.1.0 不应判为开发构建")
	}

	if !IsPseudo("v0.1.1-0.20261204120000-abcdef") || IsPseudo("v0.1.0") {
		t.Error("伪版本判定错误")
	}

	if !IsDirty("v0.1.0-3-gabc-dirty") || IsDirty("v0.1.0") {
		t.Error("脏工作区判定错误")
	}
}
