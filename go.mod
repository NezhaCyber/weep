module github.com/NezhaCyber/weep

// 只依赖标准库，因此 go 指令可以直接钉在 1.22：
// 本仓库用到的 context、http、json、archive 等 API 在 1.22 均已稳定，
// 把下限压低能让 Termux 与各发行版自带的 Go 直接 go install，
// 也不会因为 CI 找不到某个小版本号而失败。
go 1.22
