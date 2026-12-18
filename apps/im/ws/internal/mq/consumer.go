package mq

import (
	"baiyun/apps/im/ws/internal/connection"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/config"
	"baiyun/pkg/chatdiag"

	"github.com/segmentio/kafka-go"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// 只声明消费者实际需要的数据访问方法。
type chatStore interface {
	InsertIfAbsent(context.Context, *immodels.ChatLog) (bool, error)
}

type consumerReader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
	Close() error
}

type latencyObserver interface {
	Observe(string, time.Time, bool)
}

type Consumer struct {
	reader         consumerReader
	store          chatStore
	connections    *connection.Manager
	diagnostics    latencyObserver
	mongoBatchSize int
	mongoBatchWait time.Duration
}

// SetDiagnostics必须在Run启动前调用，运行中不替换统计器。
// 生命周期由WS入口统一管理，消费者只记录已完成的操作。
func (c *Consumer) SetDiagnostics(diagnostics *chatdiag.Collector) {
	if c != nil {
		c.diagnostics = diagnostics
	}
}

func (c *Consumer) observe(name string, start time.Time, err error) {
	if c.diagnostics != nil {
		c.diagnostics.Observe(name, start, err != nil)
	}
}

func NewConsumer(c config.KafkaConfig, store chatStore, connections *connection.Manager) (*Consumer, error) {
	if !c.Enabled {
		return nil, nil
	}

	if len(c.Brokers) == 0 {
		return nil, errors.New("Kafka Brokers不能为空")
	}
	for _, broker := range c.Brokers {
		if strings.TrimSpace(broker) == "" {
			return nil, errors.New("Kafka Broker地址不能为空")
		}
	}
	if strings.TrimSpace(c.Topic) == "" {
		return nil, errors.New("Kafka Topic不能为空")
	}
	if strings.TrimSpace(c.GroupID) == "" {
		return nil, errors.New("Kafka GroupID不能为空")
	}
	if store == nil {
		return nil, errors.New("聊天记录模型不能为空")
	}

	if connections == nil {
		return nil, errors.New("在线连接管理器不能为空")
	}
	batchSize, batchWait, err := mongoBatchSettings(c.MongoBatchSize, c.MongoBatchWaitMs)
	if err != nil {
		return nil, err
	}
	if batchSize > 1 {
		if _, ok := store.(batchChatStore); !ok {
			return nil, errors.New("聊天记录模型不支持批量保存")
		}
	}
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: c.Brokers,
		Topic:   c.Topic,
		GroupID: c.GroupID,

		MinBytes: 1,       // 表示希望一次拉取至少有 1 字节
		MaxBytes: 1 << 20, // << 是左移运算：表示一次拉取响应的数据量上限目标为 1 MiB，用于控制批次大小和内存开销

		// 0表示同步提交，CommitMessages返回后才知道提交结果。
		CommitInterval: 0,

		// 仅在消费组尚无已提交位置时，从最早的消息开始。
		StartOffset: kafka.FirstOffset,
	})

	return &Consumer{
		reader:         reader,
		store:          store,
		connections:    connections,
		mongoBatchSize: batchSize,
		mongoBatchWait: batchWait,
	}, nil
}

func (c *Consumer) saveMessage(ctx context.Context, message kafka.Message) error {
	record, err := decodeChatRecord(message)
	if err != nil {
		return err
	}
	saveStarted := time.Now()
	_, err = c.store.InsertIfAbsent(ctx, record)
	c.observe("kafka_mongo_save", saveStarted, err)
	if err != nil {
		return fmt.Errorf("保存聊天记录失败: %w", err)
	}
	forwardStarted := time.Now()
	err = c.forwardMessage(ctx, record)
	c.observe("kafka_forward", forwardStarted, err)
	return err
}

func decodeChatRecord(message kafka.Message) (*immodels.ChatLog, error) {
	var event ChatEvent
	if err := json.Unmarshal(message.Value, &event); err != nil {
		return nil, fmt.Errorf("解析聊天事件失败: %w", err)
	}

	if err := event.Validate(); err != nil {
		return nil, fmt.Errorf("聊天事件校验失败: %w", err)
	}

	if string(message.Key) != event.ConversationID {
		return nil, errors.New("Kafka Key与会话ID不一致")
	}

	id, err := bson.ObjectIDFromHex(event.ID)
	if err != nil {
		return nil, fmt.Errorf("解析消息ID失败: %w", err)
	}

	record := &immodels.ChatLog{
		ID:             id,
		ConversationID: event.ConversationID,
		FromUserID:     event.FromUserID,
		ToUserID:       event.ToUserID,
		Content:        event.Content,
		SentAt:         event.SentAt,
	}

	return record, nil
}

func (c *Consumer) Close() error {
	if c == nil || c.reader == nil {
		return nil
	}
	return c.reader.Close()
}
