// db.go 实现 `weep db`：本地 dump 的离线分析。
//
// 两个动作覆盖两种需求：
//
//	stats  先看清手里到底是什么：多少行、成对还是裸口令、都有哪些域名；
//	grep   不联网地做一次检索，行为与 search -d <文件> 完全一致。
//
// 离线动作放在 db 而不是塞进 search 的理由：search 的语义是「查泄露库」，
// 而这里的输入是用户自己持有的可疑 dump，两者在授权与数据处理上
// 应当分开说明（README 里也按这个边界写）。
package functions

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
	"github.com/NezhaCyber/weep/internal/leak"
	"github.com/NezhaCyber/weep/internal/utilities"
)

// Database 是 db 子命令的实现。
func Database(arguments []string) error {
	if len(arguments) == 0 {
		printUsage(dbUsage)

		return nil
	}

	action := strings.ToLower(strings.TrimSpace(arguments[0]))

	switch action {
	case "-h", "--help", "help":
		printUsage(dbUsage)

		return nil

	case "stats":
		return dbStats(arguments[1:])

	case "grep":
		return dbGrep(arguments[1:])

	default:
		return fmt.Errorf("未知的 db 动作: %s\n\n%s", action, dbUsage)
	}
}

// dbStatsReport 是 `db stats --json` 的输出结构。
type dbStatsReport struct {
	File             string         `json:"file"`
	SizeBytes        int64          `json:"size_bytes"`
	Format           string         `json:"format"`
	Compressed       bool           `json:"compressed"`
	Lines            int            `json:"lines"`
	EmptyLines       int            `json:"empty_lines"`
	PairedLines      int            `json:"paired_lines"`
	BareLines        int            `json:"bare_lines"`
	DuplicateLines   int            `json:"duplicate_lines"`
	DuplicateTracked bool           `json:"duplicate_tracked"`
	UniqueDomains    int            `json:"unique_domains"`
	LongestLine      int            `json:"longest_line"`
	TopDomains       []domainReport `json:"top_domains"`
}

type domainReport struct {
	Domain string `json:"domain"`
	Count  int    `json:"count"`
}

// dbStats 是 `db stats` 的实现。
func dbStats(arguments []string) error {
	machine := MachineOutputRequested(arguments)
	if machine {
		utilities.SetQuiet(true)
		defer utilities.SetQuiet(false)
	}

	flagSet := NewFlagSet("db stats")

	jsonOutput := false
	verbose := false

	flagSet.BoolVar(&jsonOutput, "json", false, "")
	flagSet.BoolVar(&verbose, "v", false, "")
	flagSet.BoolVar(&verbose, "verbose", false, "")

	flags, positional := SplitArguments(arguments, nil)

	done, err := ParseFlagSet(flagSet, flags, dbUsage)
	if done {
		return err
	}

	if verbose {
		utilities.SetVerbose(true)
	}

	if len(positional) < 1 {
		return fmt.Errorf("缺少文件参数\n\n%s", dbUsage)
	}

	if len(positional) > 1 {
		return fmt.Errorf("多余的参数: %s\n\n用法: weep db stats <文件> [--json]",
			strings.Join(positional[1:], " "))
	}

	path := positional[0]

	source, err := leak.OpenSource(path)
	if err != nil {
		return err
	}

	defer func() { _ = source.Close() }()

	ctx, cancel := interruptContext()
	defer cancel()

	stepSource := utilities.StepStart(1, 2, "数据源", path)
	stepSource.Done(describeSource(source))

	stepScan := utilities.StepStart(2, 2, "统计", "流式扫描")

	analyzer := leak.NewAnalyzer()

	var (
		scanned      int
		lastUpdate   = time.Now()
		showProgress = !utilities.Quiet() && !utilities.OutputCaptured()
	)

	if showProgress {
		utilities.SetProgressStart()
		utilities.StartProgress("正在统计本地文件...")
	}

	stats, err := source.ScanLines(func(line string) bool {
		scanned++

		if scanned%cancelCheckInterval == 0 && ctx.Err() != nil {
			return false
		}

		analyzer.Add(line)

		if showProgress && time.Since(lastUpdate) >= progressInterval {
			lastUpdate = time.Now()
			utilities.UpdateLive(fmt.Sprintf("已统计 %s 行", utilities.FormatCount(scanned)))
		}

		return true
	})

	if showProgress {
		utilities.StopProgress()
	}

	if err != nil {
		stepScan.Fail(err.Error())

		return fmt.Errorf("统计 %s 失败: %w", path, err)
	}

	if ctx.Err() != nil {
		stepScan.Fail("已取消")

		return utilities.ErrInterrupted
	}

	snapshot := analyzer.Snapshot()

	stepScan.Done(fmt.Sprintf("%s 行 · %s", utilities.FormatCount(stats.Lines), formatBytes(source.Size)))

	report := dbStatsReport{
		File:             source.Path,
		SizeBytes:        source.Size,
		Format:           string(source.Format),
		Compressed:       source.Compressed,
		Lines:            snapshot.Lines,
		EmptyLines:       snapshot.EmptyLines,
		PairedLines:      snapshot.PairedLines,
		BareLines:        snapshot.BareLines,
		DuplicateLines:   snapshot.DuplicateLines,
		DuplicateTracked: snapshot.DuplicateTracked,
		UniqueDomains:    snapshot.UniqueDomains,
		LongestLine:      snapshot.LongestLine,
		TopDomains:       make([]domainReport, 0, len(snapshot.TopDomains)),
	}

	for _, domain := range snapshot.TopDomains {
		report.TopDomains = append(report.TopDomains, domainReport{Domain: domain.Domain, Count: domain.Count})
	}

	if jsonOutput {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}

		utilities.WriteData(string(encoded) + "\n")

		return nil
	}

	presentStats(report)

	return nil
}

// presentStats 输出统计块与 Top 域名表。
func presentStats(report dbStatsReport) {
	utilities.Heading("本地库统计", report.File)

	format := strings.ToUpper(report.Format)
	if report.Compressed {
		format += " · gzip"
	}

	duplicates := fmt.Sprintf("%s 行", utilities.FormatCount(report.DuplicateLines))
	if !report.DuplicateTracked {
		duplicates += "（超过统计上限，未完整统计）"
	}

	utilities.Block([]utilities.KeyValue{
		{Key: "文件", Value: report.File},
		{Key: "大小", Value: formatBytes(report.SizeBytes)},
		{Key: "格式", Value: format},
		{Key: "行数", Value: utilities.FormatCount(report.Lines)},
		{Key: "空行", Value: utilities.FormatCount(report.EmptyLines)},
		{Key: "成对记录", Value: fmt.Sprintf("%s（账号:口令）", utilities.FormatCount(report.PairedLines))},
		{Key: "裸口令", Value: fmt.Sprintf("%s（无冒号）", utilities.FormatCount(report.BareLines))},
		{Key: "重复行", Value: duplicates},
		{Key: "唯一域名", Value: utilities.FormatCount(report.UniqueDomains)},
		{Key: "最长行", Value: fmt.Sprintf("%d 字节", report.LongestLine)},
	}, 2)

	if len(report.TopDomains) == 0 {
		utilities.Note("没有可统计的邮箱域名（文件可能是纯口令字典）")

		return
	}

	rows := make([][]string, 0, len(report.TopDomains))
	for _, domain := range report.TopDomains {
		rows = append(rows, []string{domain.Domain, utilities.FormatCount(domain.Count)})
	}

	utilities.ColoredTable("Top 域名", []string{"域名", "出现次数"},
		[]func(string) string{utilities.Green, utilities.Yellow}, rows)
}

// grepValueFlags 是 db grep 会吃掉值的开关。
var grepValueFlags = map[string]bool{
	"-n": true, "--number": true,
	"--start":  true,
	"-o":       true,
	"--output": true,
	"--format": true,
}

// dbGrep 是 `db grep` 的实现：与 search 共用扫描与展示。
func dbGrep(arguments []string) error {
	machine := MachineOutputRequested(arguments)
	if machine {
		utilities.SetQuiet(true)
		defer utilities.SetQuiet(false)
	}

	options := searchOptions{
		Number: constants.DEFAULT_NUMBER,
	}

	flagSet := NewFlagSet("db grep")

	flagSet.IntVar(&options.Number, "n", constants.DEFAULT_NUMBER, "")
	flagSet.IntVar(&options.Number, "number", constants.DEFAULT_NUMBER, "")
	flagSet.IntVar(&options.Start, "start", 0, "")
	flagSet.StringVar(&options.Output, "o", "", "")
	flagSet.StringVar(&options.Output, "output", "", "")
	flagSet.StringVar(&options.Format, "format", "", "")
	flagSet.BoolVar(&options.JSON, "json", false, "")
	flagSet.BoolVar(&options.Mask, "mask", false, "")
	flagSet.BoolVar(&options.CaseSensitive, "case-sensitive", false, "")
	flagSet.BoolVar(&options.KeepDuplicates, "keep-duplicates", false, "")
	flagSet.BoolVar(&options.FailEmpty, "fail-empty", false, "")
	flagSet.BoolVar(&options.Verbose, "v", false, "")
	flagSet.BoolVar(&options.Verbose, "verbose", false, "")

	flags, positional := SplitArguments(arguments, grepValueFlags)

	done, err := ParseFlagSet(flagSet, flags, dbUsage)
	if done {
		return err
	}

	if options.Verbose {
		utilities.SetVerbose(true)
	}

	if len(positional) < 2 {
		return fmt.Errorf("缺少参数\n\n用法: weep db grep <文件> <关键词> [选项]\n\n%s", dbUsage)
	}

	if len(positional) > 2 {
		return fmt.Errorf("多余的参数: %s\n\n%s", strings.Join(positional[2:], " "), dbUsage)
	}

	options.LocalPath = positional[0]
	options.Keyword = positional[1]
	options.Database = positional[0]

	if err := validateGrepOptions(&options); err != nil {
		return err
	}

	plan, err := resolveOutputPlan(options)
	if err != nil {
		return err
	}

	ctx, cancel := interruptContext()
	defer cancel()

	started := time.Now()

	result, err := runLocalSearch(ctx, options)
	if err != nil {
		return err
	}

	result.Elapsed = time.Since(started)

	return finishSearch(result, options, plan)
}

// validateGrepOptions 校验数值参数，与 search 的口径保持一致。
func validateGrepOptions(options *searchOptions) error {
	if options.Number < 0 {
		return errors.New("--number 不能为负数（0 表示不限）")
	}

	if options.Number > constants.MAX_LOCAL_RESULTS {
		return fmt.Errorf("--number 不能超过 %d", constants.MAX_LOCAL_RESULTS)
	}

	if options.Start < 0 {
		return errors.New("--start 不能为负数")
	}

	if options.JSON {
		options.Format = "json"
	}

	return nil
}
