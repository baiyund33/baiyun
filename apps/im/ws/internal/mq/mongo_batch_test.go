package mq

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/connection"
	"github.com/segmentio/kafka-go"
)

type mongoBatchStore struct {
	diagnosticStore
	batch func(context.Context, []*immodels.ChatLog) error
}

func (s *mongoBatchStore) InsertBatchIfAbsent(ctx context.Context, records []*immodels.ChatLog) error {
	return s.batch(ctx, records)
}

func TestMongoBatchCollectThresholdDeadlineAndPartitionBoundary(t *testing.T) {
	messages := batchTestMessages(t, 4)
	for i := range messages {
		messages[i].Topic = "test"
		messages[i].Partition = 0
		messages[i].Offset = int64(i)
	}
	c := &Consumer{mongoBatchSize: 3, mongoBatchWait: 10 * time.Millisecond}
	queue := make(chan kafka.Message, 3)
	queue <- messages[1]
	queue <- messages[2]
	queue <- messages[3]
	batch, next, err := c.collectMongoBatch(context.Background(), queue, messages[0])
	if err != nil || next != nil || len(batch) != 3 || len(queue) != 1 {
		t.Fatalf("threshold not respected: %v", err)
	}
	queue = make(chan kafka.Message, 1)
	started := time.Now()
	batch, _, err = c.collectMongoBatch(context.Background(), queue, messages[0])
	if err != nil || len(batch) != 1 || time.Since(started) > time.Second {
		t.Fatalf("idle deadline failed: %v", err)
	}
	messages[1].Partition = 3 // same worker routing but must not mix Mongo batches
	queue <- messages[1]
	batch, next, err = c.collectMongoBatch(context.Background(), queue, messages[0])
	if err != nil || len(batch) != 1 || next == nil || next.Partition != 3 {
		t.Fatalf("mixed partition: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := c.collectMongoBatch(ctx, make(chan kafka.Message), messages[0]); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
}

func TestMongoBatchSaveFailureNeverForwardsOrCompletes(t *testing.T) {
	messages := batchTestMessages(t, 3)
	for i := range messages {
		messages[i].Partition = 0
		messages[i].Offset = int64(i)
	}
	failure := errors.New("partial write")
	store := &mongoBatchStore{batch: func(context.Context, []*immodels.ChatLog) error { return failure }}
	observer := &testLatencyObserver{}
	c := &Consumer{store: store, connections: connection.NewManager(), mongoBatchSize: 100, diagnostics: observer}
	err := c.saveMessageBatch(context.Background(), messages, func(kafka.Message) error { t.Fatal("failed batch advanced offset"); return nil })
	if !errors.Is(err, failure) || len(observer.samples) != 1 || observer.samples[0].name != "kafka_mongo_save_batch" || !observer.samples[0].failed {
		t.Fatalf("err=%v samples=%+v", err, observer.samples)
	}
}

func TestMongoBatchSavePrecedesOrderedCompletionAndStopsOnCommitFailure(t *testing.T) {
	messages := batchTestMessages(t, 3)
	for i := range messages {
		messages[i].Partition = 0
		messages[i].Offset = int64(i)
	}
	saved := false
	store := &mongoBatchStore{batch: func(_ context.Context, records []*immodels.ChatLog) error {
		if len(records) != 3 {
			t.Fatalf("batch size=%d", len(records))
		}
		saved = true
		return nil
	}}
	c := &Consumer{store: store, connections: connection.NewManager(), mongoBatchSize: 100}
	failure := errors.New("commit failed")
	calls := 0
	err := c.saveMessageBatch(context.Background(), messages, func(message kafka.Message) error {
		if !saved || message.Offset != messages[calls].Offset {
			t.Fatal("completion before save or out of order")
		}
		calls++
		if calls == 2 {
			return failure
		}
		return nil
	})
	if !errors.Is(err, failure) || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestMongoBatchRunFlushesShortTailAndCommitsOnlySuccessfulBatches(t *testing.T) {
	for _, failSecond := range []bool{false, true} {
		messages := batchTestMessages(t, 3)
		for i := range messages {
			messages[i].Partition = 0
			messages[i].Offset = int64(i)
		}
		reader := newParallelReader(nil)
		queue := make(chan kafka.Message, 3)
		for _, message := range messages {
			queue <- message
		}
		close(queue)
		calls := 0
		store := &mongoBatchStore{batch: func(_ context.Context, records []*immodels.ChatLog) error {
			calls++
			if failSecond && calls == 2 {
				return errors.New("partial batch failure")
			}
			return nil
		}}
		c := &Consumer{reader: reader, store: store, connections: connection.NewManager(), mongoBatchSize: 2, mongoBatchWait: time.Millisecond}
		err := c.runPartitionQueue(context.Background(), queue, nil)
		if (err != nil) != failSecond || calls != 2 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
		if len(reader.commits) != 1 || len(reader.commits[0]) != 1 {
			t.Fatalf("expected one committed prefix, got %+v", reader.commits)
		}
		positions := reader.commits[0]
		want := messages[2].Offset
		if failSecond {
			want = messages[1].Offset
		}
		for _, position := range positions {
			if position.Offset != want {
				t.Fatalf("committed %d want %d", position.Offset, want)
			}
		}
	}
}

func TestMongoBatchConfigBounds(t *testing.T) {
	for _, pair := range [][2]int{{-1, 10}, {1001, 10}, {100, -1}, {100, 1001}} {
		if _, _, err := mongoBatchSettings(pair[0], pair[1]); err == nil {
			t.Fatalf("accepted %v", pair)
		}
	}
	if size, wait, err := mongoBatchSettings(0, 0); err != nil || size != 100 || wait != 10*time.Millisecond {
		t.Fatalf("default %d %s %v", size, wait, err)
	}
}

func TestMongoBatchRunPartitionsRemainParallelAndOrdered(t *testing.T) {
	messages := batchTestMessages(t, 6)
	reader := newParallelReader(messages)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	blocked := make(chan struct{}, 1)
	progress := make(chan struct{}, 2)
	var mu sync.Mutex
	counts := make(map[int]int)
	byID := make(map[string]int)
	for i, message := range messages {
		record, err := decodeChatRecord(message)
		if err != nil {
			t.Fatal(err)
		}
		byID[record.ID.Hex()] = i % 3
	}
	store := &mongoBatchStore{batch: func(ctx context.Context, records []*immodels.ChatLog) error {
		partition := byID[records[0].ID.Hex()]
		for _, record := range records {
			if byID[record.ID.Hex()] != partition {
				return errors.New("mixed partitions")
			}
		}
		if partition == 0 {
			select {
			case blocked <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return ctx.Err()
		}
		mu.Lock()
		counts[partition] += len(records)
		mu.Unlock()
		progress <- struct{}{}
		return nil
	}}
	c := &Consumer{reader: reader, store: store, connections: connection.NewManager(), mongoBatchSize: 2, mongoBatchWait: time.Millisecond}
	done := startParallelTest(ctx, c)
	waitSignal(t, blocked)
	waitSignal(t, progress)
	waitSignal(t, progress)
	cancel()
	if err := waitParallelTest(t, done); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if counts[1] != 2 || counts[2] != 2 {
		t.Fatalf("other partitions blocked: %v", counts)
	}
	reader.mu.Lock()
	defer reader.mu.Unlock()
	for _, commit := range reader.commits {
		for _, position := range commit {
			if position.Partition == 0 {
				t.Fatal("unconfirmed partition committed")
			}
		}
	}
}
