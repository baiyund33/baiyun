// Package readcache 提供可丢弃的读缓存，业务数据仍以MySQL为准。
package readcache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	randv2 "math/rand/v2"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/singleflight"
)

type Config struct {
	Enabled       bool   `json:",default=false"`
	Host          string `json:",default=redis:6379"`
	Pass          string `json:",optional"`
	Prefix        string `json:",default=baiyun:read:v1"`
	TTLSeconds    int    `json:",default=60"`
	TimeoutMs     int    `json:",default=100"`
	FillTimeoutMs int    `json:",default=2000"`
}

const Profiles = "profiles"

func Friends(userID int64) string { return "friends:" + strconv.FormatInt(userID, 10) }

type Cache struct {
	client                  *redis.Client
	config                  Config
	group                   singleflight.Group
	retryAfter              atomic.Int64
	hits, misses, fallbacks atomic.Uint64
}
type Stats struct{ Hits, Misses, Fallbacks uint64 }

func (c *Cache) Stats() Stats {
	if c == nil {
		return Stats{}
	}
	return Stats{c.hits.Load(), c.misses.Load(), c.fallbacks.Load()}
}

// 两个RPC共用同一组环境配置，保证读取方和失效方连接相同的Redis。
func New(conf Config) (*Cache, error) {
	if value, ok := os.LookupEnv("BAIYUN_READ_CACHE_ENABLED"); ok {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return nil, errors.New("BAIYUN_READ_CACHE_ENABLED must be true or false")
		}
		conf.Enabled = enabled
	}
	if !conf.Enabled {
		return nil, nil
	}
	if host := os.Getenv("BAIYUN_READ_CACHE_HOST"); host != "" {
		conf.Host = host
	}
	if password, ok := os.LookupEnv("BAIYUN_REDIS_PASSWORD"); ok {
		conf.Pass = password
	}
	if conf.Host == "" {
		conf.Host = "redis:6379"
	}
	if conf.Prefix == "" {
		conf.Prefix = "baiyun:read:v1"
	}
	if conf.TTLSeconds == 0 {
		conf.TTLSeconds = 60
	}
	if conf.TimeoutMs == 0 {
		conf.TimeoutMs = 100
	}
	if conf.FillTimeoutMs == 0 {
		conf.FillTimeoutMs = 2000
	}
	if conf.TTLSeconds < 1 || conf.TTLSeconds > 3600 || conf.TimeoutMs < 10 || conf.TimeoutMs > 1000 || conf.FillTimeoutMs < 100 || conf.FillTimeoutMs > 5000 {
		return nil, errors.New("invalid read cache TTL or timeout")
	}
	if strings.ContainsAny(conf.Prefix, " \t\r\n{}") {
		return nil, errors.New("invalid read cache prefix")
	}
	d := time.Duration(conf.TimeoutMs) * time.Millisecond
	client := redis.NewClient(&redis.Options{Addr: conf.Host, Password: conf.Pass, Protocol: 2, DisableIdentity: true,
		DialTimeout: d, ReadTimeout: d, WriteTimeout: d, PoolTimeout: d, ContextTimeoutEnabled: true, MaxRetries: -1})
	return &Cache{client: client, config: conf}, nil
}
func (c *Cache) Close() error {
	if c == nil {
		return nil
	}
	return c.client.Close()
}
func token() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic("cannot generate read cache version")
	}
	return hex.EncodeToString(value[:])
}
func (c *Cache) keys(namespaces []string) []string {
	keys := make([]string, len(namespaces))
	for i, n := range namespaces {
		keys[i] = c.config.Prefix + ":version:" + n
	}
	return keys
}
func (c *Cache) available() bool { return c != nil && time.Now().UnixNano() >= c.retryAfter.Load() }
func (c *Cache) failed(ctx context.Context) {
	c.fallbacks.Add(1)
	now := time.Now().UnixNano()
	old := c.retryAfter.Load()
	if old <= now && c.retryAfter.CompareAndSwap(old, time.Now().Add(2*time.Second).UnixNano()) {
		logx.WithContext(ctx).Error("read cache unavailable; using database (cache may be stale until TTL after failed invalidation)")
	}
}

// 换一个随机版本，让失效前已经开始的查询不能重新填入当前缓存。
// 版本标记不设TTL，业务缓存设TTL；Lua脚本仅用于单节点Redis。
const lookupScript = `
local result = {}
local key = ARGV[1]
for i, namespace in ipairs(KEYS) do
  local version = redis.call('GET', namespace)
  if not version then version = ARGV[i+1]; redis.call('SET', namespace, version) end
  key = key .. ':' .. version
  result[i+2] = version
end
result[1] = key
result[2] = redis.call('GET', key) or ''
return result`
const putScript = `
for i, namespace in ipairs(KEYS) do
  if redis.call('GET', namespace) ~= ARGV[i+3] then return 0 end
end
redis.call('SET', ARGV[1], ARGV[2], 'EX', ARGV[3])
return 1`
const invalidateScript = `
for i, namespace in ipairs(KEYS) do redis.call('SET', namespace, ARGV[i]) end
return 1`

func (c *Cache) lookup(ctx context.Context, namespaces []string, key string) (string, string, []string, error) {
	bounded, cancel := context.WithTimeout(ctx, time.Duration(c.config.TimeoutMs)*time.Millisecond)
	defer cancel()
	args := []any{c.config.Prefix + ":data:" + key}
	for range namespaces {
		args = append(args, token())
	}
	value, err := c.client.Eval(bounded, lookupScript, c.keys(namespaces), args...).Slice()
	if err != nil {
		return "", "", nil, err
	}
	if len(value) != len(namespaces)+2 {
		return "", "", nil, errors.New("invalid cache lookup result")
	}
	parts := make([]string, len(value))
	for i, v := range value {
		s, ok := v.(string)
		if !ok {
			return "", "", nil, errors.New("invalid cache lookup value")
		}
		parts[i] = s
	}
	return parts[0], parts[1], parts[2:], nil
}

// Invalidate 必须在数据库写入或事务提交成功后调用，请求取消也尝试失效。
// 失败时记录并依靠TTL兜底，不能把已经提交的业务操作改判为失败。
func (c *Cache) Invalidate(ctx context.Context, namespaces ...string) {
	if c == nil || len(namespaces) == 0 {
		return
	}
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(c.config.TimeoutMs)*time.Millisecond)
	defer cancel()
	if err := c.invalidateOnce(bounded, namespaces); err != nil {
		c.failed(ctx)
	}
}

// InvalidateBatch 按批次刷新大量命名空间版本，防止单次 Lua 传数千个 Key 阻塞单线程 Redis。
// 与 Invalidate 不同，这里向异步调用方返回错误，由调用方决定是否重试或跳过位点提交。
func (c *Cache) InvalidateBatch(ctx context.Context, batchSize int, namespaces []string) error {
	if c == nil || len(namespaces) == 0 {
		return nil
	}
	if batchSize <= 0 {
		batchSize = 100
	}
	if batchSize > 200 {
		batchSize = 200
	}
	for start := 0; start < len(namespaces); start += batchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(start+batchSize, len(namespaces))
		bounded, cancel := context.WithTimeout(ctx, time.Duration(c.config.TimeoutMs)*time.Millisecond)
		err := c.invalidateOnce(bounded, namespaces[start:end])
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.failed(ctx)
			return err
		}
	}
	return nil
}

func (c *Cache) invalidateOnce(ctx context.Context, namespaces []string) error {
	args := make([]any, len(namespaces))
	for i := range args {
		args[i] = token()
	}
	return c.client.Eval(ctx, invalidateScript, c.keys(namespaces), args...).Err()
}

// Load 合并当前进程同一缓存键的并发回源，不是跨实例的分布式锁。
func Load[T any](c *Cache, ctx context.Context, namespaces []string, key string, loader func(context.Context) (*T, error)) (*T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil {
		return loader(ctx)
	}
	var dataKey, raw string
	var versions []string
	if c.available() {
		var err error
		dataKey, raw, versions, err = c.lookup(ctx, namespaces, key)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			c.failed(ctx)
		}
	}
	decode := func(data string) (*T, bool) {
		var value T
		if data != "" && strings.TrimSpace(data) != "null" && json.Unmarshal([]byte(data), &value) == nil {
			return &value, true
		}
		return nil, false
	}
	if value, ok := decode(raw); ok {
		c.hits.Add(1)
		return value, nil
	}
	flightKey := dataKey
	if flightKey == "" {
		flightKey = c.config.Prefix + ":bypass:" + key
	}
	ch := c.group.DoChan(flightKey, func() (result any, err error) {
		// 回源在独立goroutine中执行，捕获异常，避免绕过RPC恢复机制导致进程退出。
		defer func() {
			if recover() != nil {
				result = nil
				err = errors.New("read cache loader failed")
				logx.WithContext(ctx).Error("read cache loader panic; details omitted")
			}
		}()
		// 单个调用者离开，不取消其他人共用的查询；回源仍受独立超时限制。
		fillCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(c.config.FillTimeoutMs)*time.Millisecond)
		defer cancel()
		if dataKey != "" && c.available() {
			bounded, done := context.WithTimeout(fillCtx, time.Duration(c.config.TimeoutMs)*time.Millisecond)
			cached, err := c.client.Get(bounded, dataKey).Result()
			done()
			if err != nil && err != redis.Nil {
				c.failed(ctx)
			}
			if _, ok := decode(cached); ok {
				c.hits.Add(1)
				return cached, nil
			}
		}
		c.misses.Add(1)
		value, err := loader(fillCtx)
		if err != nil {
			return nil, err
		}
		bytes, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		encoded := string(bytes)
		if dataKey != "" && c.available() {
			bounded, done := context.WithTimeout(fillCtx, time.Duration(c.config.TimeoutMs)*time.Millisecond)
			ttl := c.config.TTLSeconds + randv2.IntN(max(1, c.config.TTLSeconds/4))
			args := []any{dataKey, encoded, ttl}
			for _, version := range versions {
				args = append(args, version)
			}
			err = c.client.Eval(bounded, putScript, c.keys(namespaces), args...).Err()
			done()
			if err != nil {
				c.failed(ctx)
			}
		}
		return encoded, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-ch:
		if result.Err != nil {
			return nil, result.Err
		}
		value, ok := decode(result.Val.(string))
		if !ok {
			return nil, errors.New("invalid read cache payload")
		}
		return value, nil
	}
}
