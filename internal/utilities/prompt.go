package utilities

import (
	"bufio"
	"errors"
	"os"
	"strings"

	"github.com/NezhaCyber/weep/internal/constants"
)

// 交互层：清空缓存这类「删掉就回不来」的动作必须由人确认，
// 不能用默认值静默推进。

// ErrNonInteractive 表示当前运行环境不允许交互（管道 / 测试）。
var ErrNonInteractive = errors.New("当前为非交互模式，无法读取终端输入")

var stdinReader = bufio.NewReader(os.Stdin)

// Confirm 输出一行 Y/N 提问并等待输入，空回车返回 defaultValue。
//
// 非交互场景直接按默认值推进：CI 与管道里 stdin 不可读，
// 阻塞等待会让自动化永久挂住。
func Confirm(prompt string, defaultValue bool) (bool, error) {
	if autoConfirm.Load() {
		return true, nil
	}

	if !Interactive() {
		Note("%s（非交互模式，按默认值 %v 继续）", prompt, defaultValue)

		return defaultValue, nil
	}

	// 读输入期间停掉动画，否则 spinner 会和提示行互相覆盖。
	pauseForOutput()
	defer resumeAfterOutput()

	for {
		hint := "n"
		if defaultValue {
			hint = "y"
		}

		if ColorEnabled() {
			Printf(
				"%s>%s %s [%sy%s/%sn%s] (default: %s): ",
				constants.ColorCyan, constants.ColorReset,
				prompt,
				constants.ColorGreen, constants.ColorReset,
				constants.ColorRed, constants.ColorReset,
				hint,
			)
		} else {
			Printf("> %s [y/n] (default: %s): ", prompt, hint)
		}

		line, err := stdinReader.ReadString('\n')
		if err != nil && line == "" {
			// 非交互 stdin（脚本管道）：按默认值推进，避免卡死。
			Println()

			return defaultValue, nil
		}

		choice := strings.ToLower(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(choice, "y"):
			return true, nil
		case strings.HasPrefix(choice, "n"):
			return false, nil
		case choice == "":
			return defaultValue, nil
		default:
			Warn("无效输入，请输入 (y)es、(n)o 或直接回车使用默认值")
		}
	}
}
