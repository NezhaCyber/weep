# update — 检查与就地升级

`weep update` 从 GitHub Releases 下载与当前平台匹配的包，
校验 sha256 后原子替换当前二进制。

## 选项

| 选项 | 说明 |
| --- | --- |
| `--check, -c` | 只检查，不下载 |
| `--version <tag>` | 安装指定版本（`v0.1.0` 或 `0.1.0`） |
| `--force` | 版本相同也强制重装 |
| `--json` | JSON 输出（脚本用） |
| `--via-go` | 用 `go install` 升级，不依赖预编译资产 |

## 升级流程

1. 查 `/releases/latest`（或指定 tag）；
2. 按 `weep_<版本>_<os>_<arch>.tar.gz` 精确匹配资产，
   找不到再按平台宽松匹配；
3. 下载到临时文件，用 `*_checksums.txt` 校验 sha256；
4. 解出二进制，先 rename 到目标同目录，再原子替换；
5. Windows 无法替换运行中的 exe，写出 `<name>.new` 并提示手动改名。

校验失败会直接放弃升级，不会留下半截二进制。

## 发布通道镜像

离线或受限网络下可用环境变量把 API 指向镜像：

```bash
WEEP_RELEASE_API=https://ghproxy.example/https://api.github.com/repos/NezhaCyber/weep \
  weep update --check
```

## 升级提醒

交互终端每天最多检查一次，有新版本时提示一行；
`WEEP_NO_UPDATE_CHECK=1` 永久关闭；脚本 / 管道 / `--json` 场景不检查。

## 示例

```bash
weep update --check
weep update --json
weep update
weep update --version v0.1.0 --force
weep update --via-go
```
