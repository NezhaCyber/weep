package utilities

// 度量导出。functions 包需要与表格渲染完全一致的宽度算法与终端宽度，
// 否则 help 的对齐会和 Block/Table 的输出错位。把它们包成导出函数，
// 而不是让调用方各写一份 CJK 宽度表。

// Width 返回字符串的显示宽度（CJK/全角 = 2 列，组合符 = 0 列）。
//
// 导出它是为了让 functions 包的 usage 对齐与表格渲染共用同一套算法：
// 两边各写一份 CJK 宽度表，迟早会出现「帮助对齐了、表格没对齐」。
func Width(text string) int {
	return cellWidth(text)
}
