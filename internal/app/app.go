// Package app 组装命令注册表并启动 CLI。
//
// 抽成独立包的原因：同一个仓库需要同时支持两条安装路径——
//
//	go install github.com/NezhaCyber/weep@latest            → 二进制名 weep
//	go install github.com/NezhaCyber/weep/cmd/weep@latest
//
// 两份 main 只是薄壳，注册与启动逻辑集中在这里，避免两条安装路径
// 的命令集逐渐走偏。
package app

import (
	"os"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/functions"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// commandHandlers 是唯一的命令注册表：新增子命令只改这一处，
// 同时记得在 functions.helpGroups 里补一行帮助。
var commandHandlers = map[string]utilities.CommandFunction{
	"search":  functions.Search,
	"db":      functions.Database,
	"cache":   functions.Cache,
	"update":  functions.Update,
	"man":     functions.Man,
	"version": functions.Version,
	"help":    functions.Help,
}

// commandName 返回用户输入的子命令名（不含参数），裸跑时为空。
func commandName(args []string) string {
	if len(args) == 0 {
		return ""
	}

	return args[0]
}

func init() {
	for name, handler := range commandHandlers {
		utilities.RegisterCommand(name, handler)
	}
}

// Run 是进程入口：初始化日志 → 处理全局开关 → 清屏 → banner → 更新提醒 → 分发。
func Run() {
	utilities.Init(constants.LevelInfo)

	args := os.Args[1:]
	command := commandName(args)

	// 机器可读输出时绝不打印 banner / 提示：JSON 前面多一个字标就不合法。
	machineOutput := functions.MachineOutputRequested(args)

	// 全局 --version / -V：不打印 banner，直接给出版本（脚本友好）。
	if command == "--version" || command == "-V" {
		if err := functions.Version(nil); err != nil {
			utilities.Error("%v", err)
			os.Exit(1)
		}

		return
	}

	// 全局 -h / --help：进分组总览，而不是转给 search（那会打成 search 用法）。
	if command == "-h" || command == "--help" {
		if err := functions.Help(nil); err != nil {
			utilities.Error("%v", err)
			os.Exit(1)
		}

		return
	}

	if !machineOutput {
		// 交互终端先清屏，banner 从干净页面开始；管道 / 重定向 / 捕获模式
		// 由 ClearScreen 内部跳过，不会把 ANSI 写进日志或协议通道。
		utilities.ClearScreen()

		// banner 只在交互终端打印：被管道/脚本调用时不污染机器可读输出。
		// 注意判定用的是 InteractiveOutput 而不是 ColorEnabled——NO_COLOR 只是
		// 要求不上色，TTY 上仍应显示纯文本 banner。
		if utilities.InteractiveOutput() {
			functions.PrintBanner()
		}

		// 新版本提醒：只读本地缓存、必要时后台刷新，不阻塞当前命令。
		functions.MaybeNotifyUpdate(command)
	}

	// 这里刻意不注册 SIGINT/SIGTERM 处理器。
	//
	// 本地 dump 扫描与导出都有「优雅收尾」的需求：取消后要停进度行、
	// 关闭文件、不留半截 JSON。信号由各子命令的 interruptContext 统一
	// 接管；main 若也抢一份就会在清理前退出。
	utilities.ArgumentsHandlerWithArgs(args)
}
