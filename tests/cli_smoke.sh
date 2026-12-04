#!/bin/bash
# CLI 冒烟测试：覆盖帮助分派、参数校验、本地检索、统计与缓存的端到端行为。
# 用法：./tests/cli_smoke.sh [二进制路径]
# 默认用 build/weep；在 CI 或本地 `make build` 后运行。
#
# 约定：
#   - 所有命令都跑在临时 WEEP_HOME 里，不碰开发者真实缓存；
#   - NO_COLOR=1，断言只看纯文本；
#   - 不访问网络：短关键词与本地文件路径足以覆盖全部分支。

set +e

BIN="${1:-./build/weep}"
TMP_ROOT="$(mktemp -d)"
export WEEP_HOME="$TMP_ROOT/home"
export WEEP_NO_UPDATE_CHECK=1
export NO_COLOR=1

FIXTURE="$TMP_ROOT/combo.txt"
printf '%s\n' \
  "alice@acme.com:Secret1" \
  "bob@acme.com:Secret2" \
  "admin:pa:ss" \
  "plainpassword" \
  "carol@other.net:hunter2" > "$FIXTURE"

if [ ! -x "$BIN" ]; then
  echo "找不到可执行文件：$BIN（先 make build）"
  exit 1
fi

failures=0

check() {
  local name="$1"
  local expected="$2"
  shift 2

  local output
  output="$("$@" 2>&1)"

  if printf '%s' "$output" | grep -Fq -e "$expected"; then
    printf '  \033[32m✓\033[0m %s\n' "$name"
  else
    failures=$((failures + 1))
    printf '  \033[31m✗\033[0m %s\n    期望包含: %s\n    实际输出: %s\n' "$name" "$expected" "$output"
  fi
}

check_exit() {
  local name="$1"
  local expected="$2"
  local output
  shift 2

  output="$("$@" 2>&1)"
  local code=$?

  if [ "$code" -eq "$expected" ]; then
    printf '  \033[32m✓\033[0m %s (exit %d)\n' "$name" "$code"
  else
    failures=$((failures + 1))
    printf '  \033[31m✗\033[0m %s\n    期望退出码: %d 实际: %d\n    输出: %s\n' "$name" "$expected" "$code" "$output"
  fi
}

echo "二进制: $BIN"

echo "帮助与版本"
check "bare 运行输出用法" "用法" "$BIN"
check "help 输出分组" "检索" "$BIN" help
check "help 输出本地数据分组" "本地数据" "$BIN" help
check "help search 输出开关" "--json" "$BIN" help search
check "help db 输出动作" "stats" "$BIN" help db
check "help cache 输出动作" "clear" "$BIN" help cache
check "help update 输出 --via-go" "--via-go" "$BIN" help update
check "help install 输出 go install" "go install" "$BIN" help install
check "version 输出平台" "平台" "$BIN" version
check "version --json 输出结构" '"version"' "$BIN" version --json
check "全局 --version 输出版本" "版本" "$BIN" --version
check "全局 -h 输出总览" "数据与维护" "$BIN" -h
check "version 非法参数" "未知参数" "$BIN" version --bogus

echo "参数校验"
check "search 缺关键词" "缺少关键词" "$BIN" search
check "远程关键词过短" "至少需要 4 个字符" "$BIN" search abc
check "search 负数条数" "不能为负数" "$BIN" search acme -n -1
check "search 超时下限" "超时必须在" "$BIN" search acme --timeout 0
check "search 远程窗口越界" "必须小于 100" "$BIN" search acme --start 100
check "db 未知动作" "未知的 db 动作" "$BIN" db bogus
check "db stats 缺文件" "缺少文件参数" "$BIN" db stats
check "db stats 多余参数" "多余的参数" "$BIN" db stats "$FIXTURE" extra
check "db grep 缺参数" "缺少参数" "$BIN" db grep "$FIXTURE"
check "help 未知主题" "没有" "$BIN" help nosuch
check "cache 未知动作" "未知的 cache 动作" "$BIN" cache bogus
check "cache show 缺关键词" "cache show" "$BIN" cache show

echo "本地检索"
check "本地检索命中" "alice@acme.com" "$BIN" search acme.com -d "$FIXTURE"
check "本地检索口令含冒号" "pa:ss" "$BIN" search admin -d "$FIXTURE"
check "本地检索裸口令" "plainpassword" "$BIN" search plainpass -d "$FIXTURE"
check "本地检索区分大小写" "Secret1" "$BIN" search Secret -d "$FIXTURE" --case-sensitive
check "本地检索大小写不敏感默认" "Secret1" "$BIN" search secret -d "$FIXTURE"
check "条数上限与提前结束" "提前结束" "$BIN" search acme.com -d "$FIXTURE" -n 1
check "遮蔽口令" "S*****" "$BIN" search Secret1 -d "$FIXTURE" --mask
check "--json 输出纯 JSON" '"source_kind": "local"' "$BIN" search acme.com -d "$FIXTURE" --json
check "csv 输出表头" "line,username,password,paired" "$BIN" search acme.com -d "$FIXTURE" --format csv
check "json 无命中仍合法" '"returned": 0' "$BIN" search zzznothing -d "$FIXTURE" --json
check_exit "--fail-empty 退出码" 1 "$BIN" search zzznothing -d "$FIXTURE" --fail-empty
check_exit "正常检索退出码" 0 "$BIN" search acme.com -d "$FIXTURE"

OUT_JSON="$TMP_ROOT/leaks.json"
"$BIN" search acme.com -d "$FIXTURE" -o "$OUT_JSON" >/dev/null 2>&1
if [ -s "$OUT_JSON" ] && grep -Fq '"records"' "$OUT_JSON"; then
  printf '  \033[32m✓\033[0m -o 写出 JSON 文件\n'
else
  failures=$((failures + 1))
  printf '  \033[31m✗\033[0m -o 写出 JSON 文件\n'
fi

if [ "$(uname)" = "Darwin" ] || [ "$(uname)" = "Linux" ]; then
  PERMS="$(ls -l "$OUT_JSON" | cut -d' ' -f1)"
  case "$PERMS" in
    -rw-------*) printf '  \033[32m✓\033[0m 输出文件权限 0600\n' ;;
    *) failures=$((failures + 1)); printf '  \033[31m✗\033[0m 输出文件权限 0600（实际 %s）\n' "$PERMS" ;;
  esac
fi

echo "本地统计"
check "stats 输出统计块" "成对记录" "$BIN" db stats "$FIXTURE"
check "stats 输出域名" "acme.com" "$BIN" db stats "$FIXTURE"
check "stats 裸口令计数" "裸口令" "$BIN" db stats "$FIXTURE"
check "stats --json 输出结构" '"paired_lines"' "$BIN" db stats "$FIXTURE" --json
check "grep 命中" "carol@other.net" "$BIN" db grep "$FIXTURE" other.net
check "grep 遮蔽" "h******" "$BIN" db grep "$FIXTURE" hunter2 --mask
check "不存在的文件" "不存在" "$BIN" db stats "$TMP_ROOT/missing.txt"

echo "缓存与手册"
check "cache path 输出目录" "cache" "$BIN" cache path
check "cache list 空缓存" "缓存为空" "$BIN" cache list
check "cache status 显示有效期" "有效期" "$BIN" cache status
check "cache show 无缓存" "没有" "$BIN" cache show acme.com
check "cache clear 空缓存" "没有缓存条目" "$BIN" cache clear
check "man 列出手册页" "install" "$BIN" man
check "man search 输出正文" "ProxyNova" "$BIN" man search
check "man 未知页面" "没有" "$BIN" man nosuch

echo "机器可读输出边界"
JSON_STDOUT="$("$BIN" search acme.com -d "$FIXTURE" --json 2>/dev/null)"
if printf '%s' "$JSON_STDOUT" | head -c 1 | grep -q '{'; then
  printf '  \033[32m✓\033[0m --json stdout 以 { 开头\n'
else
  failures=$((failures + 1))
  printf '  \033[31m✗\033[0m --json stdout 以 { 开头（实际: %.40s）\n' "$JSON_STDOUT"
fi

echo
if [ "$failures" -eq 0 ]; then
  printf '\033[32m全部通过\033[0m\n'
  rm -rf "$TMP_ROOT"
  exit 0
fi

printf '\033[31m%d 项失败\033[0m\n' "$failures"
rm -rf "$TMP_ROOT"
exit 1
