# db — 本地 dump 的离线统计与检索

`weep db` 只处理本地文件，**不发起任何网络请求**。适合两类场景：
拿到一份可疑 dump 先做体检（`stats`），再按关键词定位（`grep`）。

## stats

```
weep db stats <文件> [--json]
```

输出：行数、空行、成对记录（`账号:口令`）、裸口令（无冒号）、
重复行、唯一邮箱域名、最长行，以及出现次数最多的 8 个域名。

重复行统计用 64 位哈希集合，最多跟踪 20 万行；超过上限后停止统计，
输出会明确写「未完整统计」，而不是给出偏小的数字。

## grep

```
weep db grep <文件> <关键词> [选项]
```

行为与 `search -d <文件>` 一致：流式扫描、默认去重、命中数达到
`-n` 上限即停。`-n 0` 表示扫完整个文件。

## 支持的文件形态

| 形态 | 说明 |
| --- | --- |
| 纯文本 | 每行一条记录 |
| gzip | 按魔数识别，`.txt` / `.gz` 均可 |
| JSON | `{"lines": [...]}` 或裸数组 `["..."]` |

JSON 用流式 Decoder 读取，不会把整个文件加载进内存。

## 内存与耗时

扫描按行流式进行，内存占用与文件大小无关；进度按「已扫描行数」报告。
一行长度没有上限（不使用 bufio.Scanner 的 64KB 限制）。

## 示例

```bash
weep db stats dumps/combo.txt
weep db stats dumps/combo.json --json
weep db grep dumps/combo.txt admin -n 50
weep db grep dumps/combo.txt.gz acme.com -o acme.txt --mask
```
