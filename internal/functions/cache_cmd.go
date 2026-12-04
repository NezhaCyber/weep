// cache_cmd.go 实现 `weep cache`：查看与清理 ~/.weep/cache。
//
// 缓存里存的是明文口令样本，属于敏感数据。因此：
//   - 列目录只给关键词、条数与时间，不打印任何口令；
//   - show 必须遮蔽口令（连 --mask 都不需要，默认就遮蔽）；
//   - clear 需要确认，且确认文案里写明「含明文口令」。
package functions

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/leak"
	"github.com/NezhaCyber/weep/internal/storage"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// Cache 是 cache 子命令的实现。
func Cache(arguments []string) error {
	if len(arguments) == 0 {
		printUsage(cacheUsage)

		return nil
	}

	action := strings.ToLower(strings.TrimSpace(arguments[0]))

	switch action {
	case "-h", "--help", "help":
		printUsage(cacheUsage)

		return nil

	case "path":
		utilities.Info("%s", storage.Runtime().Cache)

		return nil

	case "list":
		return cacheList()

	case "show":
		if len(arguments) < 2 {
			return fmt.Errorf("用法: weep cache show <关键词>")
		}

		return cacheShow(arguments[1])

	case "clear":
		return cacheClear()

	case "status":
		return cacheStatus()

	default:
		return fmt.Errorf("未知的 cache 动作: %s\n\n%s", action, cacheUsage)
	}
}

// cacheList 用表格列出缓存条目：关键词 / 数据源 / 条数 / 拉取时间 / 状态。
func cacheList() error {
	metas, err := storage.ListCaches()
	if err != nil {
		return fmt.Errorf("读取缓存目录失败: %w", err)
	}

	if len(metas) == 0 {
		utilities.Info("缓存为空（路径: %s）", storage.Runtime().Cache)

		return nil
	}

	now := time.Now()
	rows := make([][]string, 0, len(metas))

	for _, meta := range metas {
		status := cacheStatusLabel(meta.Entry, now)

		rows = append(rows, []string{
			meta.Entry.Keyword,
			meta.Entry.Source,
			fmt.Sprintf("%d 条", len(meta.Entry.Lines)),
			meta.Entry.FetchedAt.Local().Format("2006-01-02 15:04"),
			status,
		})
	}

	utilities.ColoredTable(
		fmt.Sprintf("缓存 %d 条", len(metas)),
		[]string{"关键词", "数据源", "条数", "拉取时间", "状态"},
		[]func(string) string{utilities.Green, nil, nil, nil, utilities.Dim},
		rows,
	)

	utilities.Info2("目录 %s", utilities.Dim(storage.Runtime().Cache))

	return nil
}

// cacheShow 展示单关键词的缓存内容，口令强制遮蔽。
func cacheShow(keyword string) error {
	metas, err := storage.FindCachesByKeyword(keyword)
	if err != nil {
		return fmt.Errorf("读取缓存失败: %w", err)
	}

	if len(metas) == 0 {
		utilities.Info("没有 %q 的缓存", keyword)
		utilities.Note("列出全部缓存: %s cache list", constants.TOOL_NAME)

		return nil
	}

	// ListCaches 按拉取时间倒序，第一条即最新窗口。
	latest := metas[0]
	entry := latest.Entry

	if len(metas) > 1 {
		utilities.Note("%q 有 %d 个窗口缓存，展示最新一条", keyword, len(metas))
	}

	now := time.Now()

	utilities.Heading("缓存内容", latest.Path)

	ttl := storage.CacheTTL()
	remaining := ttl - now.Sub(entry.FetchedAt)

	remainingText := "已过期"
	if remaining > 0 {
		remainingText = "剩余 " + utilities.FormatHuman(remaining)
	}

	utilities.Block([]utilities.KeyValue{
		{Key: "关键词", Value: entry.Keyword},
		{Key: "数据源", Value: entry.Source},
		{Key: "查询窗口", Value: fmt.Sprintf("start=%d limit=%d", entry.Start, entry.Limit)},
		{Key: "数据库命中", Value: fmt.Sprintf("%s 条", utilities.FormatCount(entry.Total))},
		{Key: "缓存条数", Value: fmt.Sprintf("%d 条", len(entry.Lines))},
		{Key: "拉取时间", Value: entry.FetchedAt.Local().Format(time.RFC3339) + "（" + storage.FormatAge(entry.FetchedAt, now) + "）"},
		{Key: "有效期", Value: remainingText},
		{Key: "文件", Value: latest.Path},
	}, 2)

	records := leak.ParseLines(entry.Lines)
	rows := make([][]string, 0, len(records))

	for _, record := range records {
		rows = append(rows, []string{
			leak.DisplayUsername(record),
			leak.DisplayPassword(record, true),
		})
	}

	utilities.ColoredTable("命中记录", []string{"账号", "口令"},
		[]func(string) string{utilities.Green, utilities.Yellow}, rows)

	utilities.Info2("缓存里的口令一律遮蔽；需要原文请重新检索")

	return nil
}

// cacheClear 清空缓存并确认。
func cacheClear() error {
	count := storage.CountCaches()
	if count == 0 {
		utilities.Info("没有缓存条目")

		return nil
	}

	confirmed, err := utilities.Confirm(
		fmt.Sprintf("确认删除全部 %d 条缓存（含明文口令样本）?", count), false)
	if err != nil || !confirmed {
		utilities.Info("已取消")

		return nil
	}

	deleted, err := storage.ClearCaches()
	if err != nil {
		return fmt.Errorf("清空缓存失败: %w", err)
	}

	utilities.Success("已删除 %d 条缓存", deleted)

	return nil
}

// cacheStatus 展示缓存数量、占用与有效期策略。
func cacheStatus() error {
	metas, err := storage.ListCaches()
	if err != nil {
		return fmt.Errorf("读取缓存目录失败: %w", err)
	}

	now := time.Now()

	fresh := 0
	stale := 0
	var sizeBytes int64

	for _, meta := range metas {
		sizeBytes += meta.SizeBytes

		if storage.IsFresh(meta.Entry, now) {
			fresh++
		} else {
			stale++
		}
	}

	runtimePaths := storage.Runtime()

	ttl := storage.CacheTTL()
	ttlSource := fmt.Sprintf("默认 %d 小时", constants.DEFAULT_CACHE_TTL_HOURS)

	if override := strings.TrimSpace(os.Getenv(constants.ENV_CACHE_TTL_HOURS)); override != "" {
		ttlSource = fmt.Sprintf("%s=%s 小时", constants.ENV_CACHE_TTL_HOURS, override)
	}

	utilities.Heading("缓存状态", runtimePaths.Cache)
	utilities.Block([]utilities.KeyValue{
		{Key: "目录", Value: runtimePaths.Cache},
		{Key: "条目", Value: fmt.Sprintf("%d 条", len(metas))},
		{Key: "占用", Value: formatBytes(sizeBytes)},
		{Key: "有效期", Value: utilities.FormatHuman(ttl) + "（" + ttlSource + "）"},
		{Key: "有效", Value: fmt.Sprintf("%d 条", fresh)},
		{Key: "过期", Value: fmt.Sprintf("%d 条", stale)},
		{Key: "目录权限", Value: "0700（仅属主可读）"},
	}, 2)

	if len(metas) == 0 {
		utilities.Note("执行一次远程检索后，结果会缓存到这里")
	}

	return nil
}

// cacheStatusLabel 返回「有效 / 已过期（N 前）」的短标签。
func cacheStatusLabel(entry storage.Entry, now time.Time) string {
	if storage.IsFresh(entry, now) {
		return "有效"
	}

	return "已过期 · " + storage.FormatAge(entry.FetchedAt, now)
}
