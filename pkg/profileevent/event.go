// Package profileevent 实现用户资料变更的 Kafka 异步事件与好友列表定向缓存失效。
package profileevent

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	EventVersion = 1
	TypeUpdated  = "profile_updated"
	TypeDeleted  = "user_deleted"

	DefaultTopic               = "baiyun.user.profile_events.v1"
	DefaultGroupID             = "baiyun-social-profile-cache-invalidator-v1"
	DefaultPublishTimeoutMs    = 500
	DefaultQueryBatchSize      = 200
	DefaultInvalidateBatchSize = 100
	DefaultHandleTimeoutMs     = 5000
)

// Event 是 user-rpc 与 social-rpc 共同遵守的资料变更事件格式。
type Event struct {
	Version    int    `json:"version"`
	Type       string `json:"type"`
	UserID     int64  `json:"userId"`
	OccurredAt int64  `json:"occurredAt"`
}

func NewEvent(eventType string, userID int64) (Event, error) {
	event := Event{
		Version:    EventVersion,
		Type:       eventType,
		UserID:     userID,
		OccurredAt: time.Now().Unix(),
	}
	return event, event.Validate()
}

func (e Event) Validate() error {
	if e.Version != EventVersion {
		return errors.New("不支持的用户资料事件版本")
	}
	if e.Type != TypeUpdated && e.Type != TypeDeleted {
		return errors.New("不支持的用户资料事件类型")
	}
	if e.UserID <= 0 {
		return errors.New("用户资料事件 UserID 必须大于 0")
	}
	if e.OccurredAt <= 0 {
		return errors.New("用户资料事件时间无效")
	}
	return nil
}

// ProducerConfig 控制 user-rpc 发布资料变更事件。
type ProducerConfig struct {
	Enabled          bool     `json:",default=false"`
	Brokers          []string `json:",optional"`
	Topic            string   `json:",default=baiyun.user.profile_events.v1"`
	PublishTimeoutMs int      `json:",default=500"`
}

// ConsumerConfig 控制 social-rpc 异步消费资料事件并定向失效好友列表缓存。
type ConsumerConfig struct {
	Enabled             bool     `json:",default=false"`
	Brokers             []string `json:",optional"`
	Topic               string   `json:",default=baiyun.user.profile_events.v1"`
	GroupID             string   `json:",default=baiyun-social-profile-cache-invalidator-v1"`
	QueryBatchSize      int      `json:",default=200"`
	InvalidateBatchSize int      `json:",default=100"`
	HandleTimeoutMs     int      `json:",default=5000"`
}

func applyEnvOverrides(enabled *bool, brokers *[]string, topic *string, groupID *string) error {
	if raw, ok := os.LookupEnv("BAIYUN_PROFILE_EVENTS_ENABLED"); ok {
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return errors.New("BAIYUN_PROFILE_EVENTS_ENABLED must be true or false")
		}
		*enabled = parsed
	}
	if raw := strings.TrimSpace(os.Getenv("BAIYUN_PROFILE_EVENTS_BROKERS")); raw != "" {
		parts := strings.Split(raw, ",")
		list := make([]string, 0, len(parts))
		for _, part := range parts {
			if addr := strings.TrimSpace(part); addr != "" {
				list = append(list, addr)
			}
		}
		*brokers = list
	}
	if raw := strings.TrimSpace(os.Getenv("BAIYUN_PROFILE_EVENTS_TOPIC")); raw != "" {
		*topic = raw
	}
	if groupID != nil {
		if raw := strings.TrimSpace(os.Getenv("BAIYUN_PROFILE_EVENTS_GROUP_ID")); raw != "" {
			*groupID = raw
		}
	}
	return nil
}

func validateBrokers(brokers []string) error {
	if len(brokers) == 0 {
		return errors.New("启用用户资料事件 Kafka 时必须配置 Brokers")
	}
	for _, addr := range brokers {
		if strings.TrimSpace(addr) == "" {
			return errors.New("用户资料事件 Kafka Broker 地址不能为空")
		}
	}
	return nil
}
