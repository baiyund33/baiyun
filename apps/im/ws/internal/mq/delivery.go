package mq

import (
	"context"
	"encoding/json"
	"fmt"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/types"

	"github.com/gorilla/websocket"
)

func (c *Consumer) forwardMessage(
	ctx context.Context,
	record *immodels.ChatLog,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	message := types.ChatMessage{
		ID:         record.ID.Hex(),
		Type:       "chat",
		Delivery:   "stored",
		FromUserID: record.FromUserID,
		ToUserID:   record.ToUserID,
		Content:    record.Content,
		SentAt:     record.SentAt,
	}

	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("编码接收方消息失败: %w", err)
	}

	// 先向接收人的在线连接推送。
	successCount, err := c.sendToUser(
		ctx,
		record.ToUserID,
		data,
	)
	if err != nil {
		return err
	}

	// forwarded仅表示至少一条接收方连接写入成功。
	if successCount > 0 {
		message.Delivery = "forwarded"
	}

	result, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("编码发送方保存结果失败: %w", err)
	}

	// 再通知发送人的在线连接，消息已经保存。
	_, err = c.sendToUser(
		ctx,
		record.FromUserID,
		result,
	)
	return err
}

// sendToUser向用户当前所有在线连接发送数据。
// 返回网络写入成功的连接数，不代表客户端确认收到。
func (c *Consumer) sendToUser(
	ctx context.Context,
	userID int64,
	data []byte,
) (int, error) {
	successCount := 0
	targets := c.connections.Get(userID)

	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return successCount, err
		}

		if err := target.SendContext(
			ctx,
			websocket.TextMessage,
			data,
		); err != nil {
			_ = target.Close()

			if ctx.Err() != nil {
				return successCount, ctx.Err()
			}

			// 失效连接关闭后，继续尝试其他连接。
			continue
		}

		successCount++
	}

	return successCount, ctx.Err()
}
