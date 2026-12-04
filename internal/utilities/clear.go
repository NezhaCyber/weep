package utilities

import (
	"os"

	"github.com/NezhaCyber/weep/internal/constants"
)

// ClearScreen 在交互终端上清空屏幕，让 banner 从干净页面开始。
//
// 三道守卫集中放在这里，调用方（app）不需要重复判断：
//   - 输出被捕获（测试、JSON 收集）时不清，避免 ANSI 混进文本；
//   - stdout 不是终端（管道 / 重定向 / CI）时不清，日志里不留转义序列；
//   - WEEP_NO_CLEAR 非空时不清，给用户一个显式关闭开关。
func ClearScreen() {
	if os.Getenv(constants.ENV_NO_CLEAR) != "" {
		return
	}

	if OutputCaptured() || !InteractiveOutput() {
		return
	}

	// 光标归位 + 清空可视区域；不写 \033[3J（部分终端会连回滚缓冲一起清掉，
	// 用户往上翻看不到清理前的输出，反而容易误操作）。
	Print("\x1b[H\x1b[2J")
}
