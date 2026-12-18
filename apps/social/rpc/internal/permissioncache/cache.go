// Package permissioncache缓存双向好友权限，数据库仍是最终数据源。
package permissioncache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/singleflight"
)

type Config struct {
	Enabled           bool   `json:",default=false"`
	Host              string `json:",default=redis:6379"`
	Pass              string `json:",optional"`
	Prefix            string `json:",default=baiyun:permission:v1"`
	TTLSeconds        int    `json:",default=30"`
	TimeoutMs         int    `json:",default=50"`
	FillTimeoutMs     int    `json:",default=2000"`
	DialTimeoutMs     int    `json:",default=500"`
	PoolSize          int    `json:",default=64"`
	MinIdleConns      int    `json:",default=8"`
	FailureThreshold  int    `json:",default=8"`
	RecoveryBackoffMs int    `json:",default=500"`
}

type counters struct {
	hits, misses, loads, fallbacks, errors             atomic.Uint64
	dirty, fenced, stale, shared, mutations, uncertain atomic.Uint64
}

type Stats struct {
	Hits, Misses, DBLoads, Fallbacks, CacheErrors                                      uint64
	DirtyLookups, FenceRejected, StaleFills, SharedResults, Mutations, UncertainWrites uint64
}

type Cache struct {
	resilience     resilienceState
	client         *redis.Client
	config         Config
	group          singleflight.Group
	retryAfter     atomic.Int64
	counts         counters
	statsMu        sync.Mutex
	previous       Stats
	closed         atomic.Bool
	stop           context.CancelFunc
	stopping       context.Context
	session        string
	policyVerified atomic.Bool
}

func New(conf Config) (*Cache, error) {
	if !conf.Enabled {
		return nil, nil
	}
	if conf.Host == "" {
		conf.Host = "redis:6379"
	}
	if conf.Prefix == "" {
		conf.Prefix = "baiyun:permission:v1"
	}
	if conf.TTLSeconds == 0 {
		conf.TTLSeconds = 30
	}
	if conf.TimeoutMs == 0 {
		conf.TimeoutMs = 50
	}
	if conf.FillTimeoutMs == 0 {
		conf.FillTimeoutMs = 2000
	}
	if conf.DialTimeoutMs == 0 {
		conf.DialTimeoutMs = 500
	}
	if conf.PoolSize == 0 {
		conf.PoolSize = 64
	}
	if conf.MinIdleConns == 0 {
		conf.MinIdleConns = 8
	}
	if conf.FailureThreshold == 0 {
		conf.FailureThreshold = 8
	}
	if conf.RecoveryBackoffMs == 0 {
		conf.RecoveryBackoffMs = 500
	}
	if strings.ContainsAny(conf.Prefix, " {}\r\n\t") || conf.TTLSeconds < 1 || conf.TTLSeconds > 300 || conf.TimeoutMs < 5 || conf.TimeoutMs > 1000 || conf.FillTimeoutMs < 100 || conf.FillTimeoutMs > 5000 {
		return nil, errors.New("好友权限缓存配置无效")
	}
	if conf.DialTimeoutMs < 50 || conf.DialTimeoutMs > 5000 || conf.PoolSize < 8 || conf.PoolSize > 256 || conf.MinIdleConns < 0 || conf.MinIdleConns > conf.PoolSize || conf.FailureThreshold < 1 || conf.FailureThreshold > 100 || conf.RecoveryBackoffMs < 100 || conf.RecoveryBackoffMs > 5000 {
		return nil, errors.New("好友权限缓存连接池或恢复配置无效")
	}
	if pass := os.Getenv("BAIYUN_REDIS_PASSWORD"); pass != "" {
		conf.Pass = pass
	}
	session, err := randomToken()
	if err != nil {
		return nil, errors.New("无法创建好友权限缓存代际")
	}
	timeout := time.Duration(conf.TimeoutMs) * time.Millisecond
	stopping, stop := context.WithCancel(context.Background())
	return &Cache{config: conf, stopping: stopping, stop: stop, session: session, client: redis.NewClient(&redis.Options{
		Addr: conf.Host, Password: conf.Pass, MaxRetries: -1,
		DialTimeout: time.Duration(conf.DialTimeoutMs) * time.Millisecond, ReadTimeout: timeout, WriteTimeout: timeout, PoolTimeout: timeout,
		PoolSize: conf.PoolSize, MaxActiveConns: conf.PoolSize, MinIdleConns: conf.MinIdleConns,
		MaxConcurrentDials: min(8, conf.PoolSize), DialerRetries: 1,
		ContextTimeoutEnabled: true,
	})}, nil
}

func (c *Cache) Close() error {
	if c == nil || !c.closed.CompareAndSwap(false, true) {
		return nil
	}
	c.stop()
	return c.client.Close()
}

func randomToken() (string, error) {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(token[:]), nil
}

func (c *Cache) pair(a, b int64) (string, error) {
	if a <= 0 || b <= 0 || a == b {
		return "", errors.New("好友权限账号参数无效")
	}
	if a > b {
		a, b = b, a
	}
	return c.config.Prefix + ":pair:" + strconv.FormatInt(a, 10) + ":" + strconv.FormatInt(b, 10), nil
}

// 版本过期后用随机新版本重建，不能复用旧版本。脏标记不自动过期，
// 防止进程崩溃或提交结果未知时重新启用可能过时的允许结果。
const lookupScript = `
local v = redis.call('GET', KEYS[1])
if not v then v = ARGV[1]; redis.call('SET', KEYS[1], v, 'PX', ARGV[3]) end
if redis.call('SCARD', KEYS[2]) > 0 then return {v, '', 1} end
return {v, redis.call('GET', ARGV[2] .. v) or '', 0}`

const putScript = `
if redis.call('GET', KEYS[1]) ~= ARGV[1] or redis.call('SCARD', KEYS[2]) > 0 then return 0 end
redis.call('SET', ARGV[2], ARGV[3], 'EX', ARGV[4])
return 1`

const beginScript = `
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
redis.call('SADD', KEYS[2], ARGV[1])
return 1`

const completeScript = `
redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3])
redis.call('SREM', KEYS[2], ARGV[1])
return 1`

func keys(pair string) []string { return []string{pair + ":version", pair + ":dirty"} }

// 新进程不复用旧进程的数据缓存，防止关闭缓存期间的变更在重新开启后被旧值覆盖。
// 围栏和关系版本仍跨进程共享。
func (c *Cache) dataPrefix(pair string) string { return pair + ":data:" + c.session + ":" }
func (c *Cache) versionLifetimeMs() int64 {
	return int64(c.config.TTLSeconds*2)*1000 + int64(c.config.FillTimeoutMs) + 1000
}

type snapshot struct {
	version, raw string
	dirty        bool
}

// 围栏不能被内存淘汰，否则提交后失效失败时可能重新使用旧授权。
// 首次使用核对noeviction；不满足条件时读回源、关系写入拒绝无围栏执行。
func (c *Cache) ensurePolicy(ctx context.Context) error {
	if c.policyVerified.Load() {
		return nil
	}
	_, err, _ := c.group.Do("redis-policy", func() (any, error) {
		if c.policyVerified.Load() {
			return nil, nil
		}
		if time.Now().UnixNano() < c.retryAfter.Load() {
			return nil, errors.New("权限缓存暂不可用")
		}
		// 首次连通/认证/策略检查使用独立建连预算，不能用热读50ms预算。
		bounded, cancel := context.WithTimeout(ctx, time.Duration(c.config.DialTimeoutMs)*time.Millisecond)
		defer cancel()
		started := time.Now()
		values, err := c.client.ConfigGet(bounded, "maxmemory-policy").Result()
		c.observeOperation("policy", started, err)
		if err != nil {
			return nil, operationError{"policy", err}
		}
		if values["maxmemory-policy"] != "noeviction" {
			return nil, operationError{"policy", errUnsafePolicy}
		}
		c.policyVerified.Store(true)
		return nil, nil
	})
	return err
}

func (c *Cache) lookup(ctx context.Context, pair string) (snapshot, error) {
	if err := c.ensurePolicy(ctx); err != nil {
		return snapshot{}, err
	}
	token, err := randomToken()
	if err != nil {
		return snapshot{}, err
	}
	bounded, cancel := context.WithTimeout(ctx, time.Duration(c.config.TimeoutMs)*time.Millisecond)
	defer cancel()
	started := time.Now()
	result, err := c.client.Eval(bounded, lookupScript, keys(pair), token, c.dataPrefix(pair), c.versionLifetimeMs()).Slice()
	c.observeOperation("lookup", started, err)
	if err != nil {
		return snapshot{}, operationError{"lookup", err}
	}
	if len(result) != 3 {
		return snapshot{}, errors.New("好友权限缓存响应无效")
	}
	v, vok := result[0].(string)
	raw, rok := result[1].(string)
	dirty, dok := result[2].(int64)
	if !vok || !rok || !dok || v == "" {
		return snapshot{}, errors.New("好友权限缓存响应无效")
	}
	return snapshot{v, raw, dirty != 0}, nil
}

type Loader func(context.Context) (bool, error)

func (c *Cache) load(ctx context.Context, loader Loader) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	c.counts.loads.Add(1)
	return loader(ctx)
}
func decode(raw string) (bool, bool) { return raw == "1", raw == "1" || raw == "0" }

// Check使用对称好友对作为键，两个方向复用同一权限结果。
// 版本不一致/写入围栏阻止缓存回填；Redis故障只影响读缓存，不放宽权限。
func (c *Cache) Check(ctx context.Context, a, b int64, loader Loader) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if c == nil {
		return loader(ctx)
	}
	pair, err := c.pair(a, b)
	if err != nil {
		return false, err
	}
	finishProbe, permitted := c.allowLookup()
	if c.closed.Load() || !permitted {
		finishProbe(false)
		c.counts.fallbacks.Add(1)
		return c.load(ctx, loader)
	}
	state, err := c.lookup(ctx, pair)
	if err != nil {
		if ctx.Err() != nil {
			finishProbe(false)
			return false, ctx.Err()
		}
		c.failure(ctx, err)
		finishProbe(false)
		c.counts.fallbacks.Add(1)
		return c.load(ctx, loader)
	}
	finishProbe(true)
	if state.dirty {
		c.counts.dirty.Add(1)
		c.counts.fallbacks.Add(1)
		return c.load(ctx, loader)
	}
	if allowed, ok := decode(state.raw); ok {
		c.counts.hits.Add(1)
		return allowed, nil
	}
	c.counts.misses.Add(1)
	result := c.group.DoChan(pair+":"+state.version, func() (value any, err error) {
		// 回源有独立上限；一个请求取消不能取消其他等待者共用的查询。
		fillCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(c.config.FillTimeoutMs)*time.Millisecond)
		stop := context.AfterFunc(c.stopping, cancel)
		defer stop()
		defer cancel()
		defer func() {
			if recover() != nil {
				value = nil
				err = errors.New("好友权限回源异常")
			}
		}()
		current, lookupErr := c.lookup(fillCtx, pair)
		if lookupErr != nil {
			c.failure(fillCtx, lookupErr)
			c.counts.fallbacks.Add(1)
			return c.load(fillCtx, loader)
		}
		if current.dirty || current.version != state.version {
			c.counts.fallbacks.Add(1)
			return c.load(fillCtx, loader)
		}
		if allowed, ok := decode(current.raw); ok {
			return allowed, nil
		}
		allowed, loadErr := c.load(fillCtx, loader)
		if loadErr != nil {
			return nil, loadErr
		} // 错误绝不写入缓存。
		raw := "0"
		if allowed {
			raw = "1"
		}
		bounded, done := context.WithTimeout(fillCtx, time.Duration(c.config.TimeoutMs)*time.Millisecond)
		started := time.Now()
		stored, putErr := c.client.Eval(bounded, putScript, keys(pair), state.version, c.dataPrefix(pair)+state.version, raw, c.config.TTLSeconds).Int64()
		c.observeOperation("fill", started, putErr)
		done()
		if putErr != nil {
			c.failure(fillCtx, operationError{"fill", putErr})
			return allowed, nil
		}
		if stored == 0 {
			c.counts.stale.Add(1)
			// 旧查询撞上好友变更，丢弃旧结果，再查一次当前数据库且不回填。
			return c.load(fillCtx, loader)
		}
		return allowed, nil
	})
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case r := <-result:
		if r.Shared {
			c.counts.shared.Add(1)
		}
		if r.Err != nil {
			return false, r.Err
		}
		allowed, ok := r.Val.(bool)
		if !ok {
			return false, errors.New("好友权限回源响应无效")
		}
		return allowed, nil
	}
}

type Change struct {
	cache       *Cache
	pair, token string
	once        sync.Once
	err         error
}

// BeginChange必须先于数据库变更成功建立围栏；否则不允许继续写关系。
func (c *Cache) BeginChange(ctx context.Context, a, b int64) (*Change, error) {
	if c == nil {
		return nil, nil
	}
	if err := c.ensurePolicy(ctx); err != nil {
		c.failure(ctx, err)
		c.counts.fenced.Add(1)
		return nil, errors.New("好友权限缓存写入围栏不可用")
	}
	pair, err := c.pair(a, b)
	if err != nil {
		return nil, err
	}
	token, err := randomToken()
	if err != nil {
		return nil, err
	}
	bounded, cancel := context.WithTimeout(ctx, time.Duration(c.config.TimeoutMs)*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err = c.client.Eval(bounded, beginScript, keys(pair), token, c.versionLifetimeMs()).Result()
	c.observeOperation("fence_begin", started, err)
	if err != nil {
		c.failure(ctx, operationError{"fence_begin", err})
		c.counts.fenced.Add(1)
		return nil, errors.New("好友权限缓存写入围栏不可用")
	}
	c.counts.mutations.Add(1)
	return &Change{cache: c, pair: pair, token: token}, nil
}

// Complete仅在数据库操作已确认成功（含确认无行变化）后调用。
// 失败不清除围栏，该好友对持续回查SQL；已经提交的业务不改判失败。
func (m *Change) Complete(ctx context.Context) error {
	if m == nil {
		return nil
	}
	m.once.Do(func() {
		token, err := randomToken()
		if err != nil {
			m.err = err
			m.cache.failure(ctx, operationError{"fence_complete", err})
			return
		}
		bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(m.cache.config.TimeoutMs)*time.Millisecond)
		defer cancel()
		started := time.Now()
		_, m.err = m.cache.client.Eval(bounded, completeScript, keys(m.pair), m.token, token, m.cache.versionLifetimeMs()).Result()
		m.cache.observeOperation("fence_complete", started, m.err)
		if m.err != nil {
			m.cache.failure(ctx, operationError{"fence_complete", m.err})
		}
	})
	return m.err
}

// 数据库报错可能包含提交结果未知，保守保留围栏，不靠TTL自动恢复授权缓存。
func (m *Change) Uncertain() {
	if m != nil {
		m.once.Do(func() {
			m.cache.counts.uncertain.Add(1)
			logx.Error("friend relationship outcome uncertain; permission pair remains uncached")
		})
	}
}

func (c *Cache) Stats() Stats {
	if c == nil {
		return Stats{}
	}
	return Stats{c.counts.hits.Load(), c.counts.misses.Load(), c.counts.loads.Load(), c.counts.fallbacks.Load(), c.counts.errors.Load(), c.counts.dirty.Load(), c.counts.fenced.Load(), c.counts.stale.Load(), c.counts.shared.Load(), c.counts.mutations.Load(), c.counts.uncertain.Load()}
}

// 由已有5秒诊断采样回调调用，不另外启动常驻goroutine。
func (c *Cache) LogStats() {
	if c == nil {
		return
	}
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	s, p := c.Stats(), c.previous
	c.previous = s
	logx.Infow("chat_permission_cache_stats", logx.Field("service", "social-rpc"),
		logx.Field("hits", s.Hits-p.Hits), logx.Field("misses", s.Misses-p.Misses), logx.Field("dbLoads", s.DBLoads-p.DBLoads),
		logx.Field("fallbacks", s.Fallbacks-p.Fallbacks), logx.Field("cacheErrors", s.CacheErrors-p.CacheErrors),
		logx.Field("dirtyLookups", s.DirtyLookups-p.DirtyLookups), logx.Field("staleFills", s.StaleFills-p.StaleFills),
		logx.Field("sharedResults", s.SharedResults-p.SharedResults), logx.Field("mutations", s.Mutations-p.Mutations),
		logx.Field("fenceRejected", s.FenceRejected-p.FenceRejected), logx.Field("uncertainWrites", s.UncertainWrites-p.UncertainWrites))
	c.logResilience()
}
