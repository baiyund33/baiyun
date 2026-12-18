package permissioncache

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestTransientErrorAndLocalPoolWaitDoNotDisableWholeCache(t *testing.T) {
	c, _ := testCache(t)
	c.failure(context.Background(), operationError{"lookup", context.DeadlineExceeded})
	if c.retryAfter.Load() != 0 {
		t.Fatal("single transient disabled the process")
	}
	for i := 0; i < 100; i++ {
		c.failure(context.Background(), operationError{"lookup", redis.ErrPoolTimeout})
	}
	if c.retryAfter.Load() != 0 {
		t.Fatal("local pool saturation disabled healthy Redis")
	}
	for i := 1; i < c.config.FailureThreshold; i++ {
		c.failure(context.Background(), operationError{"lookup", context.DeadlineExceeded})
	}
	if c.retryAfter.Load() <= time.Now().UnixNano() {
		t.Fatal("sustained failures did not trip")
	}
}

func TestRecoveryAllowsOnlyOneProbeAndReopensOnFailure(t *testing.T) {
	c, _ := testCache(t)
	c.retryAfter.Store(time.Now().Add(-time.Millisecond).UnixNano())
	finish, allowed := c.allowLookup()
	if !allowed {
		t.Fatal("probe not admitted")
	}
	var admitted atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 500; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, ok := c.allowLookup()
			if ok {
				admitted.Add(1)
			}
			done(false)
		}()
	}
	wg.Wait()
	if admitted.Load() != 0 {
		t.Fatal("recovery thundering herd", admitted.Load())
	}
	finish(false)
	if c.retryAfter.Load() <= time.Now().UnixNano() {
		t.Fatal("failed probe reopened immediately")
	}
	c.retryAfter.Store(time.Now().Add(-time.Millisecond).UnixNano())
	finish, allowed = c.allowLookup()
	if !allowed {
		t.Fatal("probe stuck")
	}
	finish(true)
	if c.retryAfter.Load() != 0 || c.resilience.recoveries.Load() != 1 {
		t.Fatal("probe success did not close circuit")
	}
}

func TestPermissionCacheOutageRecoverAndRepeatedTTL(t *testing.T) {
	c, s := testCache(t)
	ctx := context.Background()
	var allowed atomic.Bool
	allowed.Store(true)
	var loads atomic.Int64
	loader := func(context.Context) (bool, error) { loads.Add(1); return allowed.Load(), nil }
	if err := c.Warmup(ctx); err != nil {
		t.Fatal(err)
	}
	for cycle := 0; cycle < 4; cycle++ {
		if cycle > 0 {
			s.FastForward(31 * time.Second)
		}
		before := loads.Load()
		for i := 0; i < 100; i++ {
			ok, err := c.Check(ctx, 1, 2, loader)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
		}
		if loads.Load() != before+1 {
			t.Fatal("TTL cycle did not reload once", loads.Load(), before)
		}
	}
	s.SetError("ERR injected unavailable")
	allowed.Store(false)
	for i := 0; i < 10; i++ {
		ok, err := c.Check(ctx, 1, 2, loader)
		if err != nil || ok {
			t.Fatal("outage allowed stale true", ok, err)
		}
	}
	if c.retryAfter.Load() == 0 {
		t.Fatal("outage did not trip")
	}
	if change, err := c.BeginChange(ctx, 1, 2); err == nil || change != nil {
		t.Fatal("outage allowed unfenced mutation")
	}
	s.SetError("")
	// 故障期间没有真实关系写入；新建围栏执行一次确认删除，不能直接复用旧allow。
	time.Sleep(time.Duration(c.config.RecoveryBackoffMs+10) * time.Millisecond)
	change, err := c.BeginChange(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err = change.Complete(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.Check(ctx, 1, 2, loader); err != nil || ok {
		t.Fatal("recovered stale permission", ok, err)
	}
	before := loads.Load()
	for i := 0; i < 100; i++ {
		ok, err := c.Check(ctx, 1, 2, loader)
		if err != nil || ok {
			t.Fatal(ok, err)
		}
	}
	if loads.Load() != before {
		t.Fatal("cache did not recover")
	}
	if c.resilience.recoveries.Load() == 0 {
		t.Fatal("missing successful recovery")
	}
}

func TestSuccessfulProbeDoesNotEraseNewerFailure(t *testing.T) {
	c, _ := testCache(t)
	c.retryAfter.Store(time.Now().Add(-time.Millisecond).UnixNano())
	finish, allowed := c.allowLookup()
	if !allowed {
		t.Fatal("probe not admitted")
	}
	c.failure(context.Background(), operationError{"fence_begin", errUnsafePolicy})
	finish(true)
	if c.retryAfter.Load() == 0 || c.resilience.recoveries.Load() != 0 {
		t.Fatal("older probe erased newer failure")
	}
}

type classifiedRedisError string

func (e classifiedRedisError) Error() string { return string(e) }
func (e classifiedRedisError) RedisError()   {}

func TestCacheErrorClassificationAndSanitizedWrapper(t *testing.T) {
	for _, tc := range []struct {
		err  error
		kind string
	}{
		{redis.ErrPoolTimeout, "pool_timeout"}, {redis.ErrPoolExhausted, "pool_exhausted"},
		{context.DeadlineExceeded, "context_deadline"}, {context.Canceled, "context_cancelled"},
		{&net.OpError{Op: "dial", Err: errors.New("secret:password@server")}, "dial_error"},
		{classifiedRedisError("WRONGPASS private password"), "wrongpass"},
		{classifiedRedisError("NOPERM private command"), "noperm"}, {errUnsafePolicy, "unsafe_policy"},
	} {
		wrapped := operationError{"lookup", tc.err}
		if got := errorClass(wrapped); got != tc.kind {
			t.Fatalf("%s != %s", got, tc.kind)
		}
		if strings.Contains(fmt.Sprint(wrapped), "private") || strings.Contains(fmt.Sprint(wrapped), "secret") {
			t.Fatal("driver text leaked")
		}
	}
	c, _ := testCache(t)
	opts := c.client.Options()
	if opts.MaxActiveConns != 64 || opts.PoolSize != 64 || opts.MinIdleConns != 8 || opts.DialerRetries != 1 || opts.DialTimeout != 500*time.Millisecond {
		t.Fatal("unbounded or cold pool", opts.PoolSize)
	}
}
