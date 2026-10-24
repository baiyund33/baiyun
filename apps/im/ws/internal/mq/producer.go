package mq

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"baiyun/apps/im/ws/internal/config"

	"encoding/json"

	"github.com/segmentio/kafka-go"
)

// 创建共享生产者
type Producer struct {
	writer  *kafka.Writer
	timeout time.Duration
}

func NewProducer(c config.KafkaConfig) (*Producer, error) {
	// 未启用时不创建客户端，保持原同步模式。
	if !c.Enabled {
		return nil, nil
	}

	if len(c.Brokers) == 0 {
		return nil, errors.New("启用Kafka时必须配置Brokers")
	}
	for _, addr := range c.Brokers {
		if strings.TrimSpace(addr) == "" {
			return nil, errors.New("Kafka Broker地址不能为空")
		}
	}
	if strings.TrimSpace(c.Topic) == "" {
		return nil, errors.New("启用Kafka时必须配置Topic")
	}
	if c.PublishTimeoutMs <= 0 {
		return nil, errors.New("Kafka发布超时必须大于0")
	}

	return &Producer{
		writer: &kafka.Writer{
			Addr:                   kafka.TCP(c.Brokers...),
			Topic:                  c.Topic,
			Balancer:               &kafka.Hash{},
			RequiredAcks:           kafka.RequireAll,
			Async:                  false,
			BatchTimeout:           5 * time.Millisecond,
			AllowAutoTopicCreation: false,
		},
		timeout: time.Duration(c.PublishTimeoutMs) * time.Millisecond,
	}, nil
}

func (p *Producer) Close() error {
	if p == nil {
		return nil
	}
	return p.writer.Close()
}

func (p *Producer) Publish(ctx context.Context, event ChatEvent) error {
	// 检查生产者是否存在、内部Kafka写入器是否已初始化
	if p == nil || p.writer == nil {
		return errors.New("Kafka生产者未启用")
	}
	// 生产者不可用，立即返回错误，不继续发送。
	if err := event.Validate(); err != nil {
		return err
	}

	// 把Go结构体转换成JSON字节
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("编码聊天事件失败: %w", err)
	}

	// 基于调用方的ctx创建一个子上下文，为发布操作增加超时。
	publishCtx, cancel := context.WithTimeout(ctx, p.timeout)
	// cancel是用于主动取消子上下文、释放相关资源的函数。
	defer cancel()

	// 调用Kafka客户端，将下面构造的消息写入生产者配置的Topic。
	// Topic已经在创建Writer时设置了，所以这里不用重复指定。
	err = p.writer.WriteMessages(publishCtx, kafka.Message{
		Key:   []byte(event.ConversationID), //  用来选择分区
		Value: body,                         // 消费者实际读取的业务数据
		Time:  time.Unix(event.SentAt, 0),
	})
	if err != nil {
		return fmt.Errorf("Kafka发布未获得成功确认: %w", err)
	}
	return nil
}
