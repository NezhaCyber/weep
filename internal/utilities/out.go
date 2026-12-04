package utilities

import (
	"fmt"
	"sync"
)

// 统一输出网关。
//
// banner、表格、日志与进度行都会写 stdout；如果各自直接 fmt.Print，
// spinner 就会插进表格中间，出现「| 正在检索...   关键词 : ...」这种串行输出。
//
// 现在所有 UI 文本都必须经过这里：持锁 → 擦掉动态行 → 写 → 恢复动态行。
// 顺序固定为 outputMu → live.mu，避免死锁。

var outputMu sync.Mutex

// Printf 输出格式化文本；会先让出动态行。
func Printf(format string, args ...any) {
	outputMu.Lock()
	defer outputMu.Unlock()

	writeLocked(fmt.Sprintf(format, args...))
}

// Println 输出一行文本（自动补换行）。
func Println(args ...any) {
	outputMu.Lock()
	defer outputMu.Unlock()

	writeLocked(fmt.Sprintln(args...))
}

// Print 输出不带换行的文本。
func Print(args ...any) {
	outputMu.Lock()
	defer outputMu.Unlock()

	writeLocked(fmt.Sprint(args...))
}

// writeLocked 是唯一真正写 stdout 的地方；调用方必须持 outputMu。
func writeLocked(text string) {
	pauseForOutput()
	fmt.Fprint(liveWriter, text)
	resumeAfterOutput()
}
