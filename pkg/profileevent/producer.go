package profileevent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
)

// Publisher 抽象用户资料事件发布能力，便于单测替换。
type Publisher interface {
	Publish(ctx context.Context, event Event) error
	Close() error
}

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

// Producer 负责向 Kafka 同步发布用户资料变更事件。
type Producer struct {
	writer  messageWriter
	timeout time.Duration
}

func NewProducer(c ProducerConfig) (*Producer, error) {
	if err := applyEnvOverrides(&c.Enabled, &c.Brokers, &c.Topic, nil); err != nil {
		return nil, err
	}
	if !c.Enabled {
		return nil, nil
	}
	if err := validateBrokers(c.Brokers); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.Topic) == "" {
		c.Topic = DefaultTopic
	}
	if c.PublishTimeoutMs == 0 {
		c.PublishTimeoutMs = DefaultPublishTimeoutMs
	}
	if c.PublishTimeoutMs < 50 || c.PublishTimeoutMs > 5000 {
		return nil, errors.New("用户资料事件 PublishTimeoutMs 必须为 50 至 5000")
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

// Publish 使用 WithoutCancel + 有界短超时尽力投递事件：
// MySQL 提交后不因调用方断连中断投递；若 Broker 不可用则返回错误，由调用方记告警并靠 TTL 兜底。
func (p *Producer) Publish(ctx context.Context, event Event) error {
	if p == nil || p.writer == nil {
		return nil
	}
	if err := event.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("编码用户资料事件失败: %w", err)
	}
	publishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.timeout)
	defer cancel()
	err = p.writer.WriteMessages(publishCtx, kafka.Message{
		Key:   []byte(strconv.FormatInt(event.UserID, 10)),
		Value: body,
		Time:  time.Unix(event.OccurredAt, 0),
	})
	if err != nil {
		return fmt.Errorf("发布用户资料事件失败: %w", err)
	}
	return nil
}

func (p *Producer) Close() error {
	if p == nil || p.writer == nil {
		return nil
	}
	return p.writer.Close()
}
