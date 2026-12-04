# install — 安装与平台支持

## go install（推荐）

```bash
go install github.com/NezhaCyber/weep@latest
weep help
```

`go install` 会把二进制放到 `$(go env GOPATH)/bin`，确认该目录在 `PATH` 里。
两条安装路径等价：

```bash
go install github.com/NezhaCyber/weep@latest
go install github.com/NezhaCyber/weep/cmd/weep@latest
```

## 预编译二进制

到 Releases 下载对应平台包，解压后把 `weep` 放进 `PATH`：

| 平台 | 资产名示例 |
| --- | --- |
| macOS (Apple Silicon) | `weep_0.1.0_darwin_arm64.tar.gz` |
| macOS (Intel) | `weep_0.1.0_darwin_amd64.tar.gz` |
| Linux x86_64 | `weep_0.1.0_linux_amd64.tar.gz` |
| Linux ARM64 | `weep_0.1.0_linux_arm64.tar.gz` |
| Windows | `weep_0.1.0_windows_amd64.zip` |
| Termux / Android | `weep_0.1.0_android_arm64.tar.gz` |

每个版本附带 `weep_<版本>_checksums.txt`，`update` 用它校验下载内容。

## 依赖

运行时零依赖：不调用 Python、不需要 jq、不需要外部 CA 工具。
唯一的网络访问是 ProxyNova 接口与 GitHub Releases（都可用环境变量指向镜像）。

## 构建

```bash
git clone https://github.com/NezhaCyber/weep
cd weep
make build          # build/weep
make test           # go test ./...
make cross          # 9 个平台交叉编译检查
```

## Termux

```bash
pkg install golang
go install github.com/NezhaCyber/weep@latest
```

`GOOS=android GOARCH=arm64` 的发布包同样可用；无 cgo、无外部库。
