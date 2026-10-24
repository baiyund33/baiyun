package mq

import "testing"

func TestChatEvent(t *testing.T) {
	a, err := NewChatEvent(16, 17, "你好")
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewChatEvent(17, 16, "收到")
	if err != nil {
		t.Fatal(err)
	}
	if a.ConversationID != b.ConversationID {
		t.Fatal("双方应共用会话ID")
	}
	if a.ID == b.ID {
		t.Fatal("两条不同消息不应共用消息ID")
	}

	a.ConversationID = "错误会话"
	if a.Validate() == nil {
		t.Fatal("应拒绝会话ID不匹配")
	}
	if _, err := NewChatEvent(16, 16, "你好"); err == nil {
		t.Fatal("应拒绝给自己发送")
	}
}
