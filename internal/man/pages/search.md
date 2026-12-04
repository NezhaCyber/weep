# search — 在 COMBO 库或本地 dump 里检索泄露记录

`weep search <关键词>` 查询 ProxyNova COMB（Combination Of Many Breaches）
公共接口，或读取你手里的本地 dump。关键词按「整行包含」匹配，
大小写默认不敏感：邮箱、域名、用户名、口令片段都可以。

## 数据源

| 数据源 | 写法 | 说明 |
| --- | --- | --- |
| ProxyNova | 默认，或 `-d proxynova` | 公共接口，需要联网 |
| 本地文件 | `-d dumps/combo.txt` | 纯文本、gzip、JSON 均可 |

本地文件不需要 `-d proxynova` 之外的任何开关，路径就是数据源。
gzip 按魔数识别，扩展名写成 `.txt` 也会被正确解压。

## 接口边界（很重要）

ProxyNova 的 COMBO 接口有三条硬限制，`weep` 已在本地校验：

1. 单个关键词最多返回 **100 条**（`start + limit <= 100`）；
2. 关键词至少 **4 个字符**；
3. 公共限流 **100 次 / 60 秒**，客户端翻页间隔至少 350ms。

因此 `-n 500` 不会拿到 500 条，而是被截断到 100 条并给出提示。
想覆盖更多记录，只能用 `--start` 平移窗口（0..99），或换更精确的关键词。

## 结果形态

每一行按第一个冒号切分：

- `账号:口令` → 表格两列（账号、口令）；
- 没有冒号的行（纯口令字典）→ 口令列即整行，账号列显示 `—`。

原版 LeakSearch 会丢弃「冒号数量不为 1」的行，这里改为只取第一个冒号，
`user:pa:ss` 这类口令仍然保留。

## 输出

- 默认表格：宽屏两列，窄屏自动堆叠；
- `--json`：只输出 JSON，stdout 不混入任何日志；
- `-o out.json|out.csv|out.txt`：原子写入，权限 0600；
- `--mask`：口令与原始行一起遮蔽，适合投屏与截图。

## 退出码

| 码 | 含义 |
| --- | --- |
| 0 | 成功（包括「没有命中」） |
| 1 | 参数 / 网络 / 读写失败，或 `--fail-empty` 且没有命中 |
| 2 | 用户 CTRL-C 中止 |

## 示例

```bash
weep test@example.com
weep search acme.com -n 100 -o leaks.json
weep search admin -d dumps/combo.txt.gz -n 0
weep search acme.com --json | jq '.records | length'
weep search acme.com -p socks5://127.0.0.1:1080 --fresh
```
