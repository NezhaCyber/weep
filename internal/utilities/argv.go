package utilities

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/NezhaCyber/weep/internal/model"
)

// ErrInterrupted 表示用户主动中止（CTRL-C）。
//
// 与普通错误分开的原因在退出码：脚本用 2 区分「用户叫停」与
// 「检索失败（1）」，因此能区分「用户叫停」与「真的失败」。
var ErrInterrupted = errors.New("已由用户中止")

// 子命令注册表：main.go 只负责登记，分发逻辑留在这里。

var globalCommandRegistry = make(map[string]CommandFunction)

type CommandFunction func(arguments []string) error

func RegisterCommand(name string, targetFunction CommandFunction) {
	globalCommandRegistry[name] = targetFunction
}

// ArgumentsHandler 分发 `weep <子命令> [参数...]`。
// 裸跑进 help；首参不是子命令时按直觉路由到 search，
// 让 `weep user@example.com` 与 `weep search user@example.com` 等价
// ——这也是原版 LeakSearch 的用法。
func ArgumentsHandler() {
	ArgumentsHandlerWithArgs(os.Args[1:])
}

// ArgumentsHandlerWithArgs 按指定参数列表分发子命令。
func ArgumentsHandlerWithArgs(args []string) {
	var command model.Command

	if len(args) == 0 {
		command = model.Command{Name: "help"}
	} else {
		command = model.Command{
			Name:      args[0],
			Arguments: args[1:],
		}
	}

	targetFunction, exists := globalCommandRegistry[command.Name]
	if !exists {
		// 兼容两种原版写法：
		//   weep <关键词>          → search <关键词>
		//   weep -k <关键词> ...   → search -k <关键词> ...
		if routed, ok := routeImplicitSearch(command.Name, command.Arguments); ok {
			if searchHandler, ok := globalCommandRegistry["search"]; ok {
				if executionError := searchHandler(routed); executionError != nil {
					exitOnError(executionError)
				}

				return
			}
		}

		Printf("错误: 未知函数 '%s'\n", command.Name)
		Printf("用法: %s <函数名> [参数...]\n", os.Args[0])
		Printf("提示: 直接运行 %s help 查看全部子命令\n", os.Args[0])
		os.Exit(1)
	}

	exitOnError(targetFunction(command.Arguments))
}

// routeImplicitSearch 判断「首参不是子命令」时是否应转给 search。
//
// 规则刻意保守：
//   - 以 - 开头的参数（-k/-n/-o/-p 等原版开关）整体转给 search；
//   - 其余非空字符串当作关键词（含 @ / . 的邮箱域名最常见）；
//   - help / version 一类显式命令由注册表处理，不会走到这里。
func routeImplicitSearch(name string, arguments []string) ([]string, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, false
	}

	if strings.HasPrefix(trimmed, "-") {
		full := make([]string, 0, len(arguments)+1)
		full = append(full, trimmed)
		full = append(full, arguments...)

		return full, true
	}

	// 看起来像 IP 或路径的首参不按关键词处理：这更可能是用户记错了命令，
	// 与其静默检索一个文件路径，不如直接报「未知函数」。
	if net.ParseIP(trimmed) != nil {
		return nil, false
	}

	if strings.ContainsAny(trimmed, "/\\") {
		return nil, false
	}

	// 关键词在最前面，其余开关原样跟在后面：
	// `weep test@example.com -n 5` 与 `weep search test@example.com -n 5` 等价。
	routed := make([]string, 0, len(arguments)+1)
	routed = append(routed, trimmed)
	routed = append(routed, arguments...)

	return routed, true
}

// exitOnError 统一处理子命令返回值与退出码。
func exitOnError(executionError error) {
	if executionError == nil {
		return
	}

	// 顶层错误一律写 stderr：stdout 属于结果数据，管道 / --json 场景
	// 里多一行「执行错误」就会让下游解析失败。
	if errors.Is(executionError, ErrInterrupted) {
		fmt.Fprintln(os.Stderr, "已中止")
		os.Exit(2)
	}

	fmt.Fprintf(os.Stderr, "执行错误: %v\n", executionError)
	os.Exit(1)
}
