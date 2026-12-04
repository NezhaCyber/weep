//go:build !windows

// terminal_unix.go 处理类 Unix 平台的终端能力探测。
// 平台差异只有两个 ioctl，用构建标签就近摆放，避免为十几行代码建一层包。

package utilities

import (
	"os"
	"syscall"
	"unsafe"
)

// terminalWidth 用 TIOCGWINSZ 取当前终端列数；非终端或查询失败返回 0，
// 调用方据此跳过列裁剪。
func terminalWidth() int {
	var dimensions [4]uint16

	_, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		uintptr(os.Stdout.Fd()),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&dimensions)),
		0, 0, 0,
	)
	if errno != 0 {
		return 0
	}

	return int(dimensions[1])
}

func stdoutIsTerminal() bool {
	var dimensions [4]uint16

	_, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		uintptr(os.Stdout.Fd()),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&dimensions)),
		0, 0, 0,
	)

	return errno == 0
}
