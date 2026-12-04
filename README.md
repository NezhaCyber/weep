# weep

<p align="center">
  <code>COMBO</code> · <code>ProxyNova</code> · <code>Go 1.22+</code> · 单文件二进制 · 零外部依赖
</p>

<p align="center">
  <a href="https://github.com/NezhaCyber/weep/actions/workflows/ci.yml"><img src="https://github.com/NezhaCyber/weep/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/NezhaCyber/weep/releases"><img src="https://img.shields.io/github/v/release/NezhaCyber/weep?color=red" alt="release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPLv3-blue" alt="license"></a>
</p>

```
__        _______ _____ ____
\ \      / / ____| ____|  _ \
 \ \ /\ / /|  _| |  _| | |_) |
  \ V  V / | |___| |___|  __/
   \_/\_/  |_____|_____|_|
```

`weep` 是 [LeakSearch](https://github.com/JoelGMSec/LeakSearch)（Python 原版，by [@JoelGMSec](https://github.com/JoelGMSec)）
的 **Go 重写**：用 ProxyNova COMB（Combination Of Many Breaches）公共接口，
或你手里的本地 dump，按邮箱 / 域名 / 用户名 / 口令片段检索泄露记录。

代码架构、命令行分组、输出风格与 [pwncamera](https://github.com/ctkqiang/PwnCamera) 保持一致：
编号步骤、按终端宽度排版、`NO_COLOR` / 管道自动去色、子命令各自一份帮助页、
`version --json`、`update`、离线 `man`、以及「数据进文件、日志进终端」的输出边界。

> ⚠️ 仅可用于**已获得授权**的安全评估、自查与合规用途。泄露库里是真实用户的
> 明文口令：请勿保存、转发或用于任何未授权场景。默认落盘权限已设为 `0600`。

---

## 为什么要重写

原版是一个 159 行的 Python 脚本：读 ProxyNova 或本地文件、打印表格、导出 JSON/TXT。
它很好用，但有几个在实际使用中会遇到的边界：

| 问题 | 原版行为 | 本实现 |
| --- | --- | --- |
| 口令里含冒号 | `len(parts) == 2` 才保留，`admin:pa:ss` 被丢弃 | 只按**第一个**冒号切分 |
| 大文件 | 逐行 `next(file)` 且统计逻辑按文件字节数判断结束 | `bufio.Reader` 流式读取，无单行上限，进度按行报告 |
| JSON / gzip | 只认 `.json` 扩展名 | JSON 流式解码；gzip 按魔数识别，`.json.gz` 也正确 |
| 结果窗口 | 只展示接口当页返回的 20 条 | 分页拉取，最多 100 条（接口上限），`--start` 平移窗口 |
| 接口报错 | 英文原文直接打印 | 本地先校验关键词长度与窗口，服务端错误翻译成可操作提示 |
| 输出 | 表格 / JSON / 带制表符的 TXT | 表格 / JSON / CSV / TXT，落盘 `0600`，stdout 与日志分离 |
| 隐私 | 明文口令直接打印 | `--mask`；`cache show` 强制遮蔽 |
| 重复数据 | 原样保留 | 默认去重并报告合并条数 |

同时补上离线分析（`db stats` / `db grep`）、结果缓存、自升级与离线手册。

## 安装

### go install（推荐）

```bash
go install github.com/NezhaCyber/weep@latest
weep help
```

两条安装路径等价：

```bash
go install github.com/NezhaCyber/weep@latest
go install github.com/NezhaCyber/weep/cmd/weep@latest
```

`go install` 会把二进制放到 `$(go env GOPATH)/bin`，确认该目录在 `PATH` 里即可。

### 预编译二进制

到 [Releases](https://github.com/NezhaCyber/weep/releases) 下载对应平台的包，
解压后把 `weep` 放进 `PATH`：

| 平台 | 资产名示例 |
| --- | --- |
| macOS (Apple Silicon) | `weep_0.1.0_darwin_arm64.tar.gz` |
| macOS (Intel) | `weep_0.1.0_darwin_amd64.tar.gz` |
| Linux x86_64 | `weep_0.1.0_linux_amd64.tar.gz` |
| Linux ARM64 | `weep_0.1.0_linux_arm64.tar.gz` |
| Windows | `weep_0.1.0_windows_amd64.zip` |
| Termux / Android | `weep_0.1.0_android_arm64.tar.gz` |

每个版本附带 `weep_<版本>_checksums.txt`；`weep update` 会用它校验下载内容。

### 从源码构建

```bash
git clone https://github.com/NezhaCyber/weep
cd weep
make build          # build/weep
make check          # gofmt + vet + test
make smoke          # build + CLI 端到端冒烟
make cross-build    # 9 个平台交叉编译检查
```

## 快速开始

```bash
# 查一个邮箱（等价于 search 子命令）
weep test@example.com

# 取满接口窗口并落盘 JSON
weep search acme.com -n 100 -o leaks.json

# 本地 gzip dump 全量匹配
weep search admin -d dumps/combo.txt.gz -n 0

# 先看清手里的 dump 长什么样
weep db stats dumps/combo.txt

# 纯本地定位某个域名
weep db grep dumps/combo.txt acme.com -n 50
```

一次远程检索的输出（`COLUMNS=100`）：

```text
[*] 1/3 数据源                     https://api.proxynova.com/comb
[+] 1/3 数据源                     ProxyNova COMBO · 窗口 0..3  (27µs)
[*] 2/3 检索                       最多 3 条
[+] 2/3 检索                       10,000 条记录 · 拉取 3 条 · 1 次请求  (1.5s)
[*] 3/3 整理
[+] 3/3 整理                       3 条  (17µs)

│ 检索结果 ProxyNova COMB · test@example.com
  关键词     : test@example.com
  数据源     : ProxyNova · https://api.proxynova.com/comb
  数据库命中 : 10,000 条
  本次返回   : 3 条
  耗时       : 1.5s

│ 命中记录 3 条
账号              口令
──────────────────────────
test@example.com  111111
test@example.com  11111111
test@example.com  114733
```

## 命令总览

| 命令 | 作用 |
| --- | --- |
| `search <关键词>` | 检索 ProxyNova 或本地 dump（裸关键词入口） |
| `db stats <文件>` | 本地 dump 体检：行数、形态、域名、重复行 |
| `db grep <文件> <关键词>` | 纯本地流式匹配，不联网不写缓存 |
| `cache list\|show\|clear\|path\|status` | 查看 / 清理本机缓存 |
| `update [--check] [--via-go]` | 检查并升级到最新版本 |
| `man [page]` | 离线手册（编进二进制） |
| `version [--json]` | 版本、构建来源、平台与数据目录 |
| `help [command]` | 分组总览或单命令用法 |

`weep <关键词>` 与 `weep search <关键词>` 完全等价；
`weep -k <词> -n 5` 也兼容原版 LeakSearch 的写法。

## search 详解

```
weep search <关键词> [选项]

  -d, --database <proxynova|文件>   检索源（默认 proxynova；文件支持 txt/gz/json）
  -k, --keyword <关键词>            关键词（也可作为第一个位置参数）
  -n, --number <N>                  返回条数（默认 20；0 = 不限，远程上限 100）
  --start <N>                       起始偏移：远程平移窗口，本地跳过前 N 条命中
  --mask                            遮蔽口令（投屏 / 截图时使用）
  --keep-duplicates                 保留完全重复的行（默认去重）
  --fail-empty                      无命中时返回非零退出码（脚本用）
  -o, --output <文件>               写入文件（.json/.txt/.csv，权限 0600）
  --format <table|json|txt|csv>     输出格式（默认按 -o 扩展名推断）
  --json                            等价于 --format json
  -p, --proxy <url>                 HTTP/S/SOCKS5 代理
  --timeout <秒>                    单次请求超时（默认 15）
  --no-cache / --fresh              缓存开关
  --case-sensitive                  本地匹配区分大小写
  -v, --verbose                     输出分页、缓存与判定细节
```

### 接口边界（重要）

ProxyNova 的 COMBO 接口有三条硬限制，客户端已在本地校验：

1. **单个关键词最多返回 100 条**（`start + limit <= 100`），
   超过会返回 `{"error": "You are limited to 100 results"}`；
2. 关键词**至少 4 个字符**；
3. 公共限流 **100 次 / 60 秒**（响应头 `ratelimit-policy`），翻页间隔 ≥ 350ms。

所以 `-n 500` 不会拿到 500 条，会被截断到 100 并给出提示；
想覆盖更多记录只能用 `--start` 平移窗口（0..99），或换更精确的关键词。
本地文件检索没有这些限制，`-n 0` 表示扫完整个文件。

### 记录形态

每行按**第一个**冒号切分：

- `账号:口令` → 表格两列（账号、口令）；
- 没有冒号的行（纯口令字典）→ 口令列即整行，账号列显示 `—`。

原版会丢弃「冒号数量不为 1」的行；本实现保留 `admin:pa:ss` 这类记录。

### 输出与退出码

| 场景 | stdout | 其他 |
| --- | --- | --- |
| 默认 | 步骤 + 摘要 + 表格 | 错误写 stderr |
| `--json` / `--format csv\|txt` | 只有数据 | 日志 / 错误全部写 stderr |
| `-o 文件` | 摘要 + 保存提示 | 数据进文件，权限 `0600` |
| `NO_COLOR=1` 或非 TTY | 纯文本 | 不写 ANSI |

| 退出码 | 含义 |
| --- | --- |
| 0 | 成功（包括「没有命中」） |
| 1 | 参数 / 网络 / 读写失败，或 `--fail-empty` 且没有命中 |
| 2 | 用户 CTRL-C 中止 |

### JSON 结构

字段名一经发布不再修改：

```json
{
  "tool": "weep",
  "version": "v0.1.0",
  "generated_at": "2026-12-04T14:16:33Z",
  "keyword": "acme.com",
  "source": "ProxyNova · https://api.proxynova.com/comb",
  "source_kind": "remote",
  "total": 10000,
  "returned": 20,
  "masked": false,
  "records": [
    {
      "line": "alice@acme.com:secret1",
      "username": "alice@acme.com",
      "password": "secret1",
      "paired": true
    }
  ]
}
```

`--mask` 时 `masked` 为 `true`，且 `password` 与 `line` **同时**被遮蔽
（只遮蔽 password 而 line 还是明文，等于没遮蔽）。

## 本地 dump

`-d <文件>` 或 `db` 子命令都支持三种形态：

| 形态 | 说明 |
| --- | --- |
| 纯文本 | 每行一条记录 |
| gzip | 按魔数识别，扩展名改成 `.txt` 也能解压 |
| JSON | `{"lines": [...]}` 或裸数组 `["..."]`，流式解码 |

扫描是**流式**的：内存占用与文件大小无关；单行长度没有上限
（不使用 `bufio.Scanner` 的 64KB 限制）。gzip 场景下进度按解压后的行数报告。

`db stats` 会给出：

```text
│ 本地库统计 dumps/combo.txt
  文件     : dumps/combo.txt
  大小     : 1.2 GiB
  格式     : TEXT
  行数     : 12,345,678
  空行     : 3
  成对记录 : 12,345,600（账号:口令）
  裸口令   : 70（无冒号）
  重复行   : 1,234 行
  唯一域名 : 4,321
  最长行   : 4,096 字节

│ Top 域名
域名            出现次数
────────────────────────
gmail.com       812,334
example.com     42,001
```

重复行统计用 64 位哈希集合，最多跟踪 20 万行；超过上限会明确标注
「未完整统计」，而不是给出偏小的数字。

## 缓存

远程检索的结果缓存到 `~/.weep/cache`，默认 24 小时有效。

```bash
weep cache list
weep cache show test@example.com
weep cache status
weep cache clear
```

- 目录 `0700`、文件 `0600`；`show` 强制遮蔽口令；
- 缓存键 = 数据源 + 关键词 + `start` + `limit` 的哈希（换窗口不会读到旧窗口）；
- 本地文件检索**不写缓存**：文件随时可能更新，缓存只会制造「结果没变」的困惑；
- `--no-cache` 不读不写，`--fresh` 忽略旧缓存但写入新结果。

## 自升级

```bash
weep update --check
weep update
weep update --json
weep update --via-go
```

流程是「下载 → sha256 校验 → 解包 → 原子替换」：校验失败直接放弃，
不会留下半截二进制；Windows 无法替换运行中的 exe，会写出 `<name>.new` 并提示。
发布通道可用 `WEEP_RELEASE_API` 指向镜像。

## 环境变量

| 变量 | 作用 |
| --- | --- |
| `WEEP_HOME` | 迁移整个运行期目录（缓存 / 更新检查） |
| `WEEP_CACHE_TTL` | 缓存有效期（小时，默认 24） |
| `WEEP_PROXY` | 默认代理（等价 `-p`） |
| `WEEP_PROXYNOVA_API` | 覆盖 COMBO 接口地址（镜像 / 测试） |
| `WEEP_RELEASE_API` | 覆盖发布查询地址（镜像） |
| `WEEP_VERBOSE` | 等价 `-v`（`1/true/yes/on`） |
| `WEEP_NO_UPDATE_CHECK` | 关闭升级提醒 |
| `WEEP_NO_CLEAR` | 关闭启动清屏 |
| `NO_COLOR` / `FORCE_COLOR` | 关闭 / 强制颜色（no-color.org 约定） |
| `COLUMNS` | 覆盖终端宽度（窄屏排版 / CI 截图） |

## 终端适配

同一套输出要能塞进 40 列的 Termux 竖屏、80 列的经典终端、200 列的分屏，
也要能 `| tee` 到文件：

- 宽度未知（管道 / 重定向）时**不截断、不折行**，保证落盘数据完整；
- 表格在窄屏自动改为「主键一行 + 键值对缩进」；
- banner 在放不下 30 列字标时退回单行品牌；
- 颜色、清屏、进度动画在非 TTY / `NO_COLOR` 下全部关闭。

## 项目结构

```
.
├── main.go                     # go install <module>@latest 入口
├── cmd/weep/main.go      # 命令目录入口（与上面共用 internal/app）
├── internal/
│   ├── app/                    # 命令注册与启动
│   ├── constants/              # 身份、目录、颜色、网络默认值
│   ├── functions/              # 子命令实现 + 帮助文本 + 参数解析
│   ├── leak/                   # 解析、匹配、去重、流式数据源、统计
│   ├── man/                    # go:embed 离线手册
│   ├── model/                  # Record / Result / Developer 等数据结构
│   ├── network/proxynova/      # COMBO 接口客户端（分页 / 重试 / 限流）
│   ├── storage/                # 运行期目录、缓存、原子写入
│   ├── utilities/              # 着色、排版、日志、步骤、进度、命令分发
│   └── version/                # 版本解析 / 比较 / 构建来源
│   └── man/pages/*.md          # 手册页（编进二进制）
├── tests/cli_smoke.sh          # 端到端冒烟
├── Makefile
└── .github/workflows/          # CI / Release
```

与 pwncamera 一致的分层约定：

- **`utilities` 不认识业务**：只提供输出与终端能力；
- **`functions` 只做编排**：取数、展示、落盘各管一段；
- **领域逻辑进独立包**：`leak` / `proxynova` / `storage` 都能脱离终端单测；
- **所有 UI 文本经过统一出口**：日志前缀固定为
  `[*] 进行`、`[+] 成功`、`[!] 警告`、`[-] 失败`、`[>] 调试`、`[.] 说明`。

## 开发与测试

```bash
make check       # gofmt + go vet + go test
make smoke       # 构建真实二进制并跑 tests/cli_smoke.sh
make test-cover  # 覆盖率
make cross-build # 9 个平台编译检查
```

测试覆盖的关键边界：

- `admin:pa:ss`（口令含冒号）、裸口令、BOM/CRLF、100KB 单行；
- 文本 / gzip / JSON / `.json.gz` 四种数据源，以及损坏 JSON；
- 分页窗口、`start+limit<=100` 截断、429 重试、500 重试、上下文取消；
- 缓存命中/过期/损坏、原子写入权限、缓存键随窗口变化；
- JSON 遮蔽后 `line` 不残留明文、CSV 转义、纯文本表格对齐；
- 终端宽度、CJK 宽度、`--json` 的 stdout 纯净性、`--mask`。

## 已知边界

- ProxyNova 只暴露每个关键词的前 100 条，这是服务端限制，不是本工具的裁剪；
- `update` 依赖本仓库的 Releases 存在，仓库未发布时 `--check` 会得到友好的 404 提示；
- `db stats` 的重复行统计有 20 万行上限（超过会标注）；
- 本地检索不缓存：大文件重复扫描的代价换「结果一定是最新的」。

## 许可证与致谢

GPLv3，与原版 LeakSearch 一致。

- 原版：[JoelGMSec/LeakSearch](https://github.com/JoelGMSec/LeakSearch) — 功能定义与命令行习惯都来自它，banner 沿用同一种 figlet 风格；
- 风格与架构参考：[ctkqiang/PwnCamera](https://github.com/ctkqiang/PwnCamera) — 分层、输出约定、Makefile、CI 与手册组织方式；
- 本仓库是独立实现，不是原版的官方 Go 版本。

仅限已授权目标与合规用途。泄露数据涉及真实个人，请遵守当地法律与客户授权范围。
