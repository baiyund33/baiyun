package types

// SendMessageRequest 是客户端发送给服务器的消息。表示通过WebSocket传输的消息
// 浏览器发给服务器的消息
// 普通单聊、群聊、商品发起、咨询回复四种目标互斥。
// 发送人ID从握手时验证的身份取得，不让浏览器自行填写。
type SendMessageRequest struct {
	InquiryAccountID int64  `json:"inquiryAccountId,omitempty"` // 买家从商品发起
	InquiryID        int64  `json:"inquiryId,omitempty"`        // 会话成员回复
	GroupID          int64  `json:"groupId,omitempty"`          // 群消息目标；与ToUserID只能填写一个。
	ToUserID         int64  `json:"toUserId"`                   //接收者的id
	Content          string `json:"content"`                    //聊天正文
}

// ChatMessage 是服务器生成发送给接收方的消息。
type ChatMessage struct {
	GroupID    int64  `json:"groupId,omitempty"`
	Delivery   string `json:"delivery,omitempty"` // stored：已保存；forwarded：已在线推送。
	ID         string `json:"id"`                 // MongoDB消息ID，唯一标识这条消息
	Type       string `json:"type"`               // 消息类型，当前聊天消息为 "chat"
	FromUserID int64  `json:"fromUserId"`         // 发送人ID
	ToUserID   int64  `json:"toUserId"`           // 接收人ID
	Content    string `json:"content"`            // 聊天正文
	SentAt     int64  `json:"sentAt"`             // 服务器记录的发送时间，Unix秒时间戳
}

// ChatPublishResult 表示发布结果，不表示数据库保存或接收方送达。
type ChatPublishResult struct {
	Type       string `json:"type"`
	Status     string `json:"status"`
	ID         string `json:"id"`
	FromUserID int64  `json:"fromUserId"`
	ToUserID   int64  `json:"toUserId"`
	Content    string `json:"content"`
	SentAt     int64  `json:"sentAt"`
	Message    string `json:"message,omitempty"`
}
