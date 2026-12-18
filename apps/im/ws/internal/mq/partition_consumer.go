package mq

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
)

const (
	consumerPartitionWorkers = 3
	consumerPartitionQueue   = 256
)

// 只有一个分发者读取Reader。固定路由保证同分区只有一个串行处理者，
// 三个工作队列共享当前Consumer的Mongo模型和在线连接管理器。
func (c *Consumer) Run(ctx context.Context) error {
	if c == nil || c.reader == nil {
		return errors.New("Kafka消费者未启用")
	}
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	queues := make([]chan kafka.Message, consumerPartitionWorkers)
	failures := make(chan error, consumerPartitionWorkers)
	var workers sync.WaitGroup
	for i := range queues {
		queues[i] = make(chan kafka.Message, consumerPartitionQueue)
		workers.Add(1)
		go func(queue <-chan kafka.Message) {
			defer workers.Done()
			if err := c.runPartitionQueue(workerCtx, queue, cancel); err != nil {
				failures <- err
				cancel()
			}
		}(queues[i])
	}

	err := c.dispatchPartitions(workerCtx, queues)
	// 不再取新消息；尚未开始处理的队列消息不提交，留待重新消费。
	cancel()
	for _, queue := range queues {
		close(queue)
	}
	workers.Wait() // 等待每个工作者提交成功尾批，再允许外层Close Reader。
	close(failures)
	for failure := range failures {
		err = errors.Join(err, failure)
	}
	return err
}

func (c *Consumer) dispatchPartitions(ctx context.Context, queues []chan kafka.Message) error {
	for {
		if ctx.Err() != nil {
			return nil
		}
		started := time.Now()
		message, err := c.reader.FetchMessage(ctx)
		c.observe("kafka_fetch", started, err)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("读取Kafka消息失败: %w", err)
		}
		if message.Partition < 0 {
			return errors.New("Kafka消息分区无效")
		}
		started = time.Now()
		select {
		case queues[message.Partition%len(queues)] <- message:
			c.observe("kafka_dispatch_wait", started, nil)
		case <-ctx.Done():
			c.observe("kafka_dispatch_wait", started, ctx.Err())
			return nil
		}
	}
}

// 每个队列仅由一个goroutine处理；其局部batch不会与其他工作者共享。
func (c *Consumer) runPartitionQueue(ctx context.Context, queue <-chan kafka.Message, abort context.CancelFunc) (runErr error) {
	var batch commitBatch
	commitFailed := false
	flush := func() error {
		if batch.count == 0 {
			return nil
		}
		commitCtx, cancelCommit := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancelCommit()
		started := time.Now()
		err := c.reader.CommitMessages(commitCtx, batch.messages()...)
		c.observe("kafka_commit", started, err)
		if err != nil {
			commitFailed = true
			return fmt.Errorf("批量提交Kafka消费位置失败: %w", err)
		}
		batch.clear()
		return nil
	}
	defer func() {
		// 处理失败先停止分发和其他队列，再尝试提交此前完成的尾批。
		if runErr != nil && abort != nil {
			abort()
		}
		if !commitFailed {
			runErr = errors.Join(runErr, flush())
		}
		if runErr != nil && abort != nil {
			abort()
		}
	}()

	timer := time.NewTimer(consumerCommitInterval)
	timer.Stop()
	defer timer.Stop()
	var pending *kafka.Message
	process := func(first kafka.Message) error {
		messages, next, err := c.collectMongoBatch(ctx, queue, first)
		pending = next
		if err != nil {
			return err
		}
		saveCtx, cancelSave := context.WithTimeout(ctx, 5*time.Second)
		defer cancelSave()
		return c.saveMessageBatch(saveCtx, messages, func(message kafka.Message) error {
			batch.add(message, time.Now())
			if batch.due(time.Now()) {
				return flush()
			}
			return nil
		})
	}
	processError := func(err error, message kafka.Message) error {
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return nil
		}
		return fmt.Errorf("处理Kafka消息失败，partition=%d offset=%d: %w", message.Partition, message.Offset, err)
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		if batch.due(time.Now()) {
			if err := flush(); err != nil {
				return err
			}
		}
		if pending != nil {
			first := *pending
			pending = nil
			if err := process(first); err != nil {
				return processError(err, first)
			}
			continue
		}
		var tick <-chan time.Time
		if batch.count > 0 {
			timer.Reset(max(0, time.Until(batch.deadline)))
			tick = timer.C
		} else {
			timer.Stop()
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick:
			if err := flush(); err != nil {
				return err
			}
		case message, ok := <-queue:
			if !ok || ctx.Err() != nil {
				return nil
			}
			if err := process(message); err != nil {
				return processError(err, message)
			}
		}
	}
}
