package permissioncache

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

var errUnsafePolicy = errors.New("好友权限缓存要求Redis maxmemory-policy=noeviction")

// Error不输出驱动原文，Unwrap仅供内部分类，不记录地址/命令参数/密码。
type operationError struct {
	operation string
	cause     error
}

func (e operationError) Error() string { return "好友权限缓存操作失败" }
func (e operationError) Unwrap() error { return e.cause }

type operationWindow struct {
	Calls   uint64  `json:"calls"`
	Errors  uint64  `json:"errors"`
	TotalMs float64 `json:"totalMs"`
	MaxMs   float64 `json:"maxMs"`
}
type resilienceState struct {
	mu                                sync.Mutex
	windowStart                       time.Time
	failures                          int
	probe                             atomic.Bool
	opens, recoveries                 atomic.Uint64
	previousOpens, previousRecoveries uint64
	errors                            map[string]uint64
	operations                        map[string]operationWindow
	previousPool                      redis.PoolStats
}

func errorClass(err error) string {
	switch {
	case errors.Is(err, errUnsafePolicy):
		return "unsafe_policy"
	case errors.Is(err, redis.ErrPoolTimeout):
		return "pool_timeout"
	case errors.Is(err, redis.ErrPoolExhausted):
		return "pool_exhausted"
	case errors.Is(err, redis.ErrClosed):
		return "client_closed"
	case errors.Is(err, context.Canceled):
		return "context_cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context_deadline"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "connection_closed"
	}
	var op *net.OpError
	if errors.As(err, &op) {
		switch op.Op {
		case "dial":
			return "dial_error"
		case "read":
			if op.Timeout() {
				return "read_timeout"
			}
			return "read_error"
		case "write":
			if op.Timeout() {
				return "write_timeout"
			}
			return "write_error"
		}
	}
	var redisErr redis.Error
	if errors.As(err, &redisErr) {
		// 只比较固定前缀，永不将服务端原文写入日志。
		text := strings.TrimPrefix(redisErr.Error(), "ERR ")
		for _, prefix := range []string{"NOAUTH", "WRONGPASS", "NOPERM", "OOM", "LOADING", "READONLY", "BUSY"} {
			if strings.HasPrefix(text, prefix) {
				return strings.ToLower(prefix)
			}
		}
		return "redis_error"
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return "network_timeout"
	}
	return "other"
}

func (c *Cache) observeOperation(operation string, started time.Time, err error) {
	c.resilience.mu.Lock()
	defer c.resilience.mu.Unlock()
	if c.resilience.operations == nil {
		c.resilience.operations = map[string]operationWindow{}
	}
	w := c.resilience.operations[operation]
	w.Calls++
	if err != nil {
		w.Errors++
	}
	ms := float64(time.Since(started)) / float64(time.Millisecond)
	w.TotalMs += ms
	w.MaxMs = max(w.MaxMs, ms)
	c.resilience.operations[operation] = w
}

// 单次瞬时错误不禁用整个进程；持续依赖失败才打开短路。
// 池排队/本地关闭不是Redis整体不可用，不触发全局退避。
func (c *Cache) failure(ctx context.Context, err error) {
	c.counts.errors.Add(1)
	class, operation := errorClass(err), "internal"
	var wrapped operationError
	if errors.As(err, &wrapped) {
		operation = wrapped.operation
	}
	r := &c.resilience
	r.mu.Lock()
	if r.errors == nil {
		r.errors = map[string]uint64{}
	}
	r.errors[operation+":"+class]++
	now := time.Now()
	if r.windowStart.IsZero() || now.Sub(r.windowStart) >= time.Second {
		r.windowStart, r.failures = now, 0
	}
	local := class == "context_cancelled" || class == "client_closed" || class == "pool_timeout" || class == "pool_exhausted"
	if !local {
		r.failures++
	}
	fatal := class == "unsafe_policy" || class == "noauth" || class == "wrongpass" || class == "noperm" || class == "oom"
	open := !local && (fatal || r.failures >= c.config.FailureThreshold || r.probe.Load()) && c.retryAfter.Load() <= now.UnixNano()
	if open {
		c.retryAfter.Store(now.Add(time.Duration(c.config.RecoveryBackoffMs) * time.Millisecond).UnixNano())
		r.opens.Add(1)
	}
	r.mu.Unlock()
	if open {
		logx.WithContext(ctx).Infow("chat_permission_cache_circuit_open", logx.Field("operation", operation), logx.Field("category", class))
	}
}

// 退避结束仅允许一个真实lookup探测；探测成功后恢复，不让所有请求一起冲入Redis。
func (c *Cache) allowLookup() (func(bool), bool) {
	noop := func(bool) {}
	until := c.retryAfter.Load()
	if until == 0 {
		return noop, true
	}
	if time.Now().UnixNano() < until {
		return noop, false
	}
	c.resilience.mu.Lock()
	until = c.retryAfter.Load()
	if until == 0 {
		c.resilience.mu.Unlock()
		return noop, true
	}
	if time.Now().UnixNano() < until || !c.resilience.probe.CompareAndSwap(false, true) {
		c.resilience.mu.Unlock()
		return noop, false
	}
	generation := c.resilience.opens.Load()
	c.resilience.mu.Unlock()
	return func(healthy bool) {
		if healthy {
			c.resilience.mu.Lock()
			// 探测期间若其他操作再次熔断，不用较早的成功覆盖新的故障。
			recovered := c.resilience.opens.Load() == generation
			if recovered {
				c.retryAfter.Store(0)
				c.resilience.failures = 0
				c.resilience.windowStart = time.Time{}
			}
			c.resilience.mu.Unlock()
			if recovered {
				c.resilience.recoveries.Add(1)
			}
		} else {
			c.retryAfter.Store(time.Now().Add(time.Duration(c.config.RecoveryBackoffMs) * time.Millisecond).UnixNano())
		}
		c.resilience.probe.Store(false)
	}, true
}

// 启动时做有界预连接/策略核验；不可用仍可启动并读回SQL，不放宽好友变更围栏。
func (c *Cache) Warmup(ctx context.Context) error {
	if c == nil {
		return nil
	}
	if err := c.ensurePolicy(ctx); err != nil {
		c.failure(ctx, err)
		return errors.New("好友权限缓存预热失败，读取暂时回查数据库")
	}
	return nil
}

func (c *Cache) logResilience() {
	r := &c.resilience
	r.mu.Lock()
	errorCounts, operations := r.errors, r.operations
	r.errors, r.operations = nil, nil
	pool, previous := *c.client.PoolStats(), r.previousPool
	r.previousPool = pool
	opens, recoveries := r.opens.Load(), r.recoveries.Load()
	openDelta, recoveryDelta := opens-r.previousOpens, recoveries-r.previousRecoveries
	r.previousOpens, r.previousRecoveries = opens, recoveries
	r.mu.Unlock()
	logx.Infow("chat_permission_cache_diagnostics", logx.Field("service", "social-rpc"),
		logx.Field("errorCounts", errorCounts), logx.Field("operations", operations),
		logx.Field("circuitOpenDelta", openDelta), logx.Field("recoveryDelta", recoveryDelta),
		logx.Field("circuitOpen", c.retryAfter.Load() != 0), logx.Field("probeInFlight", r.probe.Load()),
		logx.Field("poolSize", c.config.PoolSize), logx.Field("totalConns", pool.TotalConns), logx.Field("idleConns", pool.IdleConns),
		logx.Field("pendingRequests", pool.PendingRequests), logx.Field("poolTimeoutsDelta", pool.Timeouts-previous.Timeouts),
		logx.Field("poolWaitCountDelta", pool.WaitCount-previous.WaitCount), logx.Field("poolWaitDurationDeltaMs", float64(pool.WaitDurationNs-previous.WaitDurationNs)/float64(time.Millisecond)),
		logx.Field("poolStaleConnsDelta", pool.StaleConns-previous.StaleConns))
}
