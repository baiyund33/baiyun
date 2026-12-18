package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/connection"
	"baiyun/apps/im/ws/internal/types"
	"baiyun/apps/social/rpc/socialclient"
	"github.com/gorilla/websocket"
)

// 每次发送重新读取当前成员，不能相信浏览器提交的群成员列表。
func (l *WsConnectLogic) SendGroupMessage(fromID int64, req *types.SendMessageRequest) ([]byte, error) {
	ctx, cancel := context.WithTimeout(l.ctx, 5*time.Second)
	defer cancel()
	recipients, err := l.svcCtx.SocialRpc.GetGroupRecipients(ctx, &socialclient.GroupActorRequest{UserId: fromID, GroupId: req.GroupID})
	if err != nil {
		return nil, errors.New("无法发送群消息，请确认仍在群内且群未解散")
	}
	if recipients == nil || len(recipients.UserIds) == 0 || len(recipients.UserIds) > 100 {
		return nil, errors.New("群成员数据异常")
	}
	allowed := false
	for _, id := range recipients.UserIds {
		if id == fromID {
			allowed = true
		}
	}
	if !allowed {
		return nil, errors.New("你不是该群成员")
	}
	record := immodels.ChatLog{ConversationID: fmt.Sprintf("group_%d", req.GroupID), GroupID: req.GroupID, FromUserID: fromID, Content: req.Content, SentAt: time.Now().Unix()}
	if err = l.svcCtx.ChatLogModel.Insert(ctx, &record); err != nil {
		return nil, errors.New("保存群消息失败，请稍后重试")
	}
	message := types.ChatMessage{ID: record.ID.Hex(), Type: "group_chat", GroupID: req.GroupID, FromUserID: fromID, Content: record.Content, SentAt: record.SentAt}
	data, err := json.Marshal(message)
	if err != nil {
		return nil, errors.New("消息编码失败")
	}
	// 有界并发广播，避免一条慢连接使100位成员顺序等待。
	pushCtx, pushCancel := context.WithTimeout(l.ctx, 5*time.Second)
	defer pushCancel()
	jobs := make(chan *connection.Client)
	var workers sync.WaitGroup
	var success atomic.Int64
	for i := 0; i < 8; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for client := range jobs {
				if pushCtx.Err() != nil {
					continue
				}
				if err := client.SendContext(pushCtx, websocket.TextMessage, data); err != nil {
					if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
						_ = client.Close()
					}
				} else {
					success.Add(1)
				}
			}
		}()
	}
	seen := make(map[int64]bool)
send:
	for _, id := range recipients.UserIds {
		if id <= 0 || id == fromID || seen[id] {
			continue
		}
		seen[id] = true
		for _, client := range l.svcCtx.Connections.Get(id) {
			select {
			case jobs <- client:
			case <-pushCtx.Done():
				break send
			}
		}
	}
	close(jobs)
	workers.Wait()
	message.Delivery = "stored"
	if success.Load() > 0 {
		message.Delivery = "forwarded"
	}
	// forwarded只表示至少一个接收连接写入成功，不代表全员在线或已读。
	return json.Marshal(message)
}
