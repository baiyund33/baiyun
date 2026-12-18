package readcache

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

type payload struct {
	Name string `json:"name"`
}

func testCache(t *testing.T) (*Cache, *miniredis.Miniredis) {
	t.Helper()
	t.Setenv("BAIYUN_READ_CACHE_ENABLED", "true")
	t.Setenv("BAIYUN_REDIS_PASSWORD", "")
	server := miniredis.RunT(t)
	t.Setenv("BAIYUN_READ_CACHE_HOST", server.Addr())
	c, err := New(Config{Enabled: true, TTLSeconds: 10, TimeoutMs: 50})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, server
}

func TestHitsTTLIsolationAndGenerationInvalidation(t *testing.T) {
	c, server := testCache(t)
	ctx := context.Background()
	calls := 0
	load := func(context.Context) (*payload, error) { calls++; return &payload{Name: "first"}, nil }
	for i := 0; i < 2; i++ {
		v, err := Load(c, ctx, []string{Friends(17), Profiles}, "friends:17:p1", load)
		if err != nil || v.Name != "first" {
			t.Fatal(v, err)
		}
		v.Name = "changed by caller"
	}
	if calls != 1 || c.Stats().Hits < 1 {
		t.Fatal("cache did not hit or aliased caller values")
	}
	_, _ = Load(c, ctx, []string{Friends(18), Profiles}, "friends:18:p1", load)
	_, _ = Load(c, ctx, []string{Friends(17), Profiles}, "friends:17:p2", load)
	if calls != 3 {
		t.Fatal("users/pages mixed")
	}
	c.Invalidate(ctx, Friends(17))
	_, _ = Load(c, ctx, []string{Friends(17), Profiles}, "friends:17:p1", load)
	if calls != 4 {
		t.Fatal("friend invalidation failed")
	}
	_, _ = Load(c, ctx, []string{Friends(18), Profiles}, "friends:18:p1", load)
	if calls != 4 {
		t.Fatal("one-way invalidation changed other owner")
	}
	c.Invalidate(ctx, Profiles)
	_, _ = Load(c, ctx, []string{Friends(18), Profiles}, "friends:18:p1", load)
	if calls != 5 {
		t.Fatal("nickname epoch not shared")
	}
	server.FastForward(20 * time.Second)
	_, _ = Load(c, ctx, []string{Friends(18), Profiles}, "friends:18:p1", load)
	if calls != 6 {
		t.Fatal("TTL did not expire")
	}
}

func TestInvalidationFencesStaleInflightFill(t *testing.T) {
	c, _ := testCache(t)
	ctx := context.Background()
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = Load(c, ctx, []string{Friends(17), Profiles}, "friends:17:p1", func(context.Context) (*payload, error) { close(started); <-release; return &payload{Name: "old"}, nil })
	}()
	<-started
	c.Invalidate(ctx, Friends(17))
	close(release)
	<-finished
	calls := 0
	value, err := Load(c, ctx, []string{Friends(17), Profiles}, "friends:17:p1", func(context.Context) (*payload, error) { calls++; return &payload{Name: "new"}, nil })
	if err != nil || value.Name != "new" || calls != 1 {
		t.Fatal("old in-flight result resurrected current cache", value, err)
	}
}

func TestMissCoalescingCancelledWaiterAndErrorsNotCached(t *testing.T) {
	c, _ := testCache(t)
	var calls atomic.Int64
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	loader := func(ctx context.Context) (*payload, error) {
		calls.Add(1)
		once.Do(func() { close(started) })
		select {
		case <-release:
			return &payload{Name: "shared"}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	firstDone := make(chan error, 1)
	go func() { _, err := Load(c, ctx, []string{Friends(17)}, "coalesce", loader); firstDone <- err }()
	<-started
	var workers sync.WaitGroup
	workerStarted := make(chan struct{}, 20)
	for i := 0; i < 20; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			workerStarted <- struct{}{}
			v, err := Load(c, context.Background(), []string{Friends(17)}, "coalesce", loader)
			if err != nil || v.Name != "shared" {
				t.Error("shared load failed", err)
			}
		}()
	}
	for i := 0; i < 20; i++ {
		<-workerStarted
	}
	cancel()
	if !errors.Is(<-firstDone, context.Canceled) {
		t.Fatal("caller cancellation ignored")
	}
	close(release)
	workers.Wait()
	if calls.Load() != 1 {
		t.Fatal("concurrent misses not coalesced", calls.Load())
	}
	for i := 0; i < 2; i++ {
		_, err := Load(c, context.Background(), []string{Friends(17)}, "errors", func(context.Context) (*payload, error) { return nil, errors.New("database failed") })
		if err == nil {
			t.Fatal("loader error swallowed")
		}
	}
	v, err := Load(c, context.Background(), []string{Friends(17)}, "errors", func(context.Context) (*payload, error) { return &payload{Name: "recovered"}, nil })
	if err != nil || v.Name != "recovered" {
		t.Fatal("error was cached")
	}
}

func TestCorruptionAndRedisOutageFallBack(t *testing.T) {
	c, server := testCache(t)
	ctx := context.Background()
	calls := 0
	loader := func(context.Context) (*payload, error) { calls++; return &payload{Name: "database"}, nil }
	_, _ = Load(c, ctx, []string{Friends(17)}, "corrupt", loader)
	for _, key := range server.Keys() {
		if len(key) > 0 && keyContainsData(key) {
			_ = server.Set(key, "not-json")
		}
	}
	v, err := Load(c, ctx, []string{Friends(17)}, "corrupt", loader)
	if err != nil || v.Name != "database" || calls != 2 {
		t.Fatal("corrupt cache not recovered")
	}
	server.Close()
	v, err = Load(c, ctx, []string{Friends(17)}, "outage", loader)
	if err != nil || v.Name != "database" {
		t.Fatal("Redis outage failed business", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	c.Invalidate(cancelled, Friends(17)) // bounded best effort; never panics on committed write.
	if c.Stats().Fallbacks == 0 {
		t.Fatal("outage not observed")
	}
}
func keyContainsData(s string) bool {
	for i := 0; i+6 <= len(s); i++ {
		if s[i:i+6] == ":data:" {
			return true
		}
	}
	return false
}

func TestRedisBlackholeIsBoundedAndDisabledIsNoOp(t *testing.T) {
	t.Setenv("BAIYUN_READ_CACHE_ENABLED", "false")
	disabled, err := New(Config{})
	if err != nil || disabled != nil {
		t.Fatal("disabled cache tried Redis")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var connections sync.WaitGroup
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			go func() { defer connections.Done(); defer conn.Close(); <-done }()
		}
	}()
	t.Setenv("BAIYUN_READ_CACHE_ENABLED", "true")
	t.Setenv("BAIYUN_READ_CACHE_HOST", listener.Addr().String())
	t.Setenv("BAIYUN_REDIS_PASSWORD", "")
	c, err := New(Config{TimeoutMs: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	begin := time.Now()
	v, err := Load(c, context.Background(), []string{Friends(17)}, "blackhole", func(context.Context) (*payload, error) { return &payload{Name: "fallback"}, nil })
	if err != nil || v.Name != "fallback" || time.Since(begin) > time.Second {
		t.Fatal("unresponsive Redis blocked fallback", err, time.Since(begin))
	}
}

func TestAuthenticationAndSharedInvalidationAcrossClients(t *testing.T) {
	c, server := testCache(t)
	server.RequireAuth("only-test-password")
	t.Setenv("BAIYUN_REDIS_PASSWORD", "only-test-password")
	writer, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	reader, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	ctx := context.Background()
	calls := 0
	load := func() (*payload, error) {
		return Load(reader, ctx, []string{Friends(17), Profiles}, "authenticated", func(context.Context) (*payload, error) { calls++; return &payload{Name: "shared"}, nil })
	}
	if _, err := load(); err != nil {
		t.Fatal(err)
	}
	_, _ = load()
	if calls != 1 {
		t.Fatal("authenticated cache not hit")
	}
	writer.Invalidate(ctx, Profiles)
	_, _ = load()
	if calls != 2 {
		t.Fatal("cross-client invalidation failed")
	}
	v, err := Load(c, ctx, []string{Friends(17)}, "bad-auth", func(context.Context) (*payload, error) { return &payload{Name: "database"}, nil })
	if err != nil || v.Name != "database" || c.Stats().Fallbacks == 0 {
		t.Fatal("wrong Redis password broke DB fallback")
	}
}

func TestSharedLoaderPanicBecomesError(t *testing.T) {
	c, _ := testCache(t)
	_, err := Load(c, context.Background(), []string{Friends(17)}, "panic", func(context.Context) (*payload, error) { panic("private diagnostic") })
	if err == nil || err.Error() != "read cache loader failed" {
		t.Fatal("loader panic not contained", err)
	}
}

func TestInvalidateBatchSplitsLargeNamespacesAndReturnsError(t *testing.T) {
	c, server := testCache(t)
	ctx := context.Background()

	namespaces := make([]string, 0, 250)
	for i := int64(1); i <= 250; i++ {
		namespaces = append(namespaces, Friends(i))
	}
	// 先预热首尾两个用户的缓存。
	calls := map[int64]int{}
	for _, uid := range []int64{1, 250} {
		_, err := Load(c, ctx, []string{Friends(uid)}, "batch", func(context.Context) (*payload, error) {
			calls[uid]++
			return &payload{Name: "v1"}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := c.InvalidateBatch(ctx, 100, namespaces); err != nil {
		t.Fatal("InvalidateBatch failed:", err)
	}
	for _, uid := range []int64{1, 250} {
		_, err := Load(c, ctx, []string{Friends(uid)}, "batch", func(context.Context) (*payload, error) {
			calls[uid]++
			return &payload{Name: "v2"}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if calls[uid] != 2 {
			t.Fatalf("user %d was not invalidated by InvalidateBatch", uid)
		}
	}
	// Redis 故障时必须向异步消费者返回 error。
	server.Close()
	if err := c.InvalidateBatch(ctx, 100, []string{Friends(1)}); err == nil {
		t.Fatal("expected error from InvalidateBatch when Redis is down")
	}
}
