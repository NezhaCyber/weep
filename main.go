// 根包入口：让下面这条安装路径也能得到可用的 weep 二进制——
//
//	go install github.com/NezhaCyber/weep@latest
//
// 与 cmd/weep 共用 internal/app 的注册与启动逻辑。
package main

import "github.com/NezhaCyber/weep/internal/app"

func main() {
	app.Run()
}
