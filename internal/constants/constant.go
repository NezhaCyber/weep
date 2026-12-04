// Package constants 集中程序身份、目录约定、ANSI 颜色与网络默认值。
//
// 全部收敛在一处的理由：banner、version、update、cache 与帮助文本都在
// 引用这些字面量。散落各处时最容易出现「改名只改了一半」——例如
// 二进制叫 weep，缓存目录却还写着旧名字。
package constants

import (
	"log/slog"
	"time"

	"github.com/NezhaCyber/weep/internal/model"
)

// 程序身份信息。仓库地址是发布通道的一部分（update 依赖它查询 GitHub
// Releases），二进制名 weep 与仓库名对齐。
const (
	TOOL_NAME = "weep"
	REPO      = "https://github.com/NezhaCyber/weep"

	// MODULE_PATH 是 go install 用的模块路径（不带协议前缀）。
	MODULE_PATH = "github.com/NezhaCyber/weep"

	// ORIGINAL_REPO 是这一版 Go 实现的来源：LeakSearch（Python 原版）。
	// 保留在 version 与 README 里，是为了让「这是重写，不是原创」这件事
	// 在二进制里也查得到，而不是只靠仓库描述。
	ORIGINAL_REPO   = "https://github.com/JoelGMSec/LeakSearch"
	ORIGINAL_AUTHOR = "@JoelGMSec"
)

const (
	// 运行期目录：缓存与更新检查都落在 ~/.weep，
	// 不写当前工作目录——安全工具常被 cd 到任意路径运行。
	CONFIG_DIR_NAME        = ".weep"
	CACHE_DIR_NAME         = "cache"
	UPDATE_CHECK_FILE_NAME = "update-check.json"

	// 缓存里是明文口令（泄露库里本来就是明文），因此目录 0700、文件 0600：
	// 同机其他用户不应读到别人的口令样本。
	DIR_PERMISSION  = 0o700
	FILE_PERMISSION = 0o600
)

// ANSI 颜色。与 pwncamera 同一套取值，两个工具的截图放在一起观感一致。
const (
	ColorReset   = "\033[0m"
	ColorBold    = "\033[1m"
	ColorDim     = "\033[2m"
	ColorGray    = "\033[90m"
	ColorBlue    = "\033[34m"
	ColorCyan    = "\033[36m"
	ColorGreen   = "\033[32m"
	ColorYellow  = "\033[33m"
	ColorRed     = "\033[31m"
	ColorMagenta = "\033[35m"
	ColorWhite   = "\033[37m"
	// ColorInverse 反显前景与背景，用于高亮状态行。
	ColorInverse = "\033[7m"
)

const (
	LevelVerbose = slog.LevelDebug - 4
	LevelDebug   = slog.LevelDebug
	LevelInfo    = slog.LevelInfo
	LevelWarn    = slog.LevelWarn
	LevelError   = slog.LevelError
)

// 检索默认参数。这些数字不是拍脑袋定的，来源都在注释里：
//
//   - ProxyNova COMBO 接口单次最多返回 100 条（start+limit<=100），
//     超过会返回 {"error":"You are limited to 100 results"}；
//   - 公共接口的限流策略是 100 次 / 60 秒（响应头 ratelimit-policy），
//     因此翻页之间至少留 350ms，正常使用不会触发 429；
//   - 默认 20 条与 LeakSearch 原版一致，便于从旧命令平滑迁移。
const (
	DEFAULT_NUMBER = 20

	// REMOTE_PAGE_SIZE 是 ProxyNova 允许的最大单页条数。
	REMOTE_PAGE_SIZE = 100

	// MAX_REMOTE_RESULTS 是 ProxyNova 允许拉取的总条数（服务端窗口上限）。
	MAX_REMOTE_RESULTS = 100

	// MAX_LOCAL_RESULTS 是 -n 的上限；0 表示「扫描整个文件，不设上限」。
	MAX_LOCAL_RESULTS = 1_000_000

	// MIN_KEYWORD_LENGTH 是 ProxyNova 对查询词的最小长度（少于 4 个字符
	// 直接返回 error 字段）。本地文件检索不受此限制。
	MIN_KEYWORD_LENGTH = 4
)

// 网络与重试参数。
const (
	// DEFAULT_TIMEOUT 是单次 HTTP 请求（含连接、TLS、读响应）上限。
	DEFAULT_TIMEOUT = 15 * time.Second
	MIN_TIMEOUT     = time.Second
	MAX_TIMEOUT     = 2 * time.Minute

	// PAGE_INTERVAL 是翻页之间的静默间隔：100 req/min 的限流下，
	// 这个节奏（约 2.8 req/s）留了足够余量。
	PAGE_INTERVAL = 350 * time.Millisecond

	// MAX_ATTEMPTS 是单个请求的总尝试次数（含首次）。
	MAX_ATTEMPTS = 3

	// RETRY_BASE_DELAY 是重试退避基数：1s → 2s。
	RETRY_BASE_DELAY = time.Second
)

// PROXYNOVA_ENDPOINT 是 COMBO 公共接口地址；可用环境变量覆盖到镜像/本地
// 假服务（测试与内网离线环境都需要）。
const (
	PROXYNOVA_ENDPOINT      = "https://api.proxynova.com/comb"
	ENV_PROXYNOVA_ENDPOINT  = "WEEP_PROXYNOVA_API"
	ENV_HOME                = "WEEP_HOME"
	ENV_VERBOSE             = "WEEP_VERBOSE"
	ENV_NO_CLEAR            = "WEEP_NO_CLEAR"
	ENV_NO_UPDATE_CHECK     = "WEEP_NO_UPDATE_CHECK"
	ENV_RELEASE_API         = "WEEP_RELEASE_API"
	ENV_PROXY               = "WEEP_PROXY"
	ENV_CACHE_TTL_HOURS     = "WEEP_CACHE_TTL"
	DEFAULT_CACHE_TTL_HOURS = 24
)

var DeveloperMetadata = model.Developer{
	Id:           nil,
	Name:         "钟智强",
	Organisation: "哪吒网络安全",
	Email:        "johnmelodymel@qq.com",
	Weixin:       "ctkqiang",
	Version:      EffectiveVersion(),
	ProjectUrl:   REPO + ".git",
}
