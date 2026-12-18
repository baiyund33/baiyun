package profileevent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"baiyun/pkg/readcache"

	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/logx"
)

// FollowerFinder 游标分批查询将目标用户登记为好友的 user_id 列表。
type FollowerFinder interface {
	FindFollowerIDsAfter(ctx context.Context, friendUserID, afterUserID, limit int64) ([]int64, error)
}

// BatchInvalidator 分批刷新读缓存命名空间版本。
type BatchInvalidator interface {
	InvalidateBatch(ctx context.Context, batchSize int, namespaces []string) error
}

type messageReader interface {
	FetchMessage(ctx context.Context) (kafka.Message, error)
	CommitMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

// Consumer 异步消费用户资料变更事件，按好友反查游标分批定向失效好友列表缓存。
type Consumer struct {
	reader              messageReader
	finder              FollowerFinder
	invalidator         BatchInvalidator
	queryBatchSize      int
	invalidateBatchSize int
	handleTimeout       time.Duration
	baseBackoff         time.Duration
	maxBackoff          time.Duration
}

func NewConsumer(c ConsumerConfig, finder FollowerFinder, invalidator BatchInvalidator) (*Consumer, error) {
	if err := applyEnvOverrides(&c.Enabled, &c.Brokers, &c.Topic, &c.GroupID); err != nil {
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
	if strings.TrimSpace(c.GroupID) == "" {
		c.GroupID = DefaultGroupID
	}
	if finder == nil {
		return nil, errors.New("好友反查存储不能为空")
	}
	if c.QueryBatchSize == 0 {
		c.QueryBatchSize = DefaultQueryBatchSize
	}
	if c.InvalidateBatchSize == 0 {
		c.InvalidateBatchSize = DefaultInvalidateBatchSize
	}
	if c.HandleTimeoutMs == 0 {
		c.HandleTimeoutMs = DefaultHandleTimeoutMs
	}
	if c.QueryBatchSize < 1 || c.QueryBatchSize > 1000 {
		return nil, errors.New("QueryBatchSize 必须为 1 至 1000")
	}
	if c.InvalidateBatchSize < 1 || c.InvalidateBatchSize > 200 {
		return nil, errors.New("InvalidateBatchSize 必须为 1 至 200")
	}
	if c.HandleTimeoutMs < 500 || c.HandleTimeoutMs > 30000 {
		return nil, errors.New("HandleTimeoutMs 必须为 500 至 30000")
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        c.Brokers,
		Topic:          c.Topic,
		GroupID:        c.GroupID,
		MinBytes:       1,
		MaxBytes:       1 << 20,
		CommitInterval: 0,
		StartOffset:    kafka.FirstOffset,
	})
	return &Consumer{
		reader:              reader,
		finder:              finder,
		invalidator:         invalidator,
		queryBatchSize:      c.QueryBatchSize,
		invalidateBatchSize: c.InvalidateBatchSize,
		handleTimeout:       time.Duration(c.HandleTimeoutMs) * time.Millisecond,
		baseBackoff:         200 * time.Millisecond,
		maxBackoff:          5 * time.Second,
	}, nil
}

// HandleEvent 游标分批查出所有加该用户为好友的 user_id，并按批刷新其好友列表版本（幂等）。
func (c *Consumer) HandleEvent(ctx context.Context, event Event) (int, error) {
	if err := event.Validate(); err != nil {
		return 0, err
	}
	if c.invalidator == nil {
		return 0, nil
	}
	handleCtx, cancel := context.WithTimeout(ctx, c.handleTimeout)
	defer cancel()

	var afterUserID int64
	total := 0
	for {
		if err := handleCtx.Err(); err != nil {
			return total, err
		}
		ids, err := c.finder.FindFollowerIDsAfter(handleCtx, event.UserID, afterUserID, int64(c.queryBatchSize))
		if err != nil {
			return total, fmt.Errorf("反查好友列表失败: %w", err)
		}
		if len(ids) == 0 {
			return total, nil
		}
		namespaces := make([]string, 0, len(ids))
		last := afterUserID
		for _, id := range ids {
			if id <= last {
				return total, errors.New("反查好友结果未按 user_id 严格递增")
			}
			last = id
			namespaces = append(namespaces, readcache.Friends(id))
		}
		if err := c.invalidator.InvalidateBatch(handleCtx, c.invalidateBatchSize, namespaces); err != nil {
			return total, fmt.Errorf("分批失效好友列表缓存失败: %w", err)
		}
		total += len(ids)
		afterUserID = last
		if len(ids) < c.queryBatchSize {
			return total, nil
		}
	}
}

// Run 持续消费资料变更事件：
// - 坏消息（毒丸）记录告警并提交位点跳过，防止阻塞整个分区；
// - 临时依赖故障（MySQL/Redis）不提交位点，带可取消指数退避重试，不拖垮 RPC 主进程；
// - 正常停机退出时返回 nil，已处理完成的消息通过 WithoutCancel + 5s 超时收尾提交。
func (c *Consumer) Run(ctx context.Context) error {
	if c == nil || c.reader == nil {
		return errors.New("用户资料事件消费者未启用")
	}
	fetchBackoff := c.baseBackoff
	for {
		if ctx.Err() != nil {
			return nil
		}
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			logx.Errorf("读取用户资料事件失败，%s后重试: %v", fetchBackoff, err)
			if !waitBackoff(ctx, fetchBackoff) {
				return nil
			}
			fetchBackoff = nextBackoff(fetchBackoff, c.maxBackoff)
			continue
		}
		fetchBackoff = c.baseBackoff

		event, decodeErr := decodeEvent(msg)
		if decodeErr != nil {
			// 不可恢复的格式/校验错误：最差仍有读缓存 60s TTL 兜底，提交位点跳过毒丸防分区卡死。
			logx.Errorf("忽略非法用户资料事件，partition=%d offset=%d: %v", msg.Partition, msg.Offset, decodeErr)
			if err := c.commitWithRetry(ctx, msg); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			continue
		}

		// 合法事件遇临时依赖错误时留在当前消息有界退避重试，直至成功或收到停机取消。
		retryBackoff := c.baseBackoff
		for {
			if ctx.Err() != nil {
				return nil
			}
			_, handleErr := c.HandleEvent(ctx, event)
			if handleErr == nil {
				break
			}
			if ctx.Err() != nil {
				return nil
			}
			logx.Errorf("定向失效好友缓存失败，userId=%d partition=%d offset=%d，%s后重试: %v",
				event.UserID, msg.Partition, msg.Offset, retryBackoff, handleErr)
			if !waitBackoff(ctx, retryBackoff) {
				return nil
			}
			retryBackoff = nextBackoff(retryBackoff, c.maxBackoff)
		}

		if err := c.commitWithRetry(ctx, msg); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

func (c *Consumer) commitWithRetry(ctx context.Context, msg kafka.Message) error {
	// 即使刚处理完消息就收到停机取消，仍使用 WithoutCancel + 5s 硬超时尽力提交当前位点。
	commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	err := c.reader.CommitMessages(commitCtx, msg)
	cancel()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		// 停机阶段尽力提交一次失败则退出，重放版本号刷新本身幂等。
		logx.Errorf("停机提交用户资料事件位点失败，partition=%d offset=%d: %v", msg.Partition, msg.Offset, err)
		return nil
	}
	// 运行中提交失败则短暂退避，由外层/下次重试继续推进。
	logx.Errorf("提交用户资料事件位点失败，partition=%d offset=%d: %v", msg.Partition, msg.Offset, err)
	if !waitBackoff(ctx, c.baseBackoff) {
		return nil
	}
	return nil
}

func decodeEvent(msg kafka.Message) (Event, error) {
	var event Event
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		return Event{}, fmt.Errorf("解析用户资料事件失败: %w", err)
	}
	if err := event.Validate(); err != nil {
		return Event{}, err
	}
	if len(msg.Key) > 0 && string(msg.Key) != strconv.FormatInt(event.UserID, 10) {
		return Event{}, errors.New("用户资料事件 Kafka Key 与 UserID 不一致")
	}
	return event, nil
}

func waitBackoff(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func nextBackoff(current, limit time.Duration) time.Duration {
	if current <= 0 {
		return 200 * time.Millisecond
	}
	next := current * 2
	if next > limit {
		return limit
	}
	return next
}

func (c *Consumer) Close() error {
	if c == nil || c.reader == nil {
		return nil
	}
	return c.reader.Close()
}
