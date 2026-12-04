// usage.go 集中所有子命令的帮助文本。
//
// 为什么集中：帮助文本是最常被浏览、也最容易和代码走偏的部分。
// 放在一个文件里，改参数时能顺手看到「这里还有一处文档」，也让
// `weep help <command>` 与各命令的 -h 输出天然保持同一份内容。
//
// 排版约定（全文件统一）：
//
//	用法: 一行式签名
//	空行
//	分组名                     ← 顶格、无冒号
//	  开关/参数 <占位>          描述（对齐到组内最长项）
//	空行
//	示例:
//	  $ 可直接复制的命令
package functions

const searchUsage = `用法: weep search <关键词> [选项]
  weep <关键词>               等价于 search <关键词>

数据源
  -d, --database <proxynova|文件>   检索源（默认 proxynova；文件支持 txt/gz/json）
  -k, --keyword <关键词>            关键词（也可作为第一个位置参数）

结果
  -n, --number <N>                  返回条数（默认 20；0 = 不限，远程上限 100）
  --start <N>                       起始偏移：远程平移窗口，本地跳过前 N 条命中
  --mask                            遮蔽口令（投屏 / 截图时使用）
  --keep-duplicates                 保留完全重复的行（默认去重）
  --fail-empty                      无命中时返回非零退出码（脚本用）

输出
  -o, --output <文件>               写入文件（.json/.txt/.csv，权限 0600）
  --format <table|json|txt|csv>     输出格式（默认按 -o 扩展名推断）
  --json                            等价于 --format json

网络
  -p, --proxy <url>                 HTTP/S/SOCKS5 代理（如 http://127.0.0.1:8080）
  --timeout <秒>                    单次请求超时（默认 15）
  --no-cache                        本次不读也不写缓存
  --fresh                           忽略旧缓存，重新请求并更新缓存

其他
  --case-sensitive                  本地匹配区分大小写
  -v, --verbose                     输出分页、缓存与判定细节
  -h, --help                        显示本帮助

说明:
  ProxyNova 公共接口对单个关键词最多返回 100 条（start+limit<=100），
  且关键词至少 4 个字符；本地文件检索没有这两个限制。
  缓存位于 ~/.weep/cache，默认 24 小时有效。

示例:
  $ weep test@example.com
  $ weep search test@example.com -n 100 -o leaks.json
  $ weep search acme.com --json
  $ weep search admin -d dumps/combo.txt -n 0
  $ weep search admin -d dumps/combo.txt.gz --mask
  $ weep search acme.com -p http://127.0.0.1:8080`

const dbUsage = `用法: weep db <stats|grep> <文件> [关键词] [选项]

动作
  stats <文件>                      统计行数、账号/口令形态、域名与重复行
  grep <文件> <关键词>              纯本地流式匹配（不联网、不写缓存）

选项
  -n, --number <N>                  grep 返回条数（默认 20；0 = 全部）
  --start <N>                       跳过前 N 条命中
  --case-sensitive                  区分大小写
  --keep-duplicates                 保留重复行
  --mask                            遮蔽口令
  --json                            以 JSON 输出
  -o, --output <文件>               写入文件（仅 grep）
  -v, --verbose                     输出扫描细节

说明:
  文件支持纯文本、gzip（按魔数识别）与 JSON（{"lines":[...]} 或裸数组）。
  两个动作都不会访问网络，适合在内网 / 离线环境核对 dump。

示例:
  $ weep db stats dumps/combo.txt
  $ weep db stats dumps/combo.json --json
  $ weep db grep dumps/combo.txt admin -n 50
  $ weep db grep dumps/combo.txt.gz acme.com -o acme.txt`

const cacheUsage = `用法: weep cache <动作>

动作
  list                              列出全部缓存（关键词 / 条数 / 拉取时间）
  show <关键词>                     查看某关键词的缓存（口令强制遮蔽）
  clear                             清空全部缓存（需确认）
  path                              打印缓存目录路径
  status                            查看缓存数量、占用与有效期

说明:
  缓存位于 ~/.weep/cache，目录 0700、文件 0600。
  仅远程检索结果会落缓存，本地文件检索始终实时读取。
  WEEP_CACHE_TTL 可按小时调整有效期（默认 24）。
  WEEP_HOME 可整体迁移运行期目录。

示例:
  $ weep cache list
  $ weep cache show test@example.com
  $ weep cache status
  $ weep cache clear`

const updateUsage = `用法: weep update [选项]

选项
  --check, -c                       只检查是否有新版本
  --version <tag>                   安装指定版本（如 v0.1.0，可省略 v）
  --force                           版本相同时强制重装
  --json                            以 JSON 输出检查结果（脚本用）
  --via-go                          用 go install 升级（go install 安装的用户）
  -h, --help                        显示本帮助

说明:
  从 GitHub Releases 下载与当前系统/架构匹配的包，校验 sha256 后原子替换。
  go install 安装的用户可加 --via-go，不依赖预编译资产。
  发布通道可用 WEEP_RELEASE_API 覆盖为镜像地址。
  升级提醒：交互终端每天最多检查一次；WEEP_NO_UPDATE_CHECK=1 关闭。

示例:
  $ weep update --check
  $ weep update
  $ weep update --json
  $ weep update --via-go`

const manUsage = `用法: weep man [页面]

参数
  [页面]                            页面名；省略时列出全部页面

可用页面
  search / db / cache / update / install

示例:
  $ weep man
  $ weep man search`

const versionUsage = `用法: weep version [--json]

输出当前版本、构建来源、提交号、平台与数据目录。

选项
  --json                            以 JSON 输出（字段稳定，适合脚本）

示例:
  $ weep version
  $ weep version --json
  $ weep --version`

const installUsage = `用法: go install github.com/NezhaCyber/weep@latest
      weep update [--check]

安装
  go install <module>@latest        安装/升级到最新版本
  go install <module>/cmd/weep@latest   同上（命令目录入口）
  Releases 资产                      手动下载对应平台包

升级
  weep update --check         只检查是否有新版本
  weep update                 下载 → 校验 sha256 → 原子替换

平台
  darwin/linux/windows/freebsd      直接可用
  Termux(android/arm64)             无 cgo、无外部依赖

示例:
  $ go install github.com/NezhaCyber/weep@latest
  $ weep update --check
  $ weep update
  $ weep man install`

const helpUsage = `用法: weep help [命令]

参数
  [命令]                            命令名；省略时显示分组总览

可用命令
  search / db / cache / update / man / version / help

示例:
  $ weep help
  $ weep help search`
