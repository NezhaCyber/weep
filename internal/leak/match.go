package leak

import (
	"fmt"
	"strings"

	"github.com/NezhaCyber/weep/internal/constants"
)

// 关键词匹配规则。
//
// 原版是用 `keyword.lower() in line.lower()` 扫描整行；这里保持同一语义，
// 只是把「大小写敏感」做成显式开关，并在远程查询前做长度校验：
// ProxyNova 对少于 4 个字符的查询直接返回 error 字段，与其把服务端的
// 英文报错原样抛给用户，不如在本地先拦住。

// ErrKeywordTooShort 表示关键词长度不满足远程接口要求。
var ErrKeywordTooShort = fmt.Errorf("关键词至少需要 %d 个字符（ProxyNova 接口限制）", constants.MIN_KEYWORD_LENGTH)

// ErrKeywordEmpty 表示关键词为空。
var ErrKeywordEmpty = fmt.Errorf("关键词不能为空")

// ValidateRemoteKeyword 校验远程检索的关键词。
func ValidateRemoteKeyword(keyword string) error {
	trimmed := strings.TrimSpace(keyword)
	if trimmed == "" {
		return ErrKeywordEmpty
	}

	if len([]rune(trimmed)) < constants.MIN_KEYWORD_LENGTH {
		return ErrKeywordTooShort
	}

	return nil
}

// Matches 判断一行是否命中关键词。
//
// 空关键词视为不命中：`--keyword ""` 若匹配所有行，会把整个库刷到屏幕上，
// 更像是参数错误而不是「查全部」的需求。
func Matches(line string, keyword string, caseSensitive bool) bool {
	trimmed := strings.TrimSpace(keyword)
	if trimmed == "" {
		return false
	}

	if caseSensitive {
		return strings.Contains(line, trimmed)
	}

	return strings.Contains(strings.ToLower(line), strings.ToLower(trimmed))
}
