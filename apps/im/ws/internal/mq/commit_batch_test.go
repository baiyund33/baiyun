package mq

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/connection"
	"github.com/segmentio/kafka-go"
)

type batchTestReader struct {
	queue    []kafka.Message // 仅消费循环访问。
	endErr   error
	onIdle   func(context.Context)
	onCommit func(context.Context) error
	mu       sync.Mutex
	commits  [][]kafka.Message
	closed   bool
}

func (r *batchTestReader) FetchMessage(ctx context.Context) (kafka.Message, error) {
	if len(r.queue) > 0 {
		message := r.queue[0]
		r.queue = r.queue[1:]
		return message, nil
	}
	if r.endErr != nil {
		return kafka.Message{}, r.endErr
	}
	if r.onIdle != nil {
		r.onIdle(ctx)
	}
	<-ctx.Done()
	return kafka.Message{}, ctx.Err()
}

func (r *batchTestReader) CommitMessages(ctx context.Context, messages ...kafka.Message) error {
	r.mu.Lock()
	closed := r.closed
	r.commits = append(r.commits, append([]kafka.Message(nil), messages...))
	r.mu.Unlock()
	if closed {
		return errors.New("reader closed before tail commit")
	}
	if r.onCommit != nil {
		return r.onCommit(ctx)
	}
	return nil
}
func (r *batchTestReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	return nil
}

type batchTestStore func(context.Context, *immodels.ChatLog) (bool, error)

func (f batchTestStore) InsertIfAbsent(ctx context.Context, message *immodels.ChatLog) (bool, error) {
	return f(ctx, message)
}

func batchTestMessages(t *testing.T, count int) []kafka.Message {
	t.Helper()
	result := make([]kafka.Message, count)
	for i := range result {
		event, err := NewChatEvent(1, 2, "batch test")
		if err != nil {
			t.Fatal(err)
		}
		body, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		result[i] = kafka.Message{Topic: "messages", Partition: i % 3, Offset: int64(i / 3), Key: []byte(event.ConversationID), Value: body}
	}
	return result
}

func batchTestConsumer(reader *batchTestReader, store chatStore) *Consumer {
	return &Consumer{reader: reader, store: store, connections: connection.NewManager()}
}

func runBatchTestQueue(ctx context.Context, consumer *Consumer, messages []kafka.Message) error {
	queue := make(chan kafka.Message, len(messages))
	for _, message := range messages {
		queue <- message
	}
	close(queue)
	return consumer.runPartitionQueue(ctx, queue, nil)
}

func TestCommitBatchThresholdAndPartitionPositions(t *testing.T) {
	reader := &batchTestReader{queue: batchTestMessages(t, 57), endErr: io.EOF}
	store := &diagnosticStore{}
	err := runBatchTestQueue(context.Background(), batchTestConsumer(reader, store), reader.queue)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.calls != 57 || len(reader.commits) != 2 {
		t.Fatalf("saved=%d commits=%d", store.calls, len(reader.commits))
	}
	want := []map[int]int64{{0: 16, 1: 16, 2: 15}, {0: 18, 1: 18, 2: 18}}
	for i, commit := range reader.commits {
		if len(commit) != 3 {
			t.Fatalf("batch %d has %d positions", i, len(commit))
		}
		for _, message := range commit {
			if message.Offset != want[i][message.Partition] || message.Topic != "messages" || len(message.Value) != 0 {
				t.Fatalf("unexpected position/payload: %+v", message)
			}
		}
	}
}

func TestCommitBatchIdleDeadlineFlushesWithoutNewMessage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	reader := &batchTestReader{queue: batchTestMessages(t, 1)}
	reader.onCommit = func(commitCtx context.Context) error {
		if commitCtx.Err() != nil {
			t.Error("commit context already canceled")
		}
		cancel()
		return nil
	}
	observer := &testLatencyObserver{}
	consumer := batchTestConsumer(reader, &diagnosticStore{})
	consumer.diagnostics = observer
	queue := make(chan kafka.Message, 1)
	queue <- reader.queue[0]
	started := time.Now()
	if err := consumer.runPartitionQueue(ctx, queue, nil); err != nil {
		t.Fatal(err)
	}
	if time.Since(started) < consumerCommitInterval || len(reader.commits) != 1 {
		t.Fatalf("idle timer did not flush: %d", len(reader.commits))
	}
	for _, sample := range observer.samples {
		if sample.failed {
			t.Fatalf("idle flush counted as error: %v", sample)
		}
	}
}

func TestCommitBatchFailureDoesNotCommitFailedOrLaterMessage(t *testing.T) {
	failure := errors.New("save failure")
	reader := &batchTestReader{queue: batchTestMessages(t, 3), endErr: io.EOF}
	// 同一分区，失败位置1不能被位置2跨过。
	for i := range reader.queue {
		reader.queue[i].Partition = 0
		reader.queue[i].Offset = int64(i)
	}
	calls := 0
	store := batchTestStore(func(context.Context, *immodels.ChatLog) (bool, error) {
		calls++
		if calls == 2 {
			return false, failure
		}
		return true, nil
	})
	err := runBatchTestQueue(context.Background(), batchTestConsumer(reader, store), reader.queue)
	if !errors.Is(err, failure) || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	if len(reader.commits) != 1 || len(reader.commits[0]) != 1 || reader.commits[0][0].Offset != 0 {
		t.Fatalf("committed past failure: %+v", reader.commits)
	}
}

func TestCommitBatchTimeThresholdDuringContinuousTraffic(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	reader := &batchTestReader{queue: batchTestMessages(t, 60), endErr: io.EOF}
	calls := 0
	store := batchTestStore(func(ctx context.Context, _ *immodels.ChatLog) (bool, error) {
		calls++
		select {
		case <-time.After(consumerCommitInterval / 2):
			return true, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	})
	reader.onCommit = func(context.Context) error { cancel(); return nil }
	if err := runBatchTestQueue(ctx, batchTestConsumer(reader, store), reader.queue); err != nil {
		t.Fatal(err)
	}
	if calls >= consumerCommitBatchSize || len(reader.commits) != 1 {
		t.Fatalf("continuous traffic failed to trigger time limit: calls=%d commits=%d", calls, len(reader.commits))
	}
}

func TestCommitBatchCancellationKeepsOnlyCompletedPrefix(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := &batchTestReader{queue: batchTestMessages(t, 3), endErr: io.EOF}
	for i := range reader.queue {
		reader.queue[i].Partition = 0
		reader.queue[i].Offset = int64(i)
	}
	calls := 0
	store := batchTestStore(func(context.Context, *immodels.ChatLog) (bool, error) {
		calls++
		if calls == 2 {
			cancel()
			return false, context.Canceled
		}
		return true, nil
	})
	if err := runBatchTestQueue(ctx, batchTestConsumer(reader, store), reader.queue); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(reader.commits) != 1 || reader.commits[0][0].Offset != 0 {
		t.Fatalf("canceled record committed: calls=%d commits=%+v", calls, reader.commits)
	}
}

func TestCommitBatchCommitFailureStopsAndDoesNotRetry(t *testing.T) {
	failure := errors.New("commit failure")
	reader := &batchTestReader{queue: batchTestMessages(t, 60), endErr: io.EOF, onCommit: func(context.Context) error { return failure }}
	store := &diagnosticStore{}
	err := runBatchTestQueue(context.Background(), batchTestConsumer(reader, store), reader.queue)
	if !errors.Is(err, failure) || store.calls != consumerCommitBatchSize || len(reader.commits) != 1 {
		t.Fatalf("continued after failed commit: saved=%d commits=%d err=%v", store.calls, len(reader.commits), err)
	}
}

func TestConsumerTaskStopFlushesBeforeCloseAndReportsTailFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "tail failure"}[fail], func(t *testing.T) {
			failure := errors.New("tail commit failure")
			idle := make(chan struct{})
			var once sync.Once
			reader := &batchTestReader{queue: batchTestMessages(t, 1)}
			reader.onCommit = func(ctx context.Context) error {
				if ctx.Err() != nil {
					return errors.New("tail uses canceled parent")
				}
				if _, ok := ctx.Deadline(); !ok {
					return errors.New("unbounded tail commit")
				}
				if fail {
					return failure
				}
				return nil
			}
			consumer := batchTestConsumer(reader, &diagnosticStore{})
			consumer.diagnostics = observerFunc(func(name string, _ time.Time, failed bool) {
				if name == "kafka_forward" && !failed {
					once.Do(func() { close(idle) })
				}
			})
			task, err := StartConsumerTask(context.Background(), consumer)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-idle:
			case <-time.After(2 * time.Second):
				t.Fatal("consumer never reached idle")
			}
			err = task.Stop()
			if errors.Is(err, failure) != fail {
				t.Fatalf("tail error lost: %v", err)
			}
			if len(reader.commits) != 1 || !reader.closed {
				t.Fatalf("tail/close missing: %+v", reader.commits)
			}
			if errAgain := task.Stop(); (errAgain == nil) != (err == nil) || len(reader.commits) != 1 {
				t.Fatal("stop repeated cleanup")
			}
			if fail {
				if runErr := <-task.Errors(); !errors.Is(runErr, failure) {
					t.Fatalf("tail error not reported: %v", runErr)
				}
			}
		})
	}
}

func TestCommitBatchPositionsArePerTopicAndKeepHighestOffset(t *testing.T) {
	var batch commitBatch
	now := time.Now()
	batch.add(kafka.Message{Topic: "a", Partition: 0, Offset: 9}, now)
	batch.add(kafka.Message{Topic: "a", Partition: 0, Offset: 8}, now)
	batch.add(kafka.Message{Topic: "b", Partition: 0, Offset: 2}, now)
	if len(batch.positions) != 2 || batch.positions[partitionKey{"a", 0}].Offset != 9 || batch.due(now) || !batch.due(now.Add(consumerCommitInterval)) {
		t.Fatal("incorrect boundaries")
	}
	batch.clear()
	if batch.count != 0 || len(batch.positions) != 0 || batch.due(now.Add(time.Hour)) {
		t.Fatal("batch not cleared")
	}
}
