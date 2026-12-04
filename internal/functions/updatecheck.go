// updatecheck.go 实现「有新版本」的被动提醒。
//
// 设计目标是「不拖慢启动、不打扰脚本、不在离线时刷错误」：
//   - 交互终端才提示；管道 / CI / 机器可读输出场景完全不碰网络；
//   - 结果缓存 24 小时，过期才在后台刷新（goroutine，不阻塞命令）；
//   - 提醒只打一行，真正升级仍由用户执行 weep update；
//   - 可用 WEEP_NO_UPDATE_CHECK=1 永久关闭。
package functions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/storage"
	"github.com/NezhaCyber/weep/internal/utilities"
	"github.com/NezhaCyber/weep/internal/version"
)

const (
	// updateCheckInterval 是检查间隔：一天一次足够，也不会对 GitHub API 造成压力。
	updateCheckInterval = 24 * time.Hour
	// updateCheckTimeout 限制后台检查耗时，避免慢网拖住进程退出。
	updateCheckTimeout = 4 * time.Second
)

// updateCheckState 是缓存内容。
type updateCheckState struct {
	CheckedAt time.Time `json:"checked_at"`
	Latest    string    `json:"latest"`
	Current   string    `json:"current"`
}

// MaybeNotifyUpdate 在命令执行前做一次「轻量」的新版本提醒。
//
// command 用于跳过不该被打扰的命令（update 本身、help、man、version），
// 这些命令的输出被脚本解析的概率最高。
func MaybeNotifyUpdate(command string) {
	if os.Getenv(constants.ENV_NO_UPDATE_CHECK) != "" {
		return
	}

	// 只打扰交互式使用：脚本、管道、CI 里多一行提示就会影响解析。
	if !utilities.InteractiveOutput() || utilities.Quiet() {
		return
	}

	switch command {
	case "update", "help", "man", "version":
		return
	}

	current := version.Normalize(constants.EffectiveVersion())

	state, ok := readUpdateCheck()
	if ok && state.Latest != "" && version.Compare(state.Latest, current) > 0 {
		utilities.Warn("有新版本 %s（当前 %s）→ %s update",
			state.Latest, current, constants.TOOL_NAME)
	}

	if ok && time.Since(state.CheckedAt) < updateCheckInterval {
		return
	}

	// 后台刷新：命令不会被网络拖慢；进程提前退出时这次结果就丢掉，
	// 下次启动会重试（最多一天一次）。
	go refreshUpdateCheck(current)
}

// refreshUpdateCheck 拉取最新发布 tag 并写缓存，失败静默。
func refreshUpdateCheck(current string) {
	info, err := fetchReleaseWithTimeout("", updateCheckTimeout)
	if err != nil {
		return
	}

	writeUpdateCheck(updateCheckState{
		CheckedAt: time.Now().UTC(),
		Latest:    version.Normalize(info.TagName),
		Current:   current,
	})
}

// updateCheckPath 返回缓存文件路径。
func updateCheckPath() string {
	return filepath.Join(storage.Runtime().Root, constants.UPDATE_CHECK_FILE_NAME)
}

// readUpdateCheck 读取缓存；任何错误都当作「没有缓存」。
func readUpdateCheck() (updateCheckState, bool) {
	raw, err := os.ReadFile(updateCheckPath())
	if err != nil {
		return updateCheckState{}, false
	}

	var state updateCheckState
	if err := json.Unmarshal(raw, &state); err != nil {
		return updateCheckState{}, false
	}

	if state.CheckedAt.IsZero() || state.Latest == "" {
		return updateCheckState{}, false
	}

	return state, true
}

// writeUpdateCheck 原子写缓存（临时文件 + rename），失败静默。
func writeUpdateCheck(state updateCheckState) {
	encoded, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return
	}

	_ = storage.WriteFileAtomic(updateCheckPath(), append(encoded, '\n'), constants.FILE_PERMISSION)
}
