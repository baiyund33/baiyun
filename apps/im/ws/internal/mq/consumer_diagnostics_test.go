package mq

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/connection"

	"github.com/segmentio/kafka-go"
)

type diagnosticSample struct {
	name   string
	failed bool
}

type testLatencyObserver struct{ samples []diagnosticSample }

func (o *testLatencyObserver) Observe(name string, start time.Time, failed bool) {
	if start.IsZero() {
		panic("missing start time")
	}
	o.samples = append(o.samples, diagnosticSample{name, failed})
}

type diagnosticReader struct {
	message          kafka.Message
	cancel           context.CancelFunc
	fetches, commits int
	commitErr        error
}

func (r *diagnosticReader) FetchMessage(context.Context) (kafka.Message, error) {
	r.fetches++
	if r.fetches == 1 {
		return r.message, nil
	}
	r.cancel()
	return kafka.Message{}, context.Canceled
}
func (r *diagnosticReader) CommitMessages(_ context.Context, messages ...kafka.Message) error {
	r.commits++
	if len(messages) != 1 || messages[0].Offset != r.message.Offset {
		panic("committed a different message")
	}
	return r.commitErr
}
func (*diagnosticReader) Close() error { return nil }

type diagnosticStore struct {
	err    error
	cancel context.CancelFunc
	calls  int
}

func (s *diagnosticStore) InsertIfAbsent(context.Context, *immodels.ChatLog) (bool, error) {
	s.calls++
	if s.cancel != nil {
		s.cancel()
	}
	return s.err == nil, s.err
}

func TestConsumerDiagnosticsPreserveProcessingAndFailureBoundaries(t *testing.T) {
	failure := errors.New("injected failure")
	for _, scenario := range []struct {
		name                                                           string
		badJSON, saveFailure, cancelAfterSave, commitFailure, disabled bool
		want                                                           []diagnosticSample
		wantCommits                                                    int
		wantError                                                      bool
	}{
		{name: "success", want: []diagnosticSample{{"kafka_mongo_save", false}, {"kafka_forward", false}, {"kafka_commit", false}}, wantCommits: 1},
		{name: "save failure never forwards or commits", saveFailure: true, wantError: true, want: []diagnosticSample{{"kafka_mongo_save", true}}},
		{name: "forward cancellation never commits", cancelAfterSave: true, want: []diagnosticSample{{"kafka_mongo_save", false}, {"kafka_forward", true}}},
		{name: "commit failure stops consumption", commitFailure: true, wantError: true, wantCommits: 1, want: []diagnosticSample{{"kafka_mongo_save", false}, {"kafka_forward", false}, {"kafka_commit", true}}},
		{name: "invalid event never reaches storage", badJSON: true, wantError: true},
		{name: "disabled retains success path", disabled: true, wantCommits: 1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			event, err := NewChatEvent(1, 2, "diagnostic test")
			if err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if scenario.badJSON {
				body = []byte("{")
			}
			reader := &diagnosticReader{message: kafka.Message{Key: []byte(event.ConversationID), Value: body, Offset: 42}, cancel: cancel}
			store := &diagnosticStore{}
			if scenario.saveFailure {
				store.err = failure
			}
			if scenario.cancelAfterSave {
				store.cancel = cancel
			}
			if scenario.commitFailure {
				reader.commitErr = failure
			}
			observer := &testLatencyObserver{}
			consumer := &Consumer{reader: reader, store: store, connections: connection.NewManager()}
			if !scenario.disabled {
				consumer.diagnostics = observer
			} else {
				consumer.SetDiagnostics(nil)
			}
			queue := make(chan kafka.Message, 1)
			queue <- reader.message
			close(queue)
			err = consumer.runPartitionQueue(ctx, queue, nil)
			if (err != nil) != scenario.wantError {
				t.Fatalf("unexpected result: %v", err)
			}
			if reader.commits != scenario.wantCommits {
				t.Fatalf("commits=%d", reader.commits)
			}
			if scenario.badJSON && store.calls != 0 {
				t.Fatal("invalid event stored")
			}
			if !reflect.DeepEqual(observer.samples, scenario.want) {
				t.Fatalf("samples=%v, want=%v", observer.samples, scenario.want)
			}
		})
	}
	var disabledConsumer *Consumer
	disabledConsumer.SetDiagnostics(nil)
}
