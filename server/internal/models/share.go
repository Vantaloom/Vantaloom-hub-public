package models

import "time"

// SharedConversation 是一次会话分享的**元信息**（不含正文）。
//
// 正文（紧凑转录 JSON）是一份可能几 MB 的 BLOB，只有公开分享页在渲染那一刻才
// 按 id 取；列表接口一个字节都不带它——「我分享过什么」这张表要是把每份转录都
// 拖进来，dashboard 一打开就是几十 MB。
type SharedConversation struct {
	ID     string `json:"id"`
	UserID string `json:"userId"`
	Title  string `json:"title"`
	// MachineID / ConversationID 是来源坐标（本机上传时带的），可空。
	MachineID      string `json:"machineId,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
	// ConvCount 是这次分享包含几个会话（主会话 + 子会话），Rounds 是全部会话的
	// 轮次总数，Size 是载荷字节数。三个都是**写入时算好**的：列表页要显示它们，
	// 而重新解一遍 BLOB 只为了数几轮是最贵的做法。
	ConvCount int       `json:"convCount"`
	Rounds    int       `json:"rounds"`
	Size      int       `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
	Views     int       `json:"views"`
}
