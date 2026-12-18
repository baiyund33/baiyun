package mq

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/connection"
	"github.com/segmentio/kafka-go"
)

type observerFunc func(string, time.Time, bool)

func (f observerFunc) Observe(name string, start time.Time, failed bool) { f(name, start, failed) }

type parallelReader struct {
	input      chan kafka.Message
	fetchError chan error
	fetched    atomic.Int64
	mu         sync.Mutex
	commits    [][]kafka.Message
	commitHook func([]kafka.Message) error
}

func (r *parallelReader) FetchMessage(ctx context.Context) (kafka.Message, error) {
	select {
	case <-ctx.Done():
		return kafka.Message{}, ctx.Err()
	case err := <-r.fetchError:
		return kafka.Message{}, err
	case message := <-r.input:
		r.fetched.Add(1)
		return message, nil
	}
}
func (r *parallelReader) CommitMessages(ctx context.Context, messages ...kafka.Message) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.mu.Lock()
	r.commits = append(r.commits, append([]kafka.Message(nil), messages...))
	r.mu.Unlock()
	if r.commitHook != nil {
		return r.commitHook(messages)
	}
	return nil
}
func (*parallelReader) Close() error { return nil }

func newParallelReader(messages []kafka.Message) *parallelReader {
	r := &parallelReader{input: make(chan kafka.Message, len(messages)), fetchError: make(chan error, 1)}
	for _, message := range messages {
		r.input <- message
	}
	return r
}

func startParallelTest(ctx context.Context, consumer *Consumer) <-chan error {
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx) }()
	return done
}
func waitParallelTest(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("consumer did not stop")
		return nil
	}
}
func waitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(2 * time.Second):
		t.Fatal("expected progress did not occur")
	}
}
func messagePositions(t *testing.T, messages []kafka.Message) map[string]kafka.Message {
	t.Helper()
	positions := make(map[string]kafka.Message)
	for _, message := range messages {
		var event ChatEvent
		if err := json.Unmarshal(message.Value, &event); err != nil {
			t.Fatal(err)
		}
		positions[event.ID] = message
	}
	return positions
}

func TestPartitionConsumerParallelProgressAndPerPartitionOrder(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	messages := batchTestMessages(t, 6)
	positions := messagePositions(t, messages)
	reader := newParallelReader(messages)
	blocked := make(chan struct{})
	otherProgress := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	seen := make(map[int][]int64)
	active := make(map[int]bool)
	store := batchTestStore(func(ctx context.Context, record *immodels.ChatLog) (bool, error) {
		message := positions[record.ID.Hex()]
		mu.Lock()
		if active[message.Partition] {
			t.Error("same partition processed concurrently")
		}
		active[message.Partition] = true
		seen[message.Partition] = append(seen[message.Partition], message.Offset)
		mu.Unlock()
		if message.Partition == 0 && message.Offset == 0 {
			close(blocked)
			select {
			case <-release:
			case <-ctx.Done():
				return false, ctx.Err()
			}
		}
		mu.Lock()
		active[message.Partition] = false
		mu.Unlock()
		if message.Partition == 1 && message.Offset == 1 {
			close(otherProgress)
		}
		return true, nil
	})
	consumer := &Consumer{reader: reader, store: store, connections: connection.NewManager()}
	completed := make(chan struct{})
	var count atomic.Int64
	consumer.diagnostics = observerFunc(func(name string, _ time.Time, failed bool) {
		if name == "kafka_forward" && !failed && count.Add(1) == 6 {
			close(completed)
		}
	})
	done := startParallelTest(ctx, consumer)
	waitSignal(t, blocked)
	waitSignal(t, otherProgress)
	mu.Lock()
	blockedCount := len(seen[0])
	mu.Unlock()
	if blockedCount != 1 {
		t.Fatal("later message passed blocked partition head")
	}
	close(release)
	waitSignal(t, completed)
	cancel()
	if err := waitParallelTest(t, done); err != nil {
		t.Fatal(err)
	}
	for partition := 0; partition < 3; partition++ {
		if got := seen[partition]; len(got) != 2 || got[0] != 0 || got[1] != 1 {
			t.Fatalf("partition %d order=%v", partition, got)
		}
	}
	committed := map[int]int64{}
	for _, batch := range reader.commits {
		for _, message := range batch {
			committed[message.Partition] = message.Offset
		}
	}
	if len(committed) != 3 {
		t.Fatalf("missing partition positions: %v", committed)
	}
	for partition, offset := range committed {
		if offset != 1 {
			t.Fatalf("partition %d tail=%d", partition, offset)
		}
	}
}

func TestPartitionConsumerProcessingFailureCancelsOthersWithoutSkipping(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	messages := batchTestMessages(t, 4)
	for i := 0; i < 3; i++ {
		messages[i].Partition = 0
		messages[i].Offset = int64(i)
	}
	messages[3].Partition = 1
	messages[3].Offset = 0
	positions := messagePositions(t, messages)
	reader := newParallelReader(messages)
	otherStarted := make(chan struct{})
	failure := errors.New("partition save failure")
	var later atomic.Bool
	store := batchTestStore(func(ctx context.Context, record *immodels.ChatLog) (bool, error) {
		message := positions[record.ID.Hex()]
		if message.Partition == 1 {
			close(otherStarted)
			<-ctx.Done()
			return false, ctx.Err()
		}
		if message.Offset == 1 {
			select {
			case <-otherStarted:
			case <-ctx.Done():
				return false, ctx.Err()
			}
			return false, failure
		}
		if message.Offset == 2 {
			later.Store(true)
		}
		return true, nil
	})
	done := startParallelTest(ctx, &Consumer{reader: reader, store: store, connections: connection.NewManager()})
	if err := waitParallelTest(t, done); !errors.Is(err, failure) {
		t.Fatalf("lost processing failure: %v", err)
	}
	if later.Load() {
		t.Fatal("processed past failed offset")
	}
	if len(reader.commits) != 1 {
		t.Fatalf("successful prefix not flushed: %+v", reader.commits)
	}
	for _, batch := range reader.commits {
		for _, message := range batch {
			if message.Partition != 0 || message.Offset != 0 {
				t.Fatalf("committed unfinished message: %+v", message)
			}
		}
	}
}

func TestPartitionConsumerQueueIsBoundedAndCancellationUnblocksDispatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	messages := batchTestMessages(t, consumerPartitionQueue+20)
	for i := range messages {
		messages[i].Partition = 0
		messages[i].Offset = int64(i)
	}
	reader := newParallelReader(messages)
	started := make(chan struct{})
	var calls atomic.Int64
	store := batchTestStore(func(ctx context.Context, _ *immodels.ChatLog) (bool, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-ctx.Done()
		return false, ctx.Err()
	})
	done := startParallelTest(ctx, &Consumer{reader: reader, store: store, connections: connection.NewManager()})
	waitSignal(t, started)
	deadline := time.Now().Add(2 * time.Second)
	for reader.fetched.Load() < consumerPartitionQueue+2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := reader.fetched.Load(); got != consumerPartitionQueue+2 {
		t.Fatalf("queue did not apply bounded backpressure: fetched=%d", got)
	}
	cancel()
	if err := waitParallelTest(t, done); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || len(reader.commits) != 0 {
		t.Fatal("queued or canceled messages were committed")
	}
}

func TestPartitionConsumerFetchFailureFlushesOnlyCompletedPositions(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := newParallelReader(batchTestMessages(t, 1))
	consumer := &Consumer{reader: reader, store: &diagnosticStore{}, connections: connection.NewManager()}
	consumer.diagnostics = observerFunc(func(name string, _ time.Time, failed bool) {
		if name == "kafka_forward" && !failed {
			reader.fetchError <- io.ErrUnexpectedEOF
		}
	})
	if err := waitParallelTest(t, startParallelTest(ctx, consumer)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("fetch error lost: %v", err)
	}
	if len(reader.commits) != 1 || reader.commits[0][0].Offset != 0 {
		t.Fatalf("completed prefix not committed: %+v", reader.commits)
	}
}

func TestPartitionConsumerCommitFailureStopsSiblingWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	messages := batchTestMessages(t, consumerCommitBatchSize+2)
	for i := range messages {
		messages[i].Partition = 0
		messages[i].Offset = int64(i)
	}
	messages[len(messages)-1].Partition = 1
	positions := messagePositions(t, messages)
	reader := newParallelReader(messages)
	failure := errors.New("partition commit failure")
	reader.commitHook = func([]kafka.Message) error { return failure }
	var saved atomic.Int64
	otherStarted := make(chan struct{})
	store := batchTestStore(func(ctx context.Context, record *immodels.ChatLog) (bool, error) {
		if positions[record.ID.Hex()].Partition == 1 {
			close(otherStarted)
			<-ctx.Done()
			return false, ctx.Err()
		}
		if positions[record.ID.Hex()].Offset == 0 {
			select {
			case <-otherStarted:
			case <-ctx.Done():
				return false, ctx.Err()
			}
		}
		saved.Add(1)
		return true, nil
	})
	err := waitParallelTest(t, startParallelTest(ctx, &Consumer{reader: reader, store: store, connections: connection.NewManager()}))
	if !errors.Is(err, failure) || saved.Load() != consumerCommitBatchSize || len(reader.commits) != 1 {
		t.Fatalf("commit failure did not stop: saved=%d commits=%d err=%v", saved.Load(), len(reader.commits), err)
	}
}
