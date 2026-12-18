package model

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type ChatLog struct {
	// 字段类型，用于保存 MongoDB 的唯一标识，类似mysql的主键id
	// 消息唯一ID：区分每一条消息，类似MySQL主键；Insert自动生成，存入MongoDB时叫_id，转为JSON时叫id。
	ID bson.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`

	// 会话ID：标识哪两个人的聊天，例如用户17和18统一使用"17_18"，双方消息共用这个ID。
	ConversationID string `bson:"conversationId" json:"conversationId"`

	// 群ID：大于0表示群消息；单聊省略此字段，接收人仍使用ToUserID。
	GroupID int64 `bson:"groupId,omitempty" json:"groupId,omitempty"`

	// 发送人ID：这条消息是谁发出的。
	FromUserID int64 `bson:"fromUserId" json:"fromUserId"`

	// 接收人ID：这条消息发送给谁。
	ToUserID int64 `bson:"toUserId" json:"toUserId"`

	// 消息正文：实际发送的文字，例如"你好"。
	Content string `bson:"content" json:"content"`

	// 发送时间：服务器记录的Unix时间戳，单位为秒，用于展示消息时间。
	SentAt int64 `bson:"sentAt" json:"sentAt"`

	// 接收方已读时间，Unix秒；0表示尚未读。
	ReadAt int64 `bson:"readAt" json:"readAt"`

	UpdateAt time.Time `bson:"updateAt,omitempty" json:"updateAt,omitempty"`
	CreateAt time.Time `bson:"createAt,omitempty" json:"createAt,omitempty"`
}
