package logic

import (
	immodels "baiyun/apps/im/models"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"baiyun/apps/im/ws/internal/types"

	"github.com/gorilla/websocket"
)

// SendChatMessage 转发消息，返回用于发送方展示的JSON。
func (l *WsConnectLogic) SendChatMessage(
	fromID int64, req *types.SendMessageRequest) ([]byte, error) {
	// 校验接收用户id和消息内容
	if err := ValidateSendMessage(fromID, req); err != nil {
		return nil, err
	}
	if req.InquiryID > 0 || req.InquiryAccountID > 0 {
		return l.sendInquiry(fromID, req)
	}
	if req.GroupID > 0 {
		if l.svcCtx.Config.InquiryOnly {
			return nil, errors.New("当前服务仅支持商品咨询")
		}
		return l.SendGroupMessage(fromID, req)
	}
	// 通过社交RPC检查聊天权限。
	if err := l.CheckChatPermission(fromID, req.ToUserID); err != nil {
		return nil, err
	}

	if l.svcCtx.Config.InquiryOnly {
		return nil, errors.New("当前服务仅支持商品咨询")
	}
	if l.svcCtx.Config.Kafka.Enabled {
		return l.publishChatMessage(fromID, req)
	}

	// 双方共用一个会话ID，不区分谁发送。
	first, second := fromID, req.ToUserID
	if first > second {
		first, second = second, first
	}

	record := immodels.ChatLog{
		ConversationID: fmt.Sprintf("%d_%d", first, second),
		FromUserID:     fromID,
		ToUserID:       req.ToUserID,
		Content:        req.Content,
		SentAt:         time.Now().Unix(),
	}

	// 保存成功后再推送，限制数据库操作等待时间。
	// 只有下方这个方法传入这个 ctx 的操作才受它的超时限制。
	ctx, cancel := context.WithTimeout(l.ctx, 5*time.Second)
	defer cancel()

	started := time.Now()
	insertErr := l.svcCtx.ChatLogModel.Insert(ctx, &record)
	l.svcCtx.Diagnostics.Observe("mongo_insert", started, insertErr != nil)
	if insertErr != nil {
		return nil, errors.New("保存消息失败，请稍后重试")
	}

	message := types.ChatMessage{
		//Insert 已把生成的 ObjectID 写回 record.ID。.Hex() 将它转换成24位十六进制字符串，方便前端使用
		ID:         record.ID.Hex(),
		Type:       "chat",
		FromUserID: record.FromUserID,
		ToUserID:   record.ToUserID,
		Content:    record.Content,
		SentAt:     record.SentAt,
	}
	// 把 Go 值序列化成 JSON,返回 ([]byte, error)。
	data, err := json.Marshal(message)
	if err != nil {
		return nil, errors.New("消息编码失败")
	}
	// 1. 找到接收人的所有在线连接，例如用户18打开的多个页面。
	targets := l.svcCtx.Connections.Get(req.ToUserID)
	successCount := 0
	// 2. 向接收人的每条连接推送同一条消息。
	for _, target := range targets {
		// Client.Send → 安全地写入该连接
		if err := target.Send(websocket.TextMessage, data); err != nil {
			// 当前连接写入失败，关闭它，继续尝试其他连接。
			_ = target.Close()
			continue
		}
		// 本条消息成功写入一条连接，计数加1。
		successCount++
	}

	// 3. 消息此前已保存；根据本次推送结果设置状态。
	message.Delivery = "stored" //已保存

	if successCount > 0 {
		message.Delivery = "forwarded"
	}
	// 返回用于发送方展示的JSON。
	// 4. 返回处理结果，由handler回复给发送人，例如用户16。
	return json.Marshal(message)
}
