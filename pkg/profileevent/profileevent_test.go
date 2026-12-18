package profileevent

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baiyun/pkg/readcache"

	"github.com/alicebob/miniredis/v2"
	"github.com/segmentio/kafka-go"
)

type stubWriter struct {
	mu       sync.Mutex
	messages []kafka.Message
	ctxErr   error
	writeErr error
	closed   bool
}

func (w *stubWriter) WriteMessages(ctx context.Context, msgs ...kafka.Message) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ctxErr = ctx.Err()
	if w.writeErr != nil {
		return w.writeErr
	}
	w.messages = append(w.messages, msgs...)
	return nil
}

func (w *stubWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	return nil
}

func TestProducerPublishUsesWithoutCancelAndUserIDKey(t *testing.T) {
	writer := &stubWriter{}
	p := &Producer{writer: writer, timeout: 500 * time.Millisecond}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	event, err := NewEvent(TypeUpdated, 18)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Publish(cancelled, event); err != nil {
		t.Fatal("cancelled caller ctx should not abort best-effort publish:", err)
	}
	if writer.ctxErr != nil {
		t.Fatal("writer received cancelled ctx:", writer.ctxErr)
	}
	if len(writer.messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(writer.messages))
	}
	if string(writer.messages[0].Key) != "18" {
		t.Fatalf("expected kafka key 18, got %q", string(writer.messages[0].Key))
	}
	var decoded Event
	if err := json.Unmarshal(writer.messages[0].Value, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.UserID != 18 || decoded.Type != TypeUpdated || decoded.Version != EventVersion {
		t.Fatalf("unexpected decoded event: %+v", decoded)
	}
	if err := p.Close(); err != nil || !writer.closed {
		t.Fatal("producer close did not close writer")
	}

	// 禁用配置默认返回 nil，不强依赖 Broker。
	t.Setenv("BAIYUN_PROFILE_EVENTS_ENABLED", "false")
	disabled, err := NewProducer(ProducerConfig{})
	if err != nil || disabled != nil {
		t.Fatalf("disabled producer should return nil, got (%v, %v)", disabled, err)
	}
}

type stubFollowerFinder struct {
	mu           sync.Mutex
	followers    map[int64][]int64
	afterHistory []int64
	failTimes    int
	nonMonotonic bool
}

func (f *stubFollowerFinder) FindFollowerIDsAfter(_ context.Context, friendUserID, afterUserID, limit int64) ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failTimes > 0 {
		f.failTimes--
		return nil, errors.New("temporary mysql error")
	}
	f.afterHistory = append(f.afterHistory, afterUserID)
	if f.nonMonotonic {
		return []int64{afterUserID}, nil
	}
	all := f.followers[friendUserID]
	result := make([]int64, 0, limit)
	for _, id := range all {
		if id > afterUserID {
			result = append(result, id)
			if int64(len(result)) >= limit {
				break
			}
		}
	}
	return result, nil
}

type spyInvalidator struct {
	inner       *readcache.Cache
	batchSizes  []int
	batchCalls  [][]string
	failTimes   int
	onCallStart func()
}

func (s *spyInvalidator) InvalidateBatch(ctx context.Context, batchSize int, namespaces []string) error {
	if s.onCallStart != nil {
		s.onCallStart()
	}
	if s.failTimes > 0 {
		s.failTimes--
		return errors.New("temporary redis error")
	}
	s.batchSizes = append(s.batchSizes, batchSize)
	copied := append([]string(nil), namespaces...)
	s.batchCalls = append(s.batchCalls, copied)
	return s.inner.InvalidateBatch(ctx, batchSize, namespaces)
}

func TestConsumerCursorBatchAndTargetedInvalidation(t *testing.T) {
	server := miniredis.RunT(t)
	t.Setenv("BAIYUN_READ_CACHE_ENABLED", "true")
	t.Setenv("BAIYUN_READ_CACHE_HOST", server.Addr())
	t.Setenv("BAIYUN_REDIS_PASSWORD", "")
	cache, err := readcache.New(readcache.Config{TTLSeconds: 60, TimeoutMs: 100})
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()

	ctx := context.Background()
	type page struct{ Name string }
	loads := map[int64]int{}
	loadUser := func(uid int64) {
		t.Helper()
		_, err := readcache.Load(cache, ctx, []string{readcache.Friends(uid)}, "page:1", func(context.Context) (*page, error) {
			loads[uid]++
			return &page{Name: "cached"}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// 用户 1,2,3,4,5 是用户 18 的好友；用户 99 与 18 无关。
	for _, uid := range []int64{1, 2, 3, 4, 5, 99} {
		loadUser(uid)
	}

	finder := &stubFollowerFinder{
		followers: map[int64][]int64{18: {1, 2, 3, 4, 5}},
	}
	spy := &spyInvalidator{inner: cache}
	consumer := &Consumer{
		finder:              finder,
		invalidator:         spy,
		queryBatchSize:      2,
		invalidateBatchSize: 2,
		handleTimeout:       2 * time.Second,
	}

	event, _ := NewEvent(TypeUpdated, 18)
	count, err := consumer.HandleEvent(ctx, event)
	if err != nil || count != 5 {
		t.Fatalf("expected 5 followers invalidated, got (%d, %v)", count, err)
	}
	// 验证游标分批查询：after = 0 -> 2 -> 4。
	wantAfter := []int64{0, 2, 4}
	if len(finder.afterHistory) != len(wantAfter) {
		t.Fatalf("unexpected cursor query batches: %v", finder.afterHistory)
	}
	for i, want := range wantAfter {
		if finder.afterHistory[i] != want {
			t.Fatalf("cursor[%d] = %d, want %d", i, finder.afterHistory[i], want)
		}
	}
	if len(spy.batchCalls) != 3 {
		t.Fatalf("expected 3 batched invalidation calls, got %d", len(spy.batchCalls))
	}

	// 18 的 5 个好友都应缓存失效并回源；陌生人 99 必须继续命中缓存！
	for _, uid := range []int64{1, 2, 3, 4, 5, 99} {
		loadUser(uid)
	}
	for _, uid := range []int64{1, 2, 3, 4, 5} {
		if loads[uid] != 2 {
			t.Fatalf("follower %d was not invalidated (loads=%d)", uid, loads[uid])
		}
	}
	if loads[99] != 1 {
		t.Fatalf("unrelated user 99 cache was unexpectedly invalidated (loads=%d)", loads[99])
	}

	// 防非递增游标死循环保护。
	finder.nonMonotonic = true
	if _, err := consumer.HandleEvent(ctx, event); err == nil {
		t.Fatal("expected error for non-monotonic follower cursor")
	}
}

type stubReader struct {
	mu           sync.Mutex
	messages     []kafka.Message
	idx          int
	committed    []kafka.Message
	commitCtxErr error
	closed       bool
	drained      chan struct{}
	drainOnce    sync.Once
}

func (r *stubReader) FetchMessage(ctx context.Context) (kafka.Message, error) {
	r.mu.Lock()
	if r.idx < len(r.messages) {
		msg := r.messages[r.idx]
		r.idx++
		r.mu.Unlock()
		return msg, nil
	}
	r.drainOnce.Do(func() {
		if r.drained != nil {
			close(r.drained)
		}
	})
	r.mu.Unlock()
	<-ctx.Done()
	return kafka.Message{}, ctx.Err()
}

func (r *stubReader) CommitMessages(ctx context.Context, msgs ...kafka.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commitCtxErr = ctx.Err()
	r.committed = append(r.committed, msgs...)
	return nil
}

func (r *stubReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	return nil
}

func TestConsumerPoisonMessageSkippedAndTransientFailureRetries(t *testing.T) {
	validEvent, _ := NewEvent(TypeDeleted, 20)
	validBytes, _ := json.Marshal(validEvent)

	reader := &stubReader{
		messages: []kafka.Message{
			{Topic: DefaultTopic, Partition: 0, Offset: 10, Key: []byte("bad"), Value: []byte("{not-json")},
			{Topic: DefaultTopic, Partition: 0, Offset: 11, Key: []byte("20"), Value: validBytes},
		},
		drained: make(chan struct{}),
	}
	finder := &stubFollowerFinder{
		followers: map[int64][]int64{20: {101, 102}},
		failTimes: 2, // 前 2 次模拟 MySQL 临时抖动
	}
	spy := &spyInvalidator{}
	consumer := &Consumer{
		reader:              reader,
		finder:              finder,
		invalidator:         spy,
		queryBatchSize:      10,
		invalidateBatchSize: 10,
		handleTimeout:       time.Second,
		baseBackoff:         5 * time.Millisecond,
		maxBackoff:          20 * time.Millisecond,
	}

	task, err := StartTask(context.Background(), consumer)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-reader.drained:
	case <-time.After(2 * time.Second):
		t.Fatal("consumer did not drain messages in time")
	}
	if err := task.Stop(); err != nil {
		t.Fatal(err)
	}
	// 再次 Stop 必须幂等。
	if err := task.Stop(); err != nil {
		t.Fatal(err)
	}

	reader.mu.Lock()
	defer reader.mu.Unlock()
	if !reader.closed {
		t.Fatal("reader was not closed on Stop")
	}
	// 毒丸(offset 10)被跳过提交，正常消息(offset 11)重试成功后提交。
	if len(reader.committed) != 2 || reader.committed[0].Offset != 10 || reader.committed[1].Offset != 11 {
		t.Fatalf("unexpected committed messages: %+v", reader.committed)
	}
	if len(spy.batchCalls) != 1 || len(spy.batchCalls[0]) != 2 {
		t.Fatalf("expected 1 invalidation batch of 2 followers, got %+v", spy.batchCalls)
	}
}

func TestConsumerGracefulStopCommitsCompletedEventWithWithoutCancel(t *testing.T) {
	validEvent, _ := NewEvent(TypeUpdated, 30)
	validBytes, _ := json.Marshal(validEvent)

	reader := &stubReader{
		messages: []kafka.Message{
			{Topic: DefaultTopic, Partition: 0, Offset: 1, Key: []byte("30"), Value: validBytes},
		},
	}
	finder := &stubFollowerFinder{
		followers: map[int64][]int64{30: {201}},
	}
	started := make(chan struct{})
	release := make(chan struct{})
	var stopCalled atomic.Bool
	spy := &spyInvalidator{
		onCallStart: func() {
			close(started)
			<-release
		},
	}
	consumer := &Consumer{
		reader:              reader,
		finder:              finder,
		invalidator:         spy,
		queryBatchSize:      10,
		invalidateBatchSize: 10,
		handleTimeout:       time.Second,
		baseBackoff:         5 * time.Millisecond,
		maxBackoff:          20 * time.Millisecond,
	}

	task, err := StartTask(context.Background(), consumer)
	if err != nil {
		t.Fatal(err)
	}
	<-started

	stopped := make(chan error, 1)
	go func() {
		stopCalled.Store(true)
		stopped <- task.Stop()
	}()
	// 给 Stop 一点时间触发 cancel，再放行收尾提交。
	time.Sleep(15 * time.Millisecond)
	close(release)

	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stop timed out")
	}

	reader.mu.Lock()
	defer reader.mu.Unlock()
	if !stopCalled.Load() || !reader.closed {
		t.Fatal("consumer was not stopped cleanly")
	}
	if len(reader.committed) != 1 || reader.committed[0].Offset != 1 {
		t.Fatalf("completed message was not committed during shutdown: %+v", reader.committed)
	}
	if reader.commitCtxErr != nil {
		t.Fatalf("commit ctx should ignore outer cancellation via WithoutCancel, got %v", reader.commitCtxErr)
	}
}
