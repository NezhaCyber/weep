// man.go 实现 `weep man`：编进二进制的离线手册。
//
// 手册页用 Markdown 写在 internal/man/pages，经 go:embed 打进二进制。
// 现场环境经常没有网络，也没有 man 命令（Termux 默认不带），
// 把「怎么用、边界在哪」随二进制一起带走比留一个链接更可靠。
package functions

import (
	"fmt"
	"sort"
	"strings"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/man"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// Man 是 man 子命令的实现。
func Man(arguments []string) error {
	if len(arguments) > 0 {
		name := strings.ToLower(strings.TrimSpace(arguments[0]))

		if name == "-h" || name == "--help" {
			printUsage(manUsage)

			return nil
		}

		content, ok := man.Page(name)
		if !ok {
			return fmt.Errorf("没有 %q 的手册页\n可用: %s", name, strings.Join(man.Pages(), ", "))
		}

		utilities.Println(content)

		return nil
	}

	pages := man.Pages()
	if len(pages) == 0 {
		utilities.Warn("二进制里没有编入手册页")

		return nil
	}

	sort.Strings(pages)

	rows := make([][]string, 0, len(pages))
	for _, page := range pages {
		rows = append(rows, []string{page, man.Summary(page)})
	}

	utilities.ColoredTable("离线手册", []string{"页面", "摘要"},
		[]func(string) string{utilities.Green, nil}, rows)

	utilities.Info2("用法: %s man <页面>", constants.TOOL_NAME)

	return nil
}
