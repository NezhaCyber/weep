package functions

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/NezhaCyber/weep/internal/utilities"
)

// interruptContext 返回在 CTRL-C 时取消的 context。
//
// 用 context 而非 signal.Notify 直接退出：本地 dump 扫描可能已经跑了
// 几分钟，导出文件也可能正在写；硬退出会留下半截 JSON 或让用户以为
// 「扫描卡住了」。取消后由各步骤负责停进度行、关文件并给出提示。
//
// 退出码由上层统一处理：context.Canceled → utilities.ErrInterrupted → 2。
func interruptContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-signals
		utilities.StopProgress()
		utilities.Warn("CTRL-C 已捕获，正在清理...")
		cancel()
	}()

	return ctx, func() {
		signal.Stop(signals)
		cancel()
	}
}
