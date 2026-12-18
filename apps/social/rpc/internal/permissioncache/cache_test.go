package permissioncache

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/alicebob/miniredis/v2/server"
)

func testCache(t *testing.T) (*Cache, *miniredis.Miniredis) {
	t.Helper()
	t.Setenv("BAIYUN_REDIS_PASSWORD", "")
	s := miniredis.RunT(t)
	// miniredis不实现CONFIG GET；补充本部署所需的策略探测响应。
	if err := s.Server().Register("CONFIG", func(peer *server.Peer, _ string, _ []string) {
		peer.WriteLen(2)
		peer.WriteBulk("maxmemory-policy")
		peer.WriteBulk("noeviction")
	}); err != nil {
		t.Fatal(err)
	}
	c, err := New(Config{Enabled: true, Host: s.Addr(), TTLSeconds: 30, TimeoutMs: 100, FillTimeoutMs: 1000})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, s
}

func TestPermissionCacheNewProcessNeverReusesDataFromDisabledPeriod(t *testing.T) {
	c, s := testCache(t)
	_, _ = c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { return true, nil })
	_ = c.Close()
	// 缓存关闭期间数据库关系发生变化，重新开启必须冷启动。
	next, err := New(Config{Enabled: true, Host: s.Addr()})
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if ok, err := next.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { return false, nil }); err != nil || ok {
		t.Fatalf("re-enabled cache reused stale allow: %v %v", ok, err)
	}
}

func TestPermissionCacheUnsafeEvictionPolicyBypassesReadsAndRejectsWrites(t *testing.T) {
	t.Setenv("BAIYUN_REDIS_PASSWORD", "")
	s := miniredis.RunT(t)
	if err := s.Server().Register("CONFIG", func(peer *server.Peer, _ string, _ []string) {
		peer.WriteLen(2)
		peer.WriteBulk("maxmemory-policy")
		peer.WriteBulk("allkeys-lru")
	}); err != nil {
		t.Fatal(err)
	}
	c, err := New(Config{Enabled: true, Host: s.Addr()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if ok, err := c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { return false, nil }); err != nil || ok {
		t.Fatalf("unsafe policy read did not bypass: %v %v", ok, err)
	}
	if change, err := c.BeginChange(context.Background(), 1, 2); err == nil || change != nil {
		t.Fatal("unsafe policy permitted unfenced write")
	}
}

func waitFor(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal("expected concurrent progress")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPermissionCacheCanonicalPairNegativeTTLAndCorruption(t *testing.T) {
	c, s := testCache(t)
	ctx := context.Background()
	calls := 0
	loader := func(context.Context) (bool, error) { calls++; return true, nil }
	for _, pair := range [][2]int64{{16, 17}, {17, 16}} {
		if ok, err := c.Check(ctx, pair[0], pair[1], loader); err != nil || !ok {
			t.Fatalf("%v %v", ok, err)
		}
	}
	if calls != 1 {
		t.Fatalf("reversed pair missed: %d", calls)
	}
	negative := func(context.Context) (bool, error) { calls++; return false, nil }
	for i := 0; i < 2; i++ {
		if ok, err := c.Check(ctx, 16, 18, negative); err != nil || ok {
			t.Fatalf("negative %v %v", ok, err)
		}
	}
	if calls != 2 {
		t.Fatal("false was not cached")
	}
	pair, _ := c.pair(16, 17)
	v, _ := s.Get(pair + ":version")
	s.Set(c.dataPrefix(pair)+v, "corrupted")
	if ok, err := c.Check(ctx, 16, 17, loader); err != nil || !ok || calls != 3 {
		t.Fatalf("corruption not repaired: %v %v calls=%d", ok, err, calls)
	}
	s.FastForward(31 * time.Second)
	if _, err := c.Check(ctx, 16, 17, loader); err != nil || calls != 4 {
		t.Fatalf("TTL failed: %v calls=%d", err, calls)
	}
	// 版本标记过期后不能访问仍存活在其他代际的数据。
	s.Del(pair + ":version")
	if _, err := c.Check(ctx, 16, 17, loader); err != nil || calls != 5 {
		t.Fatalf("version reset reused stale data: %v", err)
	}
}

func TestPermissionCacheErrorsNotCachedAndRedisOutageFallsBack(t *testing.T) {
	c, s := testCache(t)
	failure := errors.New("database failed")
	for i := 0; i < 2; i++ {
		if _, err := c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { return false, failure }); !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
	if c.Stats().DBLoads != 2 {
		t.Fatal("SQL error was cached")
	}
	if _, err := c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { panic("private payload") }); err == nil || err.Error() != "好友权限回源异常" {
		t.Fatal("panic not contained", err)
	}
	s.SetError("redis unavailable")
	if ok, err := c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { return false, nil }); err != nil || ok {
		t.Fatalf("Redis outage bypass failed: %v %v", ok, err)
	}
	if c.Stats().Fallbacks == 0 || c.Stats().CacheErrors == 0 {
		t.Fatal("missing failure counters")
	}
	if _, err := c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { return false, failure }); !errors.Is(err, failure) {
		t.Fatal("fallback swallowed database error", err)
	}
}

func TestPermissionCacheMutationInvalidatesBothDirectionsAndNegative(t *testing.T) {
	c, _ := testCache(t)
	ctx := context.Background()
	allowed := true
	calls := 0
	loader := func(context.Context) (bool, error) { calls++; return allowed, nil }
	_, _ = c.Check(ctx, 16, 17, loader)
	change, err := c.BeginChange(ctx, 17, 16)
	if err != nil {
		t.Fatal(err)
	}
	allowed = false // 单方删除后双向权限均应拒绝。
	if ok, err := c.Check(ctx, 16, 17, loader); err != nil || ok {
		t.Fatalf("dirty cache used old allow: %v %v", ok, err)
	}
	if err := change.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]int64{{17, 16}, {16, 17}} {
		if ok, err := c.Check(ctx, pair[0], pair[1], loader); err != nil || ok {
			t.Fatalf("deletion not invalidated: %v %v", ok, err)
		}
	}
	if calls != 3 {
		t.Fatalf("unexpected read count %d", calls)
	}
	change, err = c.BeginChange(ctx, 16, 17)
	if err != nil {
		t.Fatal(err)
	}
	allowed = true // 同意好友申请必须使负缓存失效。
	if err := change.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.Check(ctx, 17, 16, loader); err != nil || !ok {
		t.Fatalf("negative cache survived acceptance: %v %v", ok, err)
	}
}

func TestPermissionCacheStaleInflightFillIsRejected(t *testing.T) {
	c, _ := testCache(t)
	ctx := context.Background()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int64
	var allowed atomic.Bool
	allowed.Store(true)
	loader := func(context.Context) (bool, error) {
		n := calls.Add(1)
		snapshot := allowed.Load()
		if n == 1 {
			close(started)
			<-release
		}
		return snapshot, nil
	}
	type result struct {
		allowed bool
		err     error
	}
	done := make(chan result, 1)
	go func() { ok, err := c.Check(ctx, 16, 17, loader); done <- result{ok, err} }()
	<-started
	change, err := c.BeginChange(ctx, 16, 17)
	if err != nil {
		t.Fatal(err)
	}
	allowed.Store(false)
	if err := change.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	close(release)
	select {
	case r := <-done:
		if r.err != nil || r.allowed {
			t.Fatalf("stale allow returned: %+v", r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stale load did not stop")
	}
	if c.Stats().StaleFills != 1 || calls.Load() != 2 {
		t.Fatalf("stale result not reloaded: %+v", c.Stats())
	}
	if ok, err := c.Check(ctx, 17, 16, loader); err != nil || ok {
		t.Fatalf("stale allow cached: %v %v", ok, err)
	}
}

func TestPermissionCacheSingleflightAndCancelledWaiter(t *testing.T) {
	c, _ := testCache(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	var loads atomic.Int64
	loader := func(fillCtx context.Context) (bool, error) {
		if loads.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			return true, fillCtx.Err()
		case <-fillCtx.Done():
			return false, fillCtx.Err()
		}
	}
	first := make(chan error, 1)
	go func() { _, err := c.Check(ctx, 1, 2, loader); first <- err }()
	<-started
	var wg sync.WaitGroup
	errorsOut := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := c.Check(context.Background(), 2, 1, loader)
			if err == nil && !ok {
				err = errors.New("permission unexpectedly denied")
			}
			errorsOut <- err
		}()
	}
	waitFor(t, func() bool { return c.Stats().Misses >= 21 })
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiter cancellation=%v", err)
	}
	close(release)
	wg.Wait()
	close(errorsOut)
	for err := range errorsOut {
		if err != nil {
			t.Fatal(err)
		}
	}
	if loads.Load() != 1 || c.Stats().SharedResults == 0 {
		t.Fatalf("misses not coalesced: loads=%d stats=%+v", loads.Load(), c.Stats())
	}
}

func TestPermissionCacheConcurrentFencesAndUncertainOutcome(t *testing.T) {
	c, s := testCache(t)
	ctx := context.Background()
	a, err := c.BeginChange(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.BeginChange(ctx, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	pair, _ := c.pair(1, 2)
	if s.Exists(pair+":dirty") == false {
		t.Fatal("one writer cleared another writer's fence")
	}
	s.FastForward(10 * time.Minute)
	if !s.Exists(pair + ":dirty") {
		t.Fatal("uncertain mutation fence expired")
	}
	b.Uncertain()
	var calls int
	loader := func(context.Context) (bool, error) { calls++; return false, nil }
	for i := 0; i < 2; i++ {
		_, err := c.Check(ctx, 1, 2, loader)
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 || c.Stats().UncertainWrites != 1 {
		t.Fatalf("uncertain result cached: %d %+v", calls, c.Stats())
	}
}

func TestPermissionCacheFenceFailuresAndCancelledCompletion(t *testing.T) {
	c, s := testCache(t)
	ctx := context.Background()
	s.SetError("outage")
	if change, err := c.BeginChange(ctx, 1, 2); err == nil || change != nil {
		t.Fatal("mutation allowed without fence")
	}
	s.SetError("")
	c.retryAfter.Store(0) // 模拟故障退避已结束，再检查恢复后的围栏操作。
	change, err := c.BeginChange(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	s.SetError("completion unavailable")
	if err := change.Complete(ctx); err == nil {
		t.Fatal("completion error hidden")
	}
	s.SetError("")
	c.retryAfter.Store(0)
	for i := 0; i < 2; i++ {
		ok, err := c.Check(ctx, 1, 2, func(context.Context) (bool, error) { return false, nil })
		if err != nil || ok {
			t.Fatalf("stale result after completion failure: %v %v", ok, err)
		}
	}
	if c.Stats().DBLoads != 2 || c.Stats().DirtyLookups != 2 {
		t.Fatal("failed completion enabled caching")
	}
	other, err := c.BeginChange(ctx, 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := other.Complete(cancelled); err != nil {
		t.Fatalf("post-commit caller cancellation prevented invalidation: %v", err)
	}
	if _, err := c.Check(cancelled, 3, 4, func(context.Context) (bool, error) { t.Fatal("cancelled request reached SQL"); return false, nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestPermissionCacheRedisAuthenticationAndBlackholeAreBounded(t *testing.T) {
	t.Run("authenticated", func(t *testing.T) {
		c, s := testCache(t)
		s.RequireAuth("test-only-password")
		_ = c.Close()
		authed, err := New(Config{Enabled: true, Host: s.Addr(), Pass: "test-only-password"})
		if err != nil {
			t.Fatal(err)
		}
		defer authed.Close()
		loads := 0
		for i := 0; i < 2; i++ {
			ok, err := authed.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { loads++; return true, nil })
			if err != nil || !ok {
				t.Fatalf("authenticated lookup %v %v", ok, err)
			}
		}
		if loads != 1 {
			t.Fatal("empty env overrode configured authentication")
		}
	})
	t.Run("blackhole", func(t *testing.T) {
		t.Setenv("BAIYUN_REDIS_PASSWORD", "")
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		connections := make(chan net.Conn, 16)
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				connections <- conn
			}
		}()
		defer func() {
			_ = listener.Close()
			<-done
			for {
				select {
				case conn := <-connections:
					_ = conn.Close()
				default:
					return
				}
			}
		}()
		c, err := New(Config{Enabled: true, Host: listener.Addr().String(), TimeoutMs: 50})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		started := time.Now()
		loads := 0
		ok, err := c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { loads++; return false, nil })
		if err != nil || ok || loads != 1 || time.Since(started) > time.Second {
			t.Fatalf("unbounded blackhole fallback: allowed=%v err=%v loads=%d duration=%s", ok, err, loads, time.Since(started))
		}
	})
}

func TestPermissionCacheDisabledBoundsAndClosed(t *testing.T) {
	c, err := New(Config{})
	if c != nil || err != nil {
		t.Fatal("disabled cache initialized")
	}
	if ok, err := c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { return true, nil }); err != nil || !ok {
		t.Fatal("disabled did not use SQL")
	}
	if _, err := c.BeginChange(context.Background(), 1, 2); err != nil {
		t.Fatal(err)
	}
	for _, conf := range []Config{{Enabled: true, TTLSeconds: -1}, {Enabled: true, TTLSeconds: 301}, {Enabled: true, TimeoutMs: 1}, {Enabled: true, FillTimeoutMs: 99}, {Enabled: true, Prefix: "unsafe prefix"}} {
		if c, err := New(conf); err == nil {
			if c != nil {
				_ = c.Close()
			}
			t.Fatalf("invalid configuration accepted: %+v", conf)
		}
	}
	c, _ = testCache(t)
	if _, err := c.Check(context.Background(), 1, 1, func(context.Context) (bool, error) { t.Fatal("invalid pair reached DB"); return false, nil }); err == nil {
		t.Fatal("invalid pair allowed")
	}
	_ = c.Close()
	_ = c.Close()
	if ok, err := c.Check(context.Background(), 1, 2, func(context.Context) (bool, error) { return false, nil }); err != nil || ok {
		t.Fatal("closed cache did not bypass")
	}
}
