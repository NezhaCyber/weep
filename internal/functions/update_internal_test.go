package functions

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/utilities"
)

func TestAssetNameFor(t *testing.T) {
	cases := []struct {
		goos   string
		goarch string
		want   string
	}{
		{"darwin", "arm64", "weep_0.1.0_darwin_arm64.tar.gz"},
		{"linux", "amd64", "weep_0.1.0_linux_amd64.tar.gz"},
		{"windows", "amd64", "weep_0.1.0_windows_amd64.zip"},
		{"android", "arm64", "weep_0.1.0_android_arm64.tar.gz"},
		// GOARCH=arm 在发布侧统一打成 armv7。
		{"linux", "arm", "weep_0.1.0_linux_armv7.tar.gz"},
	}

	for _, testCase := range cases {
		if got := assetNameFor(testCase.goos, testCase.goarch, "0.1.0"); got != testCase.want {
			t.Errorf("assetNameFor(%s/%s) = %q，期望 %q", testCase.goos, testCase.goarch, got, testCase.want)
		}
	}
}

func TestFindAsset(t *testing.T) {
	info := &release{
		TagName: "v0.1.0",
		Assets: []releaseAsset{
			{Name: "weep_0.1.0_checksums.txt", URL: "https://example.com/checksums"},
			{Name: "weep_0.1.0_linux_amd64.tar.gz", URL: "https://example.com/linux"},
			{Name: "weep_0.1.0_darwin_arm64.tar.gz", URL: "https://example.com/darwin"},
		},
	}

	if asset, ok := findAsset(info, "weep_0.1.0_linux_amd64.tar.gz"); !ok || asset.URL != "https://example.com/linux" {
		t.Errorf("精确查找失败: %+v %v", asset, ok)
	}

	if asset, ok := findAssetByPlatform(info, "darwin", "arm64"); !ok || !strings.Contains(asset.Name, "darwin") {
		t.Errorf("平台匹配失败: %+v %v", asset, ok)
	}

	if asset, ok := findAssetByPlatform(info, "windows", "amd64"); ok {
		t.Errorf("不应匹配到 windows 资产: %+v", asset)
	}

	if checksums, ok := findChecksumsAsset(info); !ok || !strings.Contains(checksums.Name, "checksums") {
		t.Errorf("checksums 查找失败: %+v %v", checksums, ok)
	}
}

func TestFindChecksumsAssetAcceptsBothPrefixes(t *testing.T) {
	for _, name := range []string{
		"weep_0.1.0_checksums.txt",
		"weep_v0.1.0_checksums.txt",
	} {
		info := &release{TagName: "v0.1.0", Assets: []releaseAsset{{Name: name, URL: "https://example.com/c"}}}

		if _, ok := findChecksumsAsset(info); !ok {
			t.Errorf("应识别校验文件 %q", name)
		}
	}
}

func TestVerifyChecksum(t *testing.T) {
	payload := []byte("hello weep")

	sum := sha256.Sum256(payload)
	goodHash := hex.EncodeToString(sum[:])

	checksums := fmt.Sprintf("%s  weep_0.1.0_linux_amd64.tar.gz\n", goodHash)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/checksums" {
			writer.WriteHeader(http.StatusNotFound)

			return
		}

		_, _ = writer.Write([]byte(checksums))
	}))
	defer server.Close()

	archive := filepath.Join(t.TempDir(), "asset.tar.gz")
	if err := os.WriteFile(archive, payload, 0o600); err != nil {
		t.Fatalf("写 fixture 失败: %v", err)
	}

	info := &release{
		TagName: "v0.1.0",
		Assets:  []releaseAsset{{Name: "weep_0.1.0_checksums.txt", URL: server.URL + "/checksums"}},
	}

	// 校验通过。
	if _, err := utilities.CaptureOutput(func() error {
		return verifyChecksum(info, "weep_0.1.0_linux_amd64.tar.gz", archive)
	}); err != nil {
		t.Fatalf("校验通过场景失败: %v", err)
	}

	// 校验文件里换成错误摘要：必须拒绝。
	checksums = "deadbeef  weep_0.1.0_linux_amd64.tar.gz\n"

	if _, err := utilities.CaptureOutput(func() error {
		return verifyChecksum(info, "weep_0.1.0_linux_amd64.tar.gz", archive)
	}); err == nil {
		t.Fatal("sha256 不匹配时应报错")
	}
}

func TestParseUpdateOptions(t *testing.T) {
	options, done, err := parseUpdateOptions([]string{"--check", "--json"})
	if err != nil || done {
		t.Fatalf("解析失败: done=%v err=%v", done, err)
	}

	if !options.CheckOnly || !options.JSON {
		t.Errorf("选项未生效: %+v", options)
	}

	options, _, err = parseUpdateOptions([]string{"--version", "v0.2.0", "--via-go", "--force"})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	if options.TargetVersion != "v0.2.0" || !options.ViaGo || !options.Force {
		t.Errorf("选项未生效: %+v", options)
	}

	if _, _, err := parseUpdateOptions([]string{"extra"}); err == nil {
		t.Error("多余位置参数应报错")
	}
}

func TestGoInstallSpec(t *testing.T) {
	if got := goInstallSpec(""); got != constants.MODULE_PATH+"@latest" {
		t.Errorf("默认 spec = %q", got)
	}

	if got := goInstallSpec("v0.2.0"); got != constants.MODULE_PATH+"@v0.2.0" {
		t.Errorf("指定版本 spec = %q", got)
	}

	if got := goInstallSpec("0.2.0"); got != constants.MODULE_PATH+"@v0.2.0" {
		t.Errorf("无 v 前缀 spec = %q", got)
	}
}

func TestIsBinaryEntry(t *testing.T) {
	cases := map[string]bool{
		"weep":                     true,
		"dist/weep":                true,
		"weep.exe":                 true,
		"weep_0.1.0_checksums.txt": false,
		"README.md":                false,
		"metadata.json":            false,
		"something-else":           false,
	}

	for name, want := range cases {
		if got := isBinaryEntry(name); got != want {
			t.Errorf("isBinaryEntry(%q) = %v，期望 %v", name, got, want)
		}
	}
}
