# cache — 查看与清理本机缓存

远程检索的结果会缓存到 `~/.weep/cache`，默认有效期 24 小时。
本地文件检索**不写缓存**：文件随时可能更新，缓存只会制造
「结果没变」的困惑。

## 动作

| 动作 | 说明 |
| --- | --- |
| `cache list` | 列出关键词、数据源、条数、拉取时间与状态 |
| `cache show <关键词>` | 查看某个关键词的缓存内容（口令强制遮蔽） |
| `cache clear` | 清空全部缓存（需确认） |
| `cache path` | 打印缓存目录 |
| `cache status` | 条目数、占用、有效期与有效/过期分布 |

## 安全约定

- 目录权限 `0700`、文件权限 `0600`；
- `list` 不打印任何口令；
- `show` 一律遮蔽口令，连 `--mask` 都不需要；
- `clear` 的确认文案明确写出「含明文口令样本」。

## 缓存键

缓存键 = 数据源 + 关键词 + start + limit 的哈希。同一个词换窗口
（`--start` / `-n`）会得到不同缓存，避免「看起来查了其实拿到旧窗口」。

## 环境变量

| 变量 | 作用 |
| --- | --- |
| `WEEP_HOME` | 迁移整个运行期目录 |
| `WEEP_CACHE_TTL` | 有效期（小时，默认 24） |
| `WEEP_PROXY` | 默认代理（等价 `-p`） |

## 示例

```bash
weep cache list
weep cache show test@example.com
weep cache status
weep cache clear
```
