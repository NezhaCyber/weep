package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
)

// 结果缓存。
//
// 设计取舍：
//   - 只缓存远程检索结果。本地文件检索是纯流式读盘，没有网络开销，
//     缓存它只会让「文件更新了但结果没变」成为新的困惑来源；
//   - 缓存内容保留原始行（`账号:口令`），而不是解析后的结构：
//     解析规则以后可能细化，原始行保证旧缓存仍然可读；
//   - 命中缓存默认不回源，过期（24h）后才重新请求。

// cacheSchema 是缓存文件格式版本：结构变更时自增，旧文件直接忽略。
const cacheSchema = 1

// Entry 是单条缓存。
type Entry struct {
	Schema    int       `json:"schema"`
	Source    string    `json:"source"`
	Keyword   string    `json:"keyword"`
	Start     int       `json:"start"`
	Limit     int       `json:"limit"`
	Total     int       `json:"total"`
	FetchedAt time.Time `json:"fetched_at"`
	Lines     []string  `json:"lines"`
}

// EntryMeta 是 cache list 需要的最小信息。
type EntryMeta struct {
	Key       string
	Path      string
	SizeBytes int64
	Entry     Entry
}

// CacheTTL 返回缓存有效期；可用 WEEP_CACHE_TTL 按小时覆盖。
func CacheTTL() time.Duration {
	raw := strings.TrimSpace(os.Getenv(constants.ENV_CACHE_TTL_HOURS))
	if raw == "" {
		return constants.DEFAULT_CACHE_TTL_HOURS * time.Hour
	}

	hours, err := strconv.Atoi(raw)
	if err != nil || hours <= 0 {
		return constants.DEFAULT_CACHE_TTL_HOURS * time.Hour
	}

	return time.Duration(hours) * time.Hour
}

// LoadCache 读取并校验一条缓存；任何异常都按「没有缓存」处理。
func LoadCache(key string) (Entry, bool) {
	raw, err := os.ReadFile(CachePath(key))
	if err != nil {
		return Entry{}, false
	}

	var entry Entry
	if err := json.Unmarshal(raw, &entry); err != nil {
		return Entry{}, false
	}

	if entry.Schema != cacheSchema || len(entry.Lines) == 0 || entry.FetchedAt.IsZero() {
		return Entry{}, false
	}

	return entry, true
}

// IsFresh 判断缓存是否仍在有效期内。
func IsFresh(entry Entry, now time.Time) bool {
	if entry.FetchedAt.IsZero() {
		return false
	}

	return now.Sub(entry.FetchedAt) < CacheTTL()
}

// SaveCache 原子写入一条缓存。
func SaveCache(entry Entry) error {
	if _, err := EnsureRuntimeDirs(); err != nil {
		return err
	}

	entry.Schema = cacheSchema
	if entry.FetchedAt.IsZero() {
		entry.FetchedAt = time.Now().UTC()
	}

	encoded, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}

	encoded = append(encoded, '\n')

	return WriteFileAtomic(CachePath(CacheKey(entry.Source, entry.Keyword, entry.Start, entry.Limit)), encoded, constants.FILE_PERMISSION)
}

// ListCaches 返回全部缓存条目（按拉取时间倒序）。
func ListCaches() ([]EntryMeta, error) {
	directory := Runtime().Cache

	entries, err := os.ReadDir(directory)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}

		return nil, err
	}

	metas := make([]EntryMeta, 0, len(entries))

	for _, directoryEntry := range entries {
		if directoryEntry.IsDir() || !strings.HasSuffix(directoryEntry.Name(), ".json") {
			continue
		}

		path := directory + string(os.PathSeparator) + directoryEntry.Name()

		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		var entry Entry
		if err := json.Unmarshal(raw, &entry); err != nil || entry.Schema != cacheSchema {
			continue
		}

		info, err := directoryEntry.Info()
		size := int64(0)

		if err == nil {
			size = info.Size()
		}

		metas = append(metas, EntryMeta{
			Key:       strings.TrimSuffix(directoryEntry.Name(), ".json"),
			Path:      path,
			SizeBytes: size,
			Entry:     entry,
		})
	}

	sort.Slice(metas, func(left int, right int) bool {
		return metas[left].Entry.FetchedAt.After(metas[right].Entry.FetchedAt)
	})

	return metas, nil
}

// FindCachesByKeyword 返回关键词匹配的全部缓存（大小写不敏感）。
func FindCachesByKeyword(keyword string) ([]EntryMeta, error) {
	metas, err := ListCaches()
	if err != nil {
		return nil, err
	}

	matched := make([]EntryMeta, 0, len(metas))

	for _, meta := range metas {
		if strings.EqualFold(meta.Entry.Keyword, keyword) {
			matched = append(matched, meta)
		}
	}

	return matched, nil
}

// CountCaches 返回缓存条目数。
func CountCaches() int {
	metas, err := ListCaches()
	if err != nil {
		return 0
	}

	return len(metas)
}

// ClearCaches 删除全部缓存并返回删除条数。
func ClearCaches() (int, error) {
	metas, err := ListCaches()
	if err != nil {
		return 0, err
	}

	deleted := 0

	for _, meta := range metas {
		if err := os.Remove(meta.Path); err != nil {
			return deleted, fmt.Errorf("删除 %s 失败: %w", meta.Path, err)
		}

		deleted++
	}

	return deleted, nil
}

// FormatAge 把时间差压成「3 小时前 / 2 天前」这类短句。
func FormatAge(moment time.Time, now time.Time) string {
	if moment.IsZero() {
		return "未知"
	}

	elapsed := now.Sub(moment)

	switch {
	case elapsed < 0:
		return "刚刚"
	case elapsed < time.Minute:
		return fmt.Sprintf("%d 秒前", int(elapsed.Seconds()))
	case elapsed < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(elapsed.Hours()))
	default:
		return fmt.Sprintf("%d 天前", int(elapsed.Hours()/24))
	}
}
