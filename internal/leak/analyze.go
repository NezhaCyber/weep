package leak

import (
	"hash/fnv"
	"sort"
	"strings"
)

// Analyzer 汇总本地库的静态特征，供 `db stats` 使用。
//
// 内存约束：重复行统计需要保存已见行的指纹。对 4GB 级别的 dump
// 全量保存不可行（每行一个 string 会超过文件本身的内存占用），
// 因此只保留 64 位哈希并设上限；超过上限后停止统计重复，
// 在输出里明确标注「未完整统计」，而不是悄悄给出偏小的数字。
const duplicateTrackingLimit = 200_000

// DomainCount 是一个域名及其出现次数。
type DomainCount struct {
	Domain string
	Count  int
}

// Stats 是本地库的静态分析结果。
type Stats struct {
	Lines            int
	EmptyLines       int
	PairedLines      int
	BareLines        int
	DuplicateLines   int
	DuplicateTracked bool
	UniqueDomains    int
	LongestLine      int
	TopDomains       []DomainCount
}

// Analyzer 是流式的统计累加器；Add 每行调用一次。
type Analyzer struct {
	lines      int
	empty      int
	paired     int
	bare       int
	duplicates int
	longest    int

	// tracked 为 false 时表示哈希集合已达上限，重复统计不再完整。
	tracked bool

	seen    map[uint64]struct{}
	domains map[string]int
}

// NewAnalyzer 创建分析器。
func NewAnalyzer() *Analyzer {
	return &Analyzer{
		tracked: true,
		seen:    make(map[uint64]struct{}, 1024),
		domains: make(map[string]int, 256),
	}
}

// Add 叠加一行。
func (a *Analyzer) Add(line string) {
	a.lines++

	if len(line) > a.longest {
		a.longest = len(line)
	}

	if strings.TrimSpace(line) == "" {
		a.empty++

		return
	}

	record := ParseLine(line)

	if record.Paired {
		a.paired++

		if domain := Domain(record); domain != "" {
			a.domains[domain]++
		}
	} else {
		a.bare++
	}

	a.trackDuplicate(line)
}

// trackDuplicate 用 64 位哈希记录已见行。
func (a *Analyzer) trackDuplicate(line string) {
	if !a.tracked {
		return
	}

	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(line))

	fingerprint := hasher.Sum64()

	if _, exists := a.seen[fingerprint]; exists {
		a.duplicates++

		return
	}

	if len(a.seen) >= duplicateTrackingLimit {
		a.tracked = false

		return
	}

	a.seen[fingerprint] = struct{}{}
}

// Snapshot 返回当前统计。
func (a *Analyzer) Snapshot() Stats {
	top := make([]DomainCount, 0, len(a.domains))
	for domain, count := range a.domains {
		top = append(top, DomainCount{Domain: domain, Count: count})
	}

	sort.Slice(top, func(left int, right int) bool {
		if top[left].Count != top[right].Count {
			return top[left].Count > top[right].Count
		}

		return top[left].Domain < top[right].Domain
	})

	const topLimit = 8
	if len(top) > topLimit {
		top = top[:topLimit]
	}

	return Stats{
		Lines:            a.lines,
		EmptyLines:       a.empty,
		PairedLines:      a.paired,
		BareLines:        a.bare,
		DuplicateLines:   a.duplicates,
		DuplicateTracked: a.tracked,
		UniqueDomains:    len(a.domains),
		LongestLine:      a.longest,
		TopDomains:       top,
	}
}
