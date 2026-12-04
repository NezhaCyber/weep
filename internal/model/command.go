package model

// Command 是分发层解析出的子命令：名称 + 余下参数。
type Command struct {
	Name      string
	Arguments []string
}
