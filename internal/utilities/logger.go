package utilities

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/NezhaCyber/weep/internal/constants"
)

// 日志层。面向「现场排查」排版，刻意贴近 metasploit / nmap 的读法：
//
//	[*] 1/3  远程检索        api.proxynova.com
//	[+] 1/3  远程检索        10000 条记录 · 拉取 20 条  (412ms)
//	[!] 2/3  本地扫描        文件很大，已启用流式进度
//	[-] 3/3  导出            权限不足: /root/out.json
//	[.]      原因：ProxyNova 单次窗口上限 100 条              ← 仅 verbose
//
// 三处刻意设计：
//   - 去掉每行时间戳：会话总时长与单步耗时更有用，行首时间戳是噪声；
//   - 前缀收敛为单字符符号，扫读时一眼分得出「成功/失败/警告」；
//   - 支持 verbose：把「为什么这么做」讲出来，但默认不刷屏。
//
// 所有输出仍然遵循 NO_COLOR / 非 TTY 去色，管道里得到纯文本。

const (
	prefixInfo    = "[*]"
	prefixSuccess = "[+]"
	prefixWarn    = "[!]"
	prefixError   = "[-]"
	prefixDebug   = "[>]"
	prefixNote    = "[.]"
	prefixSkip    = "[~]"
)

var (
	logOnce    sync.Once
	logLevel   = slog.LevelInfo
	verboseMu  sync.RWMutex
	verboseSet bool
)

// Init 记录最低级别。当前实现里 Info/Success/Warn/Error 恒输出，
// 只有 Debug/Verbose/Note 受 verbose 控制——现场更需要「说了什么」，
// 而不是可配置的级别阈值。保留 slog.Level 入参是为了未来接入文件日志。
func Init(minLevel slog.Level) {
	logOnce.Do(func() {
		logLevel = minLevel
	})

	if logLevel <= slog.LevelDebug-4 {
		SetVerbose(true)
	}
}

// SetVerbose 打开/关闭解释性输出（[.] 行与 [>] 调试行）。
func SetVerbose(enabled bool) {
	verboseMu.Lock()
	defer verboseMu.Unlock()

	verboseSet = enabled
}

// VerboseEnabled 报告是否处于 verbose 模式：
// 显式开关优先，其次读 WEEP_VERBOSE 环境变量（脚本里免传参）。
func VerboseEnabled() bool {
	verboseMu.RLock()
	defer verboseMu.RUnlock()

	if verboseSet {
		return true
	}

	value := strings.ToLower(strings.TrimSpace(os.Getenv(constants.ENV_VERBOSE)))

	return value == "1" || value == "true" || value == "yes" || value == "on"
}

func Info(format string, args ...any)    { emit(prefixInfo, constants.ColorBlue, format, args...) }
func Info2(format string, args ...any)   { emit(prefixInfo, constants.ColorDim, format, args...) }
func Success(format string, args ...any) { emit(prefixSuccess, constants.ColorGreen, format, args...) }
func Warn(format string, args ...any)    { emit(prefixWarn, constants.ColorYellow, format, args...) }
func Error(format string, args ...any)   { emit(prefixError, constants.ColorRed, format, args...) }

func Debug(format string, args ...any) {
	if !VerboseEnabled() {
		return
	}

	emit(prefixDebug, constants.ColorMagenta, format, args...)
}

// Note 输出解释性说明，仅 verbose 模式可见。
// 用于回答「工具为什么选这条路」：分页窗口、缓存命中、提前结束的原因等。
func Note(format string, args ...any) {
	if !VerboseEnabled() {
		return
	}

	emit(prefixNote, constants.ColorDim, format, args...)
}

// emit 是所有级别的唯一写出口：负责去色、按宽度截断、加前缀。
//
// 不用 slog：这里要的是「终端里好看、管道里干净」的行式输出，
// 结构化字段与级别过滤对现场排查没有增益。
func emit(prefix string, color string, format string, args ...any) {
	// 静默模式：机器可读输出期间 stdout 只允许有数据。
	if Quiet() {
		return
	}

	message := fmt.Sprintf(format, args...)

	// 行内换行统一补缩进，保证多行消息的第二行不会顶到最左边。
	message = strings.ReplaceAll(message, "\n", "\n    ")

	// 统一走输出网关：由它负责暂停/恢复动态行。
	if !ColorEnabled() {
		Printf("%s %s\n", prefix, message)
		return
	}

	// 前缀按语义着色，正文用原色：前缀要跳出来，正文要好读。
	Printf("%s%s%s %s\n", color, prefix, constants.ColorReset, message)
}
