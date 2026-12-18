package mq

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ChatEvent 是生产者和消费者共同遵守的消息格式。
type ChatEvent struct {
	Version        int    `json:"version"`
	ID             string `json:"id"`
	ConversationID string `json:"conversationId"`
	FromUserID     int64  `json:"fromUserId"`
	ToUserID       int64  `json:"toUserId"`
	Content        string `json:"content"`
	SentAt         int64  `json:"sentAt"`
}

func conversationID(a, b int64) string {
	if a > b {
		a, b = b, a
	}
	return fmt.Sprintf("%d_%d", a, b)
}

func NewChatEvent(fromID, toID int64, content string) (ChatEvent, error) {
	event := ChatEvent{
		Version:        1,
		ID:             bson.NewObjectID().Hex(),
		ConversationID: conversationID(fromID, toID),
		FromUserID:     fromID,
		ToUserID:       toID,
		Content:        content,
		SentAt:         time.Now().Unix(),
	}
	return event, event.Validate()
}

func (e ChatEvent) Validate() error {
	if e.Version != 1 {
		return errors.New("不支持的消息事件版本")
	}
	id, err := bson.ObjectIDFromHex(e.ID)
	if err != nil || id == bson.NilObjectID {
		return errors.New("消息ID无效")
	}
	if e.FromUserID <= 0 || e.ToUserID <= 0 ||
		e.FromUserID == e.ToUserID {
		return errors.New("消息双方用户ID无效")
	}
	if e.ConversationID != conversationID(e.FromUserID, e.ToUserID) {
		return errors.New("会话ID与消息双方不匹配")
	}
	if !utf8.ValidString(e.Content) ||
		strings.TrimSpace(e.Content) == "" ||
		utf8.RuneCountInString(e.Content) > 1000 {
		return errors.New("消息正文必须为1到1000个有效字符")
	}
	if e.SentAt <= 0 {
		return errors.New("消息时间无效")
	}
	return nil
}
