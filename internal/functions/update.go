// update.go 实现版本自检与就地升级。
//
// 发布通道是 GitHub Releases：CI 在 tag 上产出
//
//	weep_<版本>_<os>_<arch>.tar.gz / .zip
//	weep_<版本>_checksums.txt
//
// 升级流程是「下载 → 校验 → 解出二进制 → 原子替换」：
//   - 校验失败不写盘，避免半截二进制把工具变砖；
//   - 先写到目标同目录的临时文件再 rename，rename 是原子的；
//   - Windows 无法覆盖运行中的 exe，退化为写 <name>.new 并提示。
//
// 发布资产命名必须与 .github/workflows/release.yml 一致，
// 两边任何一处改名都会让 `update` 找不到包，因此写死在注释里。
package functions

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/utilities"
	"github.com/NezhaCyber/weep/internal/version"
)

// defaultReleaseAPI 是发布查询的基础地址。
//
// 可以用 WEEP_RELEASE_API 覆盖（指向镜像、代理或本地测试服务器）：
//
//	WEEP_RELEASE_API=https://ghproxy.example/repos/... weep update
//
// 路径后缀固定为 /releases/latest 或 /releases/tags/<tag>。
const defaultReleaseAPI = "https://api.github.com/repos/NezhaCyber/weep"

// releaseAPIBase 返回当前生效的发布 API 基础地址（去掉结尾斜杠）。
func releaseAPIBase() string {
	if override := strings.TrimSpace(os.Getenv(constants.ENV_RELEASE_API)); override != "" {
		return strings.TrimRight(override, "/")
	}

	return defaultReleaseAPI
}

// downloadTimeout 覆盖下载大文件的整体上限；12MB 左右的二进制在慢网下也够。
const downloadTimeout = 120 * time.Second

// releaseAsset 是发布里的单个资产。
type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// release 是发布信息里用到的字段。
type release struct {
	TagName string         `json:"tag_name"`
	HTMLURL string         `json:"html_url"`
	Name    string         `json:"name"`
	Assets  []releaseAsset `json:"assets"`
}

// updateOptions 是 update 子命令的运行参数。
type updateOptions struct {
	CheckOnly     bool
	TargetVersion string
	Force         bool
	JSON          bool
	// ViaGo 用 `go install <module>@latest` 升级，而不是下载发布包。
	ViaGo bool
}

// updateReport 是 --json 的输出结构，供脚本消费。
type updateReport struct {
	Current         string `json:"current"`
	Latest          string `json:"latest"`
	UpdateAvailable bool   `json:"update_available"`
	Asset           string `json:"asset,omitempty"`
	URL             string `json:"url,omitempty"`
	Platform        string `json:"platform"`
	Channel         string `json:"channel"`
}

// Update 是 update 子命令的实现。
func Update(arguments []string) error {
	options, done, err := parseUpdateOptions(arguments)
	if err != nil {
		return err
	}

	// 帮助已经打印过：不能再往下走，否则 `update --help` 会真的下载并替换二进制。
	if done {
		return nil
	}

	if options.JSON {
		utilities.SetQuiet(true)
		defer utilities.SetQuiet(false)
	}

	current := version.Normalize(constants.EffectiveVersion())

	// go install 安装的用户：直接用同一套工具链重装，不依赖发布资产。
	if options.ViaGo {
		return upgradeViaGo(options)
	}

	info, err := fetchRelease(options.TargetVersion)
	if err != nil {
		return fmt.Errorf("检查更新失败: %w\n提示：离线或代理环境可用 %s 指向镜像",
			err, constants.ENV_RELEASE_API)
	}

	latest := version.Normalize(info.TagName)
	available := version.Compare(latest, current) > 0

	report := updateReport{
		Current:         current,
		Latest:          latest,
		UpdateAvailable: available,
		Platform:        runtime.GOOS + "/" + runtime.GOARCH,
		Channel:         releaseAPIBase(),
		URL:             info.HTMLURL,
		Asset:           assetNameFor(runtime.GOOS, runtime.GOARCH, strings.TrimPrefix(latest, "v")),
	}

	if options.JSON {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}

		utilities.WriteData(string(encoded) + "\n")

		return nil
	}

	if !available && !options.Force {
		if options.CheckOnly {
			utilities.Success("已是最新版本 %s", current)
		} else {
			utilities.Info("当前 %s 已是可用的最新版本（%s）", current, latest)
		}

		return nil
	}

	if options.CheckOnly {
		utilities.Warn("有新版本 %s（当前 %s）", latest, current)
		utilities.Info2("升级: %s update", constants.TOOL_NAME)

		return nil
	}

	utilities.Info("正在从 %s 升级到 %s ...", current, latest)

	if err := upgrade(info, info.TagName); err != nil {
		return err
	}

	return nil
}

// parseUpdateOptions 解析 update 参数。
func parseUpdateOptions(arguments []string) (updateOptions, bool, error) {
	options := updateOptions{}

	flagSet := NewFlagSet("update")

	flagSet.BoolVar(&options.CheckOnly, "check", false, "")
	flagSet.BoolVar(&options.CheckOnly, "c", false, "")
	flagSet.StringVar(&options.TargetVersion, "version", "", "")
	flagSet.BoolVar(&options.Force, "force", false, "")
	flagSet.BoolVar(&options.JSON, "json", false, "")
	flagSet.BoolVar(&options.ViaGo, "via-go", false, "")

	flags, positional := SplitArguments(arguments, map[string]bool{"--version": true})

	done, err := ParseFlagSet(flagSet, flags, updateUsage)
	if done {
		return options, true, err
	}

	if len(positional) > 0 {
		return options, false, fmt.Errorf("多余的参数: %s\n\n%s", strings.Join(positional, " "), updateUsage)
	}

	return options, false, nil
}

// upgrade 下载并替换当前二进制。
func upgrade(info *release, tag string) error {
	name := assetNameFor(runtime.GOOS, runtime.GOARCH, strings.TrimPrefix(tag, "v"))

	asset, ok := findAsset(info, name)
	if !ok {
		asset, ok = findAssetByPlatform(info, runtime.GOOS, runtime.GOARCH)
		if !ok {
			return fmt.Errorf(
				"发布 %s 里没有当前平台（%s/%s）的资产\n可用: %s",
				version.Normalize(tag), runtime.GOOS, runtime.GOARCH, strings.Join(assetNames(info), ", "),
			)
		}
	}

	utilities.Info("下载 %s（%s）", asset.Name, formatBytes(asset.Size))

	downloaded, err := downloadAsset(asset.URL)
	if err != nil {
		return fmt.Errorf("下载失败: %w", err)
	}

	defer func() { _ = os.Remove(downloaded) }()

	if err := verifyChecksum(info, asset.Name, downloaded); err != nil {
		return fmt.Errorf("完整性校验失败，已放弃升级: %w", err)
	}

	binary, err := extractBinary(downloaded, asset.Name)
	if err != nil {
		return fmt.Errorf("解包失败: %w", err)
	}

	defer func() { _ = os.Remove(binary) }()

	return replaceExecutable(binary, version.Normalize(tag))
}

// goInstallSpec 返回 go install 的目标：默认最新，指定版本时带 v 前缀。
func goInstallSpec(targetVersion string) string {
	trimmed := strings.TrimSpace(targetVersion)
	if trimmed == "" {
		return constants.MODULE_PATH + "@latest"
	}

	return constants.MODULE_PATH + "@v" + strings.TrimPrefix(trimmed, "v")
}

// installedViaGo 判断当前二进制是否来自 go install（GOBIN / GOPATH/bin）。
//
// 只用于给出「更自然的升级方式」提示，判断错了也不影响功能：
// 退回到 `update` 反而是通用的。
func installedViaGo() bool {
	executable, err := executablePath()
	if err != nil {
		return false
	}

	gopath := strings.TrimSpace(os.Getenv("GOPATH"))

	if gopath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}

		gopath = filepath.Join(home, "go")
	}

	gobin := filepath.Join(gopath, "bin")

	return strings.HasPrefix(filepath.Clean(executable), filepath.Clean(gobin)+string(os.PathSeparator))
}

// upgradeViaGo 用 go install 升级。
func upgradeViaGo(options updateOptions) error {
	executable, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("找不到 go 命令\n提示: 改用 %s update 下载发布包", constants.TOOL_NAME)
	}

	spec := goInstallSpec(options.TargetVersion)

	utilities.Info("执行 %s install %s", executable, spec)

	command := exec.Command(executable, "install", spec)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr

	if err := command.Run(); err != nil {
		return fmt.Errorf("go install 失败: %w", err)
	}

	utilities.Success("已通过 go install 升级: %s", spec)

	return nil
}

// assetNames 返回发布里的全部资产名（用于「找不到平台包」时的提示）。
func assetNames(info *release) []string {
	names := make([]string, 0, len(info.Assets))

	for _, asset := range info.Assets {
		names = append(names, asset.Name)
	}

	return names
}

// executablePath 返回当前二进制的真实路径（解析符号链接）。
func executablePath() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}

	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return executable, nil
	}

	return resolved, nil
}

// ensureWritable 检查目标目录是否可写，提前给出可操作的报错。
func ensureWritable(directory string) error {
	probe, err := os.CreateTemp(directory, ".weep-probe-*")
	if err != nil {
		return fmt.Errorf("目标目录不可写: %s（尝试 sudo 或改用 --via-go）", directory)
	}

	probePath := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probePath)

	return nil
}

// assetNameFor 生成发布资产名，规则必须与 .github/workflows/release.yml 一致。
//
// GOARCH=arm 在 Go 里有 GOARM 区分，发布侧统一打成 armv7；
// Termux 的 GOOS 是 android，因此单独列一档。
func assetNameFor(goos string, goarch string, version string) string {
	arch := goarch
	if arch == "arm" {
		arch = "armv7"
	}

	extension := "tar.gz"
	if goos == "windows" {
		extension = "zip"
	}

	return fmt.Sprintf("%s_%s_%s_%s.%s", constants.TOOL_NAME, version, goos, arch, extension)
}

// findAsset 精确查找资产。
func findAsset(info *release, name string) (*releaseAsset, bool) {
	for index := range info.Assets {
		if strings.EqualFold(info.Assets[index].Name, name) {
			return &info.Assets[index], true
		}
	}

	return nil, false
}

// findAssetByPlatform 按「名字里同时含 OS 与架构」宽松匹配。
func findAssetByPlatform(info *release, goos string, goarch string) (*releaseAsset, bool) {
	arch := goarch
	if arch == "arm" {
		arch = "armv7"
	}

	for index := range info.Assets {
		name := strings.ToLower(info.Assets[index].Name)

		if strings.Contains(name, "_"+goos+"_") && strings.Contains(name, "_"+arch+".") {
			return &info.Assets[index], true
		}

		if strings.Contains(name, "_"+goos+"_") && strings.HasSuffix(name, "_"+arch+".tar.gz") {
			return &info.Assets[index], true
		}
	}

	return nil, false
}

// downloadAsset 把资产下载到临时文件并返回路径。
func downloadAsset(url string) (string, error) {
	client := &http.Client{Timeout: downloadTimeout}

	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}

	request.Header.Set("User-Agent", constants.TOOL_NAME)

	response, err := client.Do(request)
	if err != nil {
		return "", err
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", response.StatusCode)
	}

	temporary, err := os.CreateTemp("", constants.TOOL_NAME+"-download-*")
	if err != nil {
		return "", err
	}

	path := temporary.Name()

	if _, err := io.Copy(temporary, response.Body); err != nil {
		_ = temporary.Close()
		_ = os.Remove(path)

		return "", err
	}

	if err := temporary.Close(); err != nil {
		_ = os.Remove(path)

		return "", err
	}

	return path, nil
}

// verifyChecksum 用发布里的 checksums 文件校验下载内容。
// 没有 checksums 资产时跳过（不阻断升级，但会提示）。
func verifyChecksum(info *release, assetName string, path string) error {
	checksums, ok := findChecksumsAsset(info)
	if !ok {
		utilities.Warn("发布里没有 checksums 文件，跳过完整性校验")

		return nil
	}

	client := &http.Client{Timeout: downloadTimeout}

	response, err := client.Get(checksums.URL)
	if err != nil {
		utilities.Warn("获取校验文件失败，跳过校验: %v", err)

		return nil
	}

	defer func() { _ = response.Body.Close() }()

	content, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		utilities.Warn("读取校验文件失败，跳过校验: %v", err)

		return nil
	}

	expected := ""

	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}

		// 兼容 "hash  name" 与 "hash *name" 两种 sha256sum 输出。
		name := strings.TrimPrefix(fields[1], "*")
		if filepath.Base(name) == assetName {
			expected = strings.ToLower(fields[0])

			break
		}
	}

	if expected == "" {
		utilities.Warn("校验文件里没有 %s，跳过校验", assetName)

		return nil
	}

	actual, err := fileSHA256(path)
	if err != nil {
		return err
	}

	if actual != expected {
		return fmt.Errorf("sha256 不匹配：期望 %s，实际 %s", expected, actual)
	}

	utilities.Success("校验通过（sha256 %s…）", actual[:16])

	return nil
}

// findChecksumsAsset 找 checksums 资产；发布侧可能带或不带 v 前缀，都试一遍。
func findChecksumsAsset(info *release) (*releaseAsset, bool) {
	trimmed := strings.TrimPrefix(info.TagName, "v")
	candidates := []string{
		constants.TOOL_NAME + "_" + trimmed + "_checksums.txt",
		constants.TOOL_NAME + "_" + info.TagName + "_checksums.txt",
	}

	for _, candidate := range candidates {
		if asset, ok := findAsset(info, candidate); ok {
			return asset, true
		}
	}

	return nil, false
}

// extractBinary 从 tar.gz/zip 里解出可执行文件，返回临时路径。
func extractBinary(archive string, assetName string) (string, error) {
	if strings.HasSuffix(assetName, ".zip") {
		return extractFromZip(archive)
	}

	return extractFromTarGz(archive)
}

// extractFromTarGz 从 tar.gz 解出二进制。
func extractFromTarGz(archive string) (string, error) {
	file, err := os.Open(archive)
	if err != nil {
		return "", err
	}

	defer func() { _ = file.Close() }()

	compressed, err := gzip.NewReader(file)
	if err != nil {
		return "", err
	}

	defer func() { _ = compressed.Close() }()

	reader := tar.NewReader(compressed)

	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", err
		}

		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			continue
		}

		if !isBinaryEntry(header.Name) {
			continue
		}

		return writeTempBinary(reader)
	}

	return "", errors.New("压缩包里没有找到 weep 可执行文件")
}

// extractFromZip 从 zip 解出二进制。
func extractFromZip(archive string) (string, error) {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return "", err
	}

	defer func() { _ = reader.Close() }()

	for _, entry := range reader.File {
		if entry.FileInfo().IsDir() || !isBinaryEntry(entry.Name) {
			continue
		}

		opened, err := entry.Open()
		if err != nil {
			return "", err
		}

		path, err := writeTempBinary(opened)
		_ = opened.Close()

		return path, err
	}

	return "", errors.New("压缩包里没有找到 weep 可执行文件")
}

// isBinaryEntry 判断归档条目是否是目标二进制。
func isBinaryEntry(name string) bool {
	base := strings.ToLower(filepath.Base(name))

	switch {
	case strings.HasSuffix(base, ".txt"), strings.HasSuffix(base, ".md"),
		strings.HasSuffix(base, ".sha256"), strings.HasSuffix(base, ".json"):
		return false
	}

	return base == constants.TOOL_NAME || base == constants.TOOL_NAME+".exe"
}

// writeTempBinary 把可执行文件写到临时路径并加上执行权限。
func writeTempBinary(source io.Reader) (string, error) {
	temporary, err := os.CreateTemp("", constants.TOOL_NAME+"-binary-*")
	if err != nil {
		return "", err
	}

	path := temporary.Name()

	if _, err := io.Copy(temporary, source); err != nil {
		_ = temporary.Close()
		_ = os.Remove(path)

		return "", err
	}

	if err := temporary.Chmod(0o755); err != nil {
		_ = temporary.Close()
		_ = os.Remove(path)

		return "", err
	}

	if err := temporary.Close(); err != nil {
		_ = os.Remove(path)

		return "", err
	}

	return path, nil
}

// replaceExecutable 原子替换当前二进制。
//
// 两步策略：
//  1. 直接 rename（临时文件与目标同文件系统时最快）；
//  2. rename 跨设备失败（EXDEV）时，先把新二进制复制到目标目录再 rename，
//     保证「替换」这一步仍然是原子的。
func replaceExecutable(newBinary string, version string) error {
	target, err := executablePath()
	if err != nil {
		return fmt.Errorf("定位当前二进制失败: %w", err)
	}

	if runtime.GOOS == "windows" {
		replacement := target + ".new"

		if err := copyFile(newBinary, replacement); err != nil {
			return fmt.Errorf("写入新版本失败: %w", err)
		}

		utilities.Success("新版本 %s 已下载到 %s", version, replacement)
		utilities.Warn("Windows 无法替换运行中的程序，请关闭当前进程后手动改名")

		return nil
	}

	directory := filepath.Dir(target)

	if err := ensureWritable(directory); err != nil {
		return err
	}

	if err := os.Rename(newBinary, target); err == nil {
		utilities.Success("已升级到 %s（%s）", version, target)

		return nil
	}

	temporary, err := os.CreateTemp(directory, "."+filepath.Base(target)+".new-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}

	temporaryPath := temporary.Name()

	defer func() { _ = os.Remove(temporaryPath) }()

	source, err := os.Open(newBinary)
	if err != nil {
		_ = temporary.Close()

		return err
	}

	if _, err := io.Copy(temporary, source); err != nil {
		_ = source.Close()
		_ = temporary.Close()

		return err
	}

	_ = source.Close()

	if err := temporary.Chmod(0o755); err != nil {
		_ = temporary.Close()

		return err
	}

	if err := temporary.Close(); err != nil {
		return err
	}

	if err := os.Rename(temporaryPath, target); err != nil {
		return fmt.Errorf("替换 %s 失败: %w", target, err)
	}

	utilities.Success("已升级到 %s（%s）", version, target)

	return nil
}

// copyFile 复制文件并保留执行权限。
func copyFile(source string, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}

	defer func() { _ = input.Close() }()

	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}

	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()

		return err
	}

	return output.Close()
}

// fileSHA256 计算文件摘要。
func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}

	defer func() { _ = file.Close() }()

	hasher := sha256.New()

	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// fetchRelease 查询发布信息；tag 为空时取 latest。
func fetchRelease(tag string) (*release, error) {
	return fetchReleaseWithTimeout(tag, downloadTimeout)
}

// fetchReleaseWithTimeout 与 fetchRelease 相同，但可指定超时（后台检查用短超时）。
func fetchReleaseWithTimeout(tag string, timeout time.Duration) (*release, error) {
	url := releaseAPIBase() + "/releases/latest"

	// GitHub 的标签名带 v 前缀（v0.1.0），这里不能剥掉：剥掉会 404。
	if trimmed := strings.TrimSpace(tag); trimmed != "" {
		url = releaseAPIBase() + "/releases/tags/" + trimmed
	}

	client := &http.Client{Timeout: timeout}

	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	request.Header.Set("User-Agent", constants.TOOL_NAME)
	request.Header.Set("Accept", "application/vnd.github+json")

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("发布通道里没有找到对应版本（HTTP 404）：%s", url)
	}

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var info release
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("解析发布信息失败: %w", err)
	}

	if info.TagName == "" {
		return nil, errors.New("发布信息缺少 tag_name")
	}

	return &info, nil
}
