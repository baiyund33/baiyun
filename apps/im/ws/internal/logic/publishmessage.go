package logic

import (
	"encoding/json"
	"errors"

	chatmq "baiyun/apps/im/ws/internal/mq"
	"baiyun/apps/im/ws/internal/types"
)

func (l *WsConnectLogic) publishChatMessage(
	fromID int64,
	req *types.SendMessageRequest,
) ([]byte, error) {
	if l.svcCtx.ChatProducer == nil {
		return nil, errors.New("Kafka生产者不可用")
	}

	// 同一条事件只生成一次ID，后续落库继续使用它。
	event, err := chatmq.NewChatEvent(
		fromID,
		req.ToUserID,
		req.Content,
	)
	if err != nil {
		return nil, err
	}

	result := types.ChatPublishResult{
		Type:       "chat_publish_result",
		Status:     "accepted",
		ID:         event.ID,
		FromUserID: event.FromUserID,
		ToUserID:   event.ToUserID,
		Content:    event.Content,
		SentAt:     event.SentAt,
	}

	// 发布前准备好响应，避免发布成功后才发现响应编码失败。
	acceptedData, err := json.Marshal(result)
	if err != nil {
		return nil, errors.New("编码消息受理结果失败")
	}

	result.Status = "unknown"
	result.Message = "受理结果尚未确认，请勿直接重复发送，请按消息ID核对历史记录"

	unknownData, err := json.Marshal(result)
	if err != nil {
		return nil, errors.New("编码消息受理结果失败")
	}

	if err := l.svcCtx.ChatProducer.Publish(l.ctx, event); err != nil {
		l.Errorf(
			"Kafka发布未获得确认，message_id=%s: %v",
			event.ID,
			err,
		)

		// 发布超时也可能已经入队，不能断言消息发送失败。
		return unknownData, nil
	}

	return acceptedData, nil
}
