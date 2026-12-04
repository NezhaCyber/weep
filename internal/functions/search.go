// search.go 实现 `weep search`：一次检索的编排层。
//
// 三条流水线对应三个编号步骤，任何一步失败都能从日志定位：
//
//	[*] 1/3  数据源        https://api.proxynova.com/comb
//	[+] 1/3  数据源        ProxyNova COMBO · 窗口 0..20  (1ms)
//	[*] 2/3  检索          最多 20 条
//	[+] 2/3  检索          10000 条记录 · 拉取 20 条 · 1 次请求  (412ms)
//	[*] 3/3  整理
//	[+] 3/3  整理          20 条  (0ms)
//
// 编排与取数分离：远程取数在 runRemoteSearch、本地扫描在 runLocalSearch，
// 两者都只负责返回 model.Result，展示与落盘统一走 finishSearch。
// 这样 `db grep` 可以复用同一套展示，而不必再写一份表格排版。
package functions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/leak"
	"github.com/NezhaCyber/weep/internal/model"
	"github.com/NezhaCyber/weep/internal/network/proxynova"
	"github.com/NezhaCyber/weep/internal/storage"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// ErrNoResults 表示没有命中；--fail-empty 时返回给分发层转成退出码 1。
var ErrNoResults = errors.New("未找到命中记录")

// searchOptions 是 search / db grep 共用的运行参数。
type searchOptions struct {
	Database string
	Keyword  string
	Number   int
	Start    int
	Output   string
	Format   string
	Proxy    string
	Timeout  time.Duration

	JSON           bool
	Mask           bool
	NoCache        bool
	Fresh          bool
	CaseSensitive  bool
	KeepDuplicates bool
	FailEmpty      bool
	Verbose        bool

	// LocalPath 非空表示走本地文件检索；为空表示走 ProxyNova。
	LocalPath string
}

// remote 判断是否远程检索。
func (o searchOptions) remote() bool {
	return o.LocalPath == ""
}

// searchValueFlags 列出必须吃掉下一个 token 的开关。
// 漏一个的后果是值被当成位置参数（关键词），因此独立成表便于核对。
var searchValueFlags = map[string]bool{
	"-d": true, "--database": true,
	"-k": true, "--keyword": true,
	"-n": true, "--number": true,
	"-o": true, "--output": true,
	"-p": true, "--proxy": true,
	"--format": true, "--timeout": true, "--start": true,
}

// Search 是 search 子命令的实现。
func Search(arguments []string) error {
	// 机器可读输出期间 stdout 只能有数据；这一步在解析前做，
	// 保证「参数写错 + --json」时错误也不会混进 stdout（见 exitOnError）。
	machine := MachineOutputRequested(arguments)
	if machine {
		utilities.SetQuiet(true)
		defer utilities.SetQuiet(false)
	}

	options, done, err := parseSearchOptions(arguments)
	if err != nil {
		return err
	}

	if done {
		return nil
	}

	plan, err := resolveOutputPlan(options)
	if err != nil {
		return err
	}

	ctx, cancel := interruptContext()
	defer cancel()

	started := time.Now()

	var result model.Result

	if options.remote() {
		result, err = runRemoteSearch(ctx, options)
	} else {
		result, err = runLocalSearch(ctx, options)
	}

	if err != nil {
		return err
	}

	result.Elapsed = time.Since(started)

	return finishSearch(result, options, plan)
}

// parseSearchOptions 解析参数并做规范化校验。
func parseSearchOptions(arguments []string) (searchOptions, bool, error) {
	options := searchOptions{
		Database: "proxynova",
		Number:   constants.DEFAULT_NUMBER,
		Timeout:  constants.DEFAULT_TIMEOUT,
	}

	flagSet := NewFlagSet("search")

	flagSet.StringVar(&options.Database, "d", "proxynova", "")
	flagSet.StringVar(&options.Database, "database", "proxynova", "")
	flagSet.StringVar(&options.Keyword, "k", "", "")
	flagSet.StringVar(&options.Keyword, "keyword", "", "")
	flagSet.IntVar(&options.Number, "n", constants.DEFAULT_NUMBER, "")
	flagSet.IntVar(&options.Number, "number", constants.DEFAULT_NUMBER, "")
	flagSet.IntVar(&options.Start, "start", 0, "")
	flagSet.StringVar(&options.Output, "o", "", "")
	flagSet.StringVar(&options.Output, "output", "", "")
	flagSet.StringVar(&options.Format, "format", "", "")
	flagSet.StringVar(&options.Proxy, "p", "", "")
	flagSet.StringVar(&options.Proxy, "proxy", "", "")
	flagSet.BoolVar(&options.JSON, "json", false, "")
	flagSet.BoolVar(&options.Mask, "mask", false, "")
	flagSet.BoolVar(&options.NoCache, "no-cache", false, "")
	flagSet.BoolVar(&options.Fresh, "fresh", false, "")
	flagSet.BoolVar(&options.CaseSensitive, "case-sensitive", false, "")
	flagSet.BoolVar(&options.KeepDuplicates, "keep-duplicates", false, "")
	flagSet.BoolVar(&options.FailEmpty, "fail-empty", false, "")
	flagSet.BoolVar(&options.Verbose, "v", false, "")
	flagSet.BoolVar(&options.Verbose, "verbose", false, "")

	timeoutSeconds := flagSet.Int("timeout", int(constants.DEFAULT_TIMEOUT/time.Second), "")

	flags, positional := SplitArguments(arguments, searchValueFlags)

	done, err := ParseFlagSet(flagSet, flags, searchUsage)
	if done {
		return options, true, err
	}

	keyword := strings.TrimSpace(options.Keyword)

	if keyword == "" && len(positional) > 0 {
		keyword = strings.TrimSpace(positional[0])
		positional = positional[1:]
	}

	if len(positional) > 0 {
		return options, false, fmt.Errorf("多余的参数: %s\n\n%s", strings.Join(positional, " "), searchUsage)
	}

	if keyword == "" {
		return options, false, fmt.Errorf("缺少关键词\n\n%s", searchUsage)
	}

	options.Keyword = keyword

	if options.Verbose {
		utilities.SetVerbose(true)
	}

	if options.Number < 0 {
		return options, false, errors.New("--number 不能为负数（0 表示不限）")
	}

	if options.Number > constants.MAX_LOCAL_RESULTS {
		return options, false, fmt.Errorf("--number 不能超过 %d", constants.MAX_LOCAL_RESULTS)
	}

	if options.Start < 0 {
		return options, false, errors.New("--start 不能为负数")
	}

	if options.remote() && options.Start >= constants.MAX_REMOTE_RESULTS {
		return options, false, fmt.Errorf("--start 必须小于 %d（ProxyNova 只暴露前 %d 条）",
			constants.MAX_REMOTE_RESULTS, constants.MAX_REMOTE_RESULTS)
	}

	options.Timeout, err = parseSeconds(*timeoutSeconds, constants.MIN_TIMEOUT, constants.MAX_TIMEOUT)
	if err != nil {
		return options, false, err
	}

	options.Proxy = resolveProxy(options.Proxy)

	if options.JSON {
		options.Format = "json"
	}

	database := strings.TrimSpace(options.Database)
	if database == "" || strings.EqualFold(database, "proxynova") {
		options.Database = "proxynova"
	} else {
		options.LocalPath = database
	}

	return options, false, nil
}

// remoteWindow 计算实际请求窗口：limit 与 start 都要落进服务端允许的范围。
func remoteWindow(options searchOptions) (limit int, start int) {
	start = options.Start

	limit = options.Number
	if limit <= 0 {
		limit = constants.MAX_REMOTE_RESULTS
	}

	if remaining := constants.MAX_REMOTE_RESULTS - start; limit > remaining {
		utilities.Note("窗口被服务端上限截断：start=%d 时最多 %d 条", start, remaining)
		limit = remaining
	}

	return limit, start
}

// runRemoteSearch 走 ProxyNova：校验 → 缓存 → 分页请求 → 解析去重。
func runRemoteSearch(ctx context.Context, options searchOptions) (model.Result, error) {
	endpoint := resolveEndpoint()
	limit, start := remoteWindow(options)

	stepSource := utilities.StepStart(1, 3, "数据源", endpoint)

	if err := leak.ValidateRemoteKeyword(options.Keyword); err != nil {
		stepSource.Fail(err.Error())

		return model.Result{}, err
	}

	stepSource.Done(fmt.Sprintf("ProxyNova COMBO · 窗口 %d..%d", start, start+limit))

	now := time.Now().UTC()

	result := model.Result{
		Keyword:    options.Keyword,
		Source:     "ProxyNova · " + endpoint,
		SourceKind: model.SourceRemote,
		Total:      -1,
		FetchedAt:  now,
	}

	stepFetch := utilities.StepStart(2, 3, "检索", fmt.Sprintf("最多 %d 条", limit))

	cacheKey := storage.CacheKey("proxynova", options.Keyword, start, limit)

	var (
		lines     []string
		cacheHit  bool
		requested int
	)

	if !options.NoCache && !options.Fresh {
		if entry, ok := storage.LoadCache(cacheKey); ok && storage.IsFresh(entry, now) {
			lines = entry.Lines
			result.Total = entry.Total
			result.FromCache = true
			result.CacheAge = now.Sub(entry.FetchedAt)
			result.FetchedAt = entry.FetchedAt
			cacheHit = true

			stepFetch.Done(fmt.Sprintf("缓存命中 · %d 条 · %s",
				len(lines), storage.FormatAge(entry.FetchedAt, now)))
			utilities.Note("缓存来自 %s，可用 --fresh 强制回源", storage.FormatAge(entry.FetchedAt, now))
		}
	}

	if !cacheHit {
		client, err := proxynova.New(proxynova.Options{
			Endpoint: endpoint,
			Timeout:  options.Timeout,
			Proxy:    options.Proxy,
			Pacing:   constants.PAGE_INTERVAL,
			Trace: func(format string, args ...any) {
				utilities.Debug(format, args...)
			},
		})
		if err != nil {
			stepFetch.Fail(err.Error())

			return result, err
		}

		fetched, err := client.Search(ctx, options.Keyword, start, limit)
		requested = fetched.Requests

		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				stepFetch.Fail("已取消")

				return result, utilities.ErrInterrupted
			}

			stepFetch.Fail(err.Error())

			return result, err
		}

		lines = fetched.Lines
		result.Total = fetched.Total

		if !options.NoCache {
			entry := storage.Entry{
				Source:  "proxynova",
				Keyword: options.Keyword,
				Start:   start,
				Limit:   limit,
				Total:   fetched.Total,
				Lines:   lines,
			}

			if err := storage.SaveCache(entry); err != nil {
				utilities.Warn("写入缓存失败: %v", err)
			}
		}

		stepFetch.Done(fmt.Sprintf("%s 条记录 · 拉取 %d 条 · %d 次请求",
			utilities.FormatCount(fetched.Total), len(lines), requested))
	}

	stepOrganize := utilities.StepStart(3, 3, "整理", "")

	records := leak.ParseLines(lines)
	duplicates := 0

	if !options.KeepDuplicates {
		records, duplicates = leak.Dedupe(records)
	}

	result.Records = records
	result.DuplicateHits = duplicates

	// 数据库里仍有更多记录时提示「本次只是窗口内的一页」。
	if result.Total > len(records) {
		result.Truncated = true
	}

	detail := fmt.Sprintf("%d 条", len(records))
	if duplicates > 0 {
		detail += fmt.Sprintf(" · 合并重复 %d 条", duplicates)
	}

	stepOrganize.Done(detail)

	return result, nil
}

// runLocalSearch 打开本地文件并流式扫描。
func runLocalSearch(ctx context.Context, options searchOptions) (model.Result, error) {
	source, err := leak.OpenSource(options.LocalPath)
	if err != nil {
		return model.Result{}, err
	}

	defer func() { _ = source.Close() }()

	stepSource := utilities.StepStart(1, 3, "数据源", options.LocalPath)
	stepSource.Done(describeSource(source))

	stepScan := utilities.StepStart(2, 3, "检索", "流式扫描")

	result, err := scanLocal(ctx, source, options, stepScan)
	if err != nil {
		stepScan.Fail(err.Error())

		return result, err
	}

	stepOrganize := utilities.StepStart(3, 3, "整理", "")

	duplicates := 0
	if !options.KeepDuplicates {
		result.Records, duplicates = leak.Dedupe(result.Records)
	}

	result.DuplicateHits = duplicates

	detail := fmt.Sprintf("%d 条", len(result.Records))
	if duplicates > 0 {
		detail += fmt.Sprintf(" · 合并重复 %d 条", duplicates)
	}

	stepOrganize.Done(detail)

	return result, nil
}

// finishSearch 统一负责「机器可读 / 人类可读」两条收尾路径。
func finishSearch(result model.Result, options searchOptions, plan outputPlan) error {
	if plan.Path != "" {
		if err := writeResultFile(result, options, plan); err != nil {
			return err
		}

		// 显式机器格式 + 写文件：stdout 保持完全干净，确认信息走 stderr。
		if plan.Machine() && plan.Explicit {
			notify("已保存 %d 条到 %s（权限 0600）", len(result.Records), plan.Path)

			if len(result.Records) == 0 && options.FailEmpty {
				return ErrNoResults
			}

			return nil
		}
	}

	if plan.Machine() && plan.Path == "" {
		if err := emitMachine(result, options, plan); err != nil {
			return err
		}

		if len(result.Records) == 0 && options.FailEmpty {
			return ErrNoResults
		}

		return nil
	}

	presentHuman(result, options, plan)

	if len(result.Records) == 0 && options.FailEmpty {
		return ErrNoResults
	}

	return nil
}

// presentHuman 输出摘要块与结果表格。
//
// 有 -o 时不再打印表格：原版 LeakSearch 保存文件后也只给一行确认；
// 屏幕上重复 100 行表格既没用，又会把保存提示顶走。
func presentHuman(result model.Result, options searchOptions, plan outputPlan) {
	utilities.Heading("检索结果", sourceLabel(result))
	utilities.Block(summaryPairs(result, options), 2)

	if len(result.Records) == 0 {
		utilities.Warn("未找到 %s 的命中记录", options.Keyword)

		// 裸关键词入口（weep <词>）让拼错的命令也可能走进远程检索：
		// 关键词不像邮箱/域名时补一句提示，避免用户以为命令不存在。
		// 本地检索不存在这个歧义，不提示。
		if result.SourceKind == model.SourceRemote && !strings.ContainsAny(options.Keyword, "@.") {
			utilities.Info2("提示: 若是命令拼写错误，运行 %s help 查看可用命令", constants.TOOL_NAME)
		}

		if plan.Path != "" {
			utilities.Info2("空结果已写入 %s", plan.Path)
		}

		return
	}

	if plan.Path == "" {
		rows := make([][]string, 0, len(result.Records))

		for _, record := range result.Records {
			rows = append(rows, []string{
				leak.DisplayUsername(record),
				leak.DisplayPassword(record, options.Mask),
			})
		}

		utilities.ColoredTable(
			fmt.Sprintf("命中记录 %d 条", len(rows)),
			[]string{"账号", "口令"},
			[]func(string) string{utilities.Green, utilities.Yellow},
			rows,
		)
	}

	if plan.Path != "" {
		notify("已保存 %d 条到 %s（权限 0600）", len(result.Records), plan.Path)
	}
}

// summaryPairs 组装摘要块。
func summaryPairs(result model.Result, options searchOptions) []utilities.KeyValue {
	pairs := []utilities.KeyValue{
		{Key: "关键词", Value: result.Keyword},
		{Key: "数据源", Value: result.Source},
	}

	switch result.SourceKind {
	case model.SourceRemote:
		total := "接口未报告"
		if result.Total >= 0 {
			total = utilities.FormatCount(result.Total) + " 条"
		}

		pairs = append(pairs, utilities.KeyValue{Key: "数据库命中", Value: total})

	case model.SourceLocal:
		matched := utilities.FormatCount(result.Total) + " 条"
		if result.Truncated {
			matched = "≥ " + utilities.FormatCount(result.Total) + " 条（提前结束）"
		}

		pairs = append(pairs,
			utilities.KeyValue{
				Key:   "扫描规模",
				Value: fmt.Sprintf("%s 行 · %s", utilities.FormatCount(result.ScannedLines), formatBytes(result.ScannedBytes)),
			},
			utilities.KeyValue{Key: "命中行数", Value: matched},
		)
	}

	returned := fmt.Sprintf("%d 条", len(result.Records))
	if result.DuplicateHits > 0 {
		returned += fmt.Sprintf("（合并重复 %d 条）", result.DuplicateHits)
	}

	if options.Start > 0 {
		if result.SourceKind == model.SourceRemote {
			pairs = append(pairs, utilities.KeyValue{
				Key:   "窗口起点",
				Value: fmt.Sprintf("start=%d（接口窗口向左平移）", options.Start),
			})
		} else {
			pairs = append(pairs, utilities.KeyValue{
				Key:   "跳过命中",
				Value: fmt.Sprintf("前 %d 条", options.Start),
			})
		}
	}

	pairs = append(pairs,
		utilities.KeyValue{Key: "本次返回", Value: returned},
		utilities.KeyValue{Key: "耗时", Value: utilities.FormatDuration(result.Elapsed)},
	)

	if options.Mask {
		pairs = append(pairs, utilities.KeyValue{Key: "口令", Value: "已按 --mask 遮蔽"})
	}

	if result.FromCache {
		pairs = append(pairs, utilities.KeyValue{
			Key:   "缓存",
			Value: "命中 · " + storage.FormatAge(result.FetchedAt, time.Now()),
		})
	}

	// 只有「窗口确实是限制因素」时才提示，否则每条结果都会拖一句
	// 正确但无用的说明。
	if result.SourceKind == model.SourceRemote {
		windowFull := options.Number == 0 || options.Number >= constants.MAX_REMOTE_RESULTS

		if windowFull && result.Total > len(result.Records) {
			pairs = append(pairs, utilities.KeyValue{
				Key: "提示",
				Value: fmt.Sprintf("已取满接口窗口 %d 条；更多记录需用 --start 平移或收窄关键词",
					constants.MAX_REMOTE_RESULTS),
			})
		}
	}

	return pairs
}

// sourceLabel 是 Heading 右侧的说明：数据源类型 + 关键词。
func sourceLabel(result model.Result) string {
	switch result.SourceKind {
	case model.SourceRemote:
		return "ProxyNova COMB · " + result.Keyword
	case model.SourceLocal:
		return "本地文件 · 离线扫描"
	default:
		return result.Keyword
	}
}

// describeSource 汇总本地文件形态，供第一个步骤展示。
func describeSource(source *leak.Source) string {
	parts := []string{strings.ToUpper(string(source.Format))}

	if source.Compressed {
		parts = append(parts, "gzip")
	}

	parts = append(parts, formatBytes(source.Size))

	return strings.Join(parts, " · ")
}
