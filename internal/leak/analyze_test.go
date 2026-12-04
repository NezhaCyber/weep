package leak

import "testing"

func TestAnalyzer(t *testing.T) {
	analyzer := NewAnalyzer()

	lines := []string{
		"alice@example.com:1",
		"bob@example.com:2",
		"alice@example.com:1", // 重复行
		"plainpassword",       // 裸口令
		"",                    // 空行
		"carol@other.net:3",
		"alice@example.com:4", // 同域名，不重复行
	}

	for _, line := range lines {
		analyzer.Add(line)
	}

	stats := analyzer.Snapshot()

	if stats.Lines != 7 {
		t.Errorf("Lines = %d，期望 7", stats.Lines)
	}

	if stats.EmptyLines != 1 {
		t.Errorf("EmptyLines = %d，期望 1", stats.EmptyLines)
	}

	if stats.PairedLines != 5 {
		t.Errorf("PairedLines = %d，期望 5", stats.PairedLines)
	}

	if stats.BareLines != 1 {
		t.Errorf("BareLines = %d，期望 1", stats.BareLines)
	}

	if stats.DuplicateLines != 1 {
		t.Errorf("DuplicateLines = %d，期望 1", stats.DuplicateLines)
	}

	if !stats.DuplicateTracked {
		t.Error("未达上限时应完整统计")
	}

	if stats.UniqueDomains != 2 {
		t.Errorf("UniqueDomains = %d，期望 2", stats.UniqueDomains)
	}

	// 重复行也是一条记录，域名计数包含它：alice 出现两次 + bob 一次 + 第 7 行一次。
	if len(stats.TopDomains) != 2 || stats.TopDomains[0].Domain != "example.com" || stats.TopDomains[0].Count != 4 {
		t.Errorf("TopDomains 错误: %+v", stats.TopDomains)
	}

	if stats.LongestLine == 0 {
		t.Error("LongestLine 未统计")
	}
}

func TestAnalyzerWithoutDomains(t *testing.T) {
	analyzer := NewAnalyzer()
	analyzer.Add("justapassword")
	analyzer.Add("another")

	stats := analyzer.Snapshot()

	if stats.UniqueDomains != 0 {
		t.Errorf("纯口令字典不应有域名: %d", stats.UniqueDomains)
	}

	if len(stats.TopDomains) != 0 {
		t.Errorf("TopDomains 应为空: %+v", stats.TopDomains)
	}
}
