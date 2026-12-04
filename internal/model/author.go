package model

// Developer 是 version 输出与署名用的开发者信息。
//
// Weixin 字段沿用团队既有工具（pwncamera / wifisec）的字段名，
// 跨工具共用同一份元数据，脚本解析 version 输出时不必按工具分支。
type Developer struct {
	Id           *int   `json:"id"`
	Name         string `json:"name"`
	Organisation string `json:"organisation"`
	Email        string `json:"email"`
	Weixin       string `json:"weixin"`
	Version      string `json:"version"`
	ProjectUrl   string `json:"projectUrl"`
	SessionId    string `json:"sessionId"`
}
