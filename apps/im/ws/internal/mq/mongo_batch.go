package mq

import (
	"context"
	"errors"
	"fmt"
	"time"

	immodels "baiyun/apps/im/models"
	"github.com/segmentio/kafka-go"
)

type batchChatStore interface {
	InsertBatchIfAbsent(context.Context, []*immodels.ChatLog) error
}

func mongoBatchSettings(size, waitMs int) (int, time.Duration, error) {
	if size == 0 {
		size = 100
	}
	if waitMs == 0 {
		waitMs = 10
	}
	if size < 1 || size > 1000 || waitMs < 1 || waitMs > 1000 {
		return 0, 0, errors.New("MongoBatchSize必须为1至1000，MongoBatchWaitMs必须为1至1000")
	}
	return size, time.Duration(waitMs) * time.Millisecond, nil
}

// 达到数量或从首条开始的等待期限便返回，不为凑满一批无限等待。
// 将不同分区/主题的首条留给下一批，即使未来多个分区映射同worker也不混批。
func (c *Consumer) collectMongoBatch(ctx context.Context, queue <-chan kafka.Message, first kafka.Message) ([]kafka.Message, *kafka.Message, error) {
	size := c.mongoBatchSize
	if size < 1 {
		size = 1
	}
	messages := make([]kafka.Message, 0, size)
	messages = append(messages, first)
	if size == 1 {
		return messages, nil, nil
	}
	expiresAt := time.Now().Add(c.mongoBatchWait)
	deadline := time.NewTimer(c.mongoBatchWait)
	defer deadline.Stop()
	for len(messages) < size {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if !time.Now().Before(expiresAt) {
			return messages, nil, nil
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-deadline.C:
			return messages, nil, nil
		case message, ok := <-queue:
			if !ok {
				return messages, nil, nil
			}
			if message.Topic != first.Topic || message.Partition != first.Partition {
				return messages, &message, nil
			}
			messages = append(messages, message)
		}
	}
	return messages, nil, nil
}

// 批量落库全成功后逐条推送。completed仅在该条保存、推送都完成后推进。
func (c *Consumer) saveMessageBatch(ctx context.Context, messages []kafka.Message, completed func(kafka.Message) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.mongoBatchSize <= 1 {
		for _, message := range messages {
			if err := c.saveMessage(ctx, message); err != nil {
				return err
			}
			if err := completed(message); err != nil {
				return err
			}
		}
		return nil
	}
	store, ok := c.store.(batchChatStore)
	if !ok {
		return errors.New("聊天记录模型不支持批量保存")
	}
	records := make([]*immodels.ChatLog, len(messages))
	for i, message := range messages {
		if i > 0 && (message.Topic != messages[0].Topic || message.Partition != messages[0].Partition || message.Offset <= messages[i-1].Offset) {
			return errors.New("Mongo批量消息必须属于同分区且offset递增")
		}
		record, err := decodeChatRecord(message)
		if err != nil {
			return err
		}
		records[i] = record
	}
	started := time.Now()
	err := store.InsertBatchIfAbsent(ctx, records)
	c.observe("kafka_mongo_save_batch", started, err)
	if err != nil {
		return fmt.Errorf("批量保存聊天记录失败: %w", err)
	}
	for i, record := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		started = time.Now()
		err = c.forwardMessage(ctx, record)
		c.observe("kafka_forward", started, err)
		if err != nil {
			return err
		}
		if err := completed(messages[i]); err != nil {
			return err
		}
	}
	return nil
}
