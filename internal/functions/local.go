// local.go 实现本地 dump 的流式检索。
//
// 与远程路径的关键差异：
//   - 没有「命中总数」可查询，只能边扫边数；命中数达到 -n 上限就提前停，
//     此时 Total 是「至少这么多」，摘要里用 ≥ 标注，不假装扫完了；
//   - 进度按行数报告而不是百分比：文本 dump 无法预知行数，
//     算字节百分比又会被 gzip 压缩比误导；
//   - 每 2048 行检查一次 CTRL-C：本地扫描可以跑很久，
//     响应取消比省几次判断更重要。
package functions

import (
	"context"
	"fmt"
	"time"

	"github.com/NezhaCyber/weep/internal/leak"
	"github.com/NezhaCyber/weep/internal/model"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// progressInterval 是进度行刷新间隔；刷新太快反而看不清数字。
const progressInterval = 200 * time.Millisecond

// cancelCheckInterval 是检查取消信号的粒度（行）。
const cancelCheckInterval = 2048

// scanLocal 流式扫描 source，返回结果；step 用于收尾行。
func scanLocal(ctx context.Context, source *leak.Source, options searchOptions, step *utilities.Step) (model.Result, error) {
	result := model.Result{
		Keyword:    options.Keyword,
		Source:     source.Path,
		SourceKind: model.SourceLocal,
		FetchedAt:  time.Now().UTC(),
	}

	limit := options.Number

	// 捕获输出（测试 / 收集）与静默模式下不启动进度行：
	// 进度行是给人看的，混进捕获文本会污染断言。
	progress := !utilities.Quiet() && !utilities.OutputCaptured()

	records := make([]model.Record, 0, 64)

	scanned := 0
	matched := 0
	skipped := 0
	lastUpdate := time.Now()

	if progress {
		utilities.SetProgressStart()
		utilities.StartProgress("正在扫描本地文件...")
	}

	stats, err := source.ScanLines(func(line string) bool {
		scanned++

		if scanned%cancelCheckInterval == 0 {
			if ctx.Err() != nil {
				return false
			}

			if progress && time.Since(lastUpdate) >= progressInterval {
				lastUpdate = time.Now()
				utilities.UpdateLive(fmt.Sprintf("已扫描 %s 行 · 命中 %s",
					utilities.FormatCount(scanned), utilities.FormatCount(matched)))
			}
		}

		if !leak.Matches(line, options.Keyword, options.CaseSensitive) {
			return true
		}

		matched++

		// --start 在本地是「跳过前 N 条命中」，与远程的窗口偏移语义
		// 保持一致：分页拉取时不必换关键词。
		if skipped < options.Start {
			skipped++

			return true
		}

		records = append(records, leak.ParseLine(line))

		if limit > 0 && len(records) >= limit {
			return false
		}

		return true
	})

	if progress {
		utilities.StopProgress()
	}

	result.ScannedLines = stats.Lines
	result.ScannedBytes = stats.Bytes
	result.Total = matched
	result.Records = records
	result.Truncated = stats.Stopped && limit > 0 && len(records) >= limit

	if err != nil {
		return result, fmt.Errorf("扫描 %s 失败: %w", source.Path, err)
	}

	if ctx.Err() != nil {
		return result, utilities.ErrInterrupted
	}

	detail := fmt.Sprintf("扫描 %s 行 · 命中 %s 条",
		utilities.FormatCount(stats.Lines), utilities.FormatCount(matched))

	if result.Truncated {
		detail += fmt.Sprintf(" · 达到 %d 条上限提前结束", limit)
	}

	step.Done(detail)

	return result, nil
}
