package mq

import (
	"time"

	"github.com/segmentio/kafka-go"
)

const (
	consumerCommitBatchSize = 50
	consumerCommitInterval  = 100 * time.Millisecond
)

type partitionKey struct {
	topic     string
	partition int
}

// 只保留每分区最后一条已完成消息的位置，不持有消息正文。
// 每个实例由单个工作者串行访问，保存和推送成功后才能加入。
type commitBatch struct {
	positions map[partitionKey]kafka.Message
	count     int
	deadline  time.Time
}

func (b *commitBatch) add(message kafka.Message, now time.Time) {
	if b.count == 0 {
		b.deadline = now.Add(consumerCommitInterval)
	}
	if b.positions == nil {
		b.positions = make(map[partitionKey]kafka.Message)
	}
	key := partitionKey{message.Topic, message.Partition}
	previous, exists := b.positions[key]
	if !exists || message.Offset > previous.Offset {
		b.positions[key] = kafka.Message{Topic: message.Topic, Partition: message.Partition, Offset: message.Offset}
	}
	b.count++
}

func (b *commitBatch) due(now time.Time) bool {
	return b.count > 0 && (b.count >= consumerCommitBatchSize || !now.Before(b.deadline))
}

func (b *commitBatch) messages() []kafka.Message {
	messages := make([]kafka.Message, 0, len(b.positions))
	for _, message := range b.positions {
		messages = append(messages, message)
	}
	return messages
}

func (b *commitBatch) clear() {
	clear(b.positions)
	b.count = 0
	b.deadline = time.Time{}
}
