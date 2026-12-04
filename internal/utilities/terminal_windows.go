//go:build windows

// terminal_windows.go 是 Windows 下的终端探测：标准库没有便携的
// ioctl 封装，且 Windows Terminal / ConEmu 对 VT 序列的支持与是否
// 重定向关系不大。这里退化为「NO_COLOR 之外一律按交互处理」，
// 代价只是 Windows 的控制台可能多打几行装饰，不影响可读性。

package utilities

import "os"

// terminalWidth 在 Windows 下返回 0：调用方回落到固定宽度（80），
// 不做列裁剪，也不会把表格截断。
func terminalWidth() int {
	return 0
}

func stdoutIsTerminal() bool {
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}
