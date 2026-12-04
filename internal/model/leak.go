package model

import "time"

// 数据源类型。Remote 走 ProxyNova 公共接口，Local 读用户自己的文件。
const (
	SourceRemote = "remote"
	SourceLocal  = "local"
)

// Record 是一条泄露记录。
//
// COMBO 导出的标准形态是 `账号:口令`（账号多为邮箱），但 LeakSearch 的
// 本地文件还常被当成「纯口令字典」使用——那种文件每行只有口令。
// 因此用 Paired 区分两种形态，而不是把没有冒号的行丢掉：
// 关键词命中口令时，这条记录本身就是有效结果。
type Record struct {
	Line     string `json:"line"`
	Username string `json:"username"`
	Password string `json:"password"`
	Paired   bool   `json:"paired"`
}

// Result 是一次检索的完整产物。
//
// Total 是数据源自报的命中总数（ProxyNova 的 count 字段）；本地文件没有
// 这个概念，本地检索时 Total = Records 的长度。-1 表示数据源没有报告。
type Result struct {
	Keyword    string    `json:"keyword"`
	Source     string    `json:"source"`
	SourceKind string    `json:"source_kind"`
	Total      int       `json:"total"`
	Records    []Record  `json:"records"`
	FetchedAt  time.Time `json:"fetched_at"`

	// 以下字段只在运行期使用，不进 JSON：它们是「怎么得到结果」的过程
	// 指标，写进导出文件反而会让产物随机器状态变化。
	ScannedLines  int           `json:"-"`
	ScannedBytes  int64         `json:"-"`
	Elapsed       time.Duration `json:"-"`
	FromCache     bool          `json:"-"`
	CacheAge      time.Duration `json:"-"`
	Truncated     bool          `json:"-"`
	DuplicateHits int           `json:"-"`
}
