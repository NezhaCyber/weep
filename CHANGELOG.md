# Changelog

本文件记录 weep 的对外变更。格式参考 Keep a Changelog，
版本号遵循语义化版本（major.minor.patch）。

## [0.1.0] — 首个 Go 重写版本

### 新增

- **`search`**：ProxyNova COMB 公共接口与本地 dump 两种数据源。
  远程分页拉取，最多取满接口窗口 100 条；`--start` 平移窗口；
  `-n 0` 表示不限（本地全量 / 远程取满）。
- **本地数据源**：纯文本、gzip（按魔数识别）、JSON（`{"lines":[...]}` 或裸数组），
  全部流式读取，无单行长度上限；支持 `.json.gz` 组合。
- **记录解析**：只按第一个冒号切分，`admin:pa:ss` 不再被丢弃；
  无冒号的行按纯口令处理（账号列显示 `—`）。
- **去重**：默认保序去重并报告合并条数，`--keep-duplicates` 可关闭。
- **`db stats`**：行数、空行、成对/裸口令、重复行、唯一域名、最长行与 Top 域名；
  `--json` 输出稳定结构。重复行统计上限 20 万行，超过后明确标注。
- **`db grep`**：纯本地流式匹配，与 `search -d` 同一套扫描与展示。
- **结果缓存**：`~/.weep/cache`，目录 0700 / 文件 0600，默认 24 小时；
  缓存键包含 `start`/`limit`；`cache list/show/clear/path/status`。
  `cache show` 强制遮蔽口令。
- **输出格式**：表格 / JSON / CSV / TXT；`-o` 按扩展名推断并原子写入（0600）；
  `--json` / `--format csv|txt` 时 stdout 只留数据，日志与错误走 stderr。
- **隐私开关**：`--mask` 同时遮蔽口令与原始行；`source_kind` 与 `masked`
  写入 JSON，便于脚本判断。
- **`update`**：GitHub Releases 下载 + sha256 校验 + 原子替换；
  `--check` / `--json` / `--version` / `--force` / `--via-go`；
  后台每日一次升级提醒，可用 `WEEP_NO_UPDATE_CHECK=1` 关闭。
- **`man`**：search / db / cache / update / install 五份手册页经 `go:embed` 编进二进制。
- **`version --json`**：版本、构建来源、提交号、平台、数据目录与原版出处。
- **终端适配**：40 列到 200 列三档排版；非 TTY / `NO_COLOR` 自动纯文本；
  CJK 宽度按 2 列计算；管道输出不截断。
- **工程化**：Makefile（help 为默认目标）、CI（三平台 + 交叉编译 + 冒烟）、
  Release（9 平台资产 + checksums）、dependabot。

### 与原版（Python LeakSearch）的行为差异

- `admin:pa:ss` 这类记录不再丢弃；
- 本地扫描按行流式进行，进度按行报告；
- 接口错误翻译成中文可操作提示，关键词长度 / 窗口在本地先校验；
- 新增缓存、离线统计、自升级与离线手册；
- 输出新增 CSV 与 `--mask`，默认落盘权限 0600。

### 兼容

- `weep -k <关键词> -n 20 -o out.json -p <代理>` 的原版写法仍然可用；
- `-d ProxyNova` 与裸 `-d <文件>` 语义不变。
