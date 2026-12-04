package utilities

import (
	"fmt"
	"sync/atomic"
)

// 静默模式：机器可读输出（--json / --format csv）时，stdout 只能有数据。
//
// 为什么不用「输出重定向到 stderr」：本工具的日志、步骤行与进度行共用
// 同一个 liveWriter（CaptureOutput 也会换掉它），把诊断信息整体改道会
// 同时影响测试捕获与动态行管理。静默模式更简单：诊断函数直接 return，
// 数据用 WriteData 显式写出，职责边界清楚。
//
// 关闭静默的时机由命令层控制：解析到 `-o 文件` 这类「数据进文件」的
// 场景时，人工摘要仍有价值，会重新打开。
var quietMode atomic.Bool

// SetQuiet 打开/关闭静默模式。
func SetQuiet(enabled bool) {
	quietMode.Store(enabled)
}

// Quiet 报告当前是否处于静默模式。
func Quiet() bool {
	return quietMode.Load()
}

// WriteData 把机器可读数据写到当前输出通道（捕获模式下会进内存缓冲）。
//
// 与 Printf 的区别：不受静默模式影响，且不插入任何前缀或换行。
func WriteData(text string) {
	outputMu.Lock()
	defer outputMu.Unlock()

	fmt.Fprint(liveWriter, text)
}
