// capture.go 提供「把命令输出收集成字符串」的能力。
//
// 两个消费者：
//   - 测试：把 functions.Search 的输出抓成文本做断言，不必 fork 二进制；
//   - --json 输出前的自检：捕获期间关掉颜色与动画，JSON 里不会混进 ANSI。
//
// 实现是临时的：调用期间把 stdout 写进口冲，结束后还原。这样既复用了
// 全部现有排版，又不污染机器可读输出。
package utilities

import (
	"bytes"
	"fmt"
	"sync/atomic"
)

var (
	// capturedOutput 为真时：颜色关闭、动态行退化为纯文本、宽度视为未知。
	capturedOutput atomic.Bool
	// interactiveMode 为假时：Confirm 直接返回默认值，不读 stdin。
	// 测试与非交互场景必须设置，否则会去读可能是管道/协议通道的 stdin。
	interactiveMode atomic.Bool
	// autoConfirm 为真时：Confirm 一律返回 true。
	autoConfirm atomic.Bool
)

func init() {
	interactiveMode.Store(true)
}

// CaptureOutput 执行 fn 并返回其写入 stdout 的全部文本。
//
// fn 返回错误时，已捕获的输出仍然返回（调用方通常把两者一起给用户看）。
func CaptureOutput(fn func() error) (string, error) {
	// 先结束可能存在的动态行，避免动画 goroutine 继续写。
	StopLive("")

	outputMu.Lock()
	previous := liveWriter

	var buffer bytes.Buffer

	liveWriter = &buffer
	capturedOutput.Store(true)
	outputMu.Unlock()

	defer func() {
		outputMu.Lock()
		liveWriter = previous
		capturedOutput.Store(false)
		outputMu.Unlock()
	}()

	var err error

	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = fmt.Errorf("内部错误: %v", recovered)
			}
		}()

		err = fn()
	}()

	return buffer.String(), err
}

// OutputCaptured 报告当前是否处于捕获模式。
func OutputCaptured() bool {
	return capturedOutput.Load()
}

// SetInteractive 切换交互模式。
func SetInteractive(enabled bool) {
	interactiveMode.Store(enabled)
}

// Interactive 报告当前是否允许交互。
func Interactive() bool {
	return interactiveMode.Load()
}

// SetAutoConfirm 让 Confirm 无条件返回 true。
func SetAutoConfirm(enabled bool) {
	autoConfirm.Store(enabled)
}
