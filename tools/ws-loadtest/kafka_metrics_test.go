package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func kafkaFrame(n int, content string) serverMessage {
	return serverMessage{Type: "chat_publish_result", Status: "accepted", ID: fmt.Sprintf("%024x", n), From: 1, To: 2, Content: content}
}

func TestKafkaAdmissionIsNotPersistence(t *testing.T) {
	m := newMeasurements()
	item := m.begin("one", 1, 2)
	m.writeResult("one", nil)
	f := kafkaFrame(1, "one")
	m.observe(1, f)
	select {
	case <-item.release:
	default:
		t.Fatal("accepted should release admission wait")
	}
	select {
	case <-item.done:
		t.Fatal("accepted must not finish persistence wait")
	default:
	}
	r := m.snapshot()
	if r.Accepted != 1 || r.Acknowledged != 0 || r.Received != 0 || r.AcceptedPendingSave != 1 || r.AcceptanceLatency.Samples != 1 || !r.hasFailures() {
		t.Fatalf("admission mislabeled: %+v", r)
	}
	m.observe(1, f)
	f.Type, f.Delivery = "chat", "stored"
	m.observe(1, f)
	m.observe(2, f)
	m.observe(1, f)
	m.observe(2, f)
	r = m.snapshot()
	if r.Acknowledged != 1 || r.Received != 1 || r.AcceptedPendingSave != 0 || r.DuplicatePublish != 1 || r.DuplicateAck != 1 || r.DuplicateReceive != 1 || r.hasFailures() {
		t.Fatalf("replay counts/unique completion wrong: %+v", r)
	}
}

func TestKafkaFinalBeforeAdmissionAndUnknownResolution(t *testing.T) {
	for _, order := range []string{"final_first", "unknown_then_saved", "unknown_then_received", "unknown_then_accepted"} {
		t.Run(order, func(t *testing.T) {
			m := newMeasurements()
			m.begin("x", 1, 2)
			m.writeResult("x", nil)
			f := kafkaFrame(1, "x")
			if order == "final_first" {
				chat := f
				chat.Type, chat.Delivery = "chat", "stored"
				m.observe(1, chat)
				m.observe(2, chat)
				m.observe(1, f)
				if r := m.snapshot(); r.AcceptedPendingSave != 0 || r.hasFailures() {
					t.Fatal(r)
				}
				return
			}
			f.Status = "unknown"
			m.observe(1, f)
			m.observe(1, f)
			if r := m.progress(); r.UnresolvedPublish != 1 || r.PublishUnknown != 1 || r.DuplicatePublish != 1 {
				t.Fatal(r)
			}
			switch order {
			case "unknown_then_accepted":
				f.Status = "accepted"
				m.observe(1, f)
			case "unknown_then_received":
				f.Type = "chat"
				m.observe(2, f)
			default:
				f.Type, f.Delivery = "chat", "stored"
				m.observe(1, f)
			}
			if r := m.progress(); r.UnresolvedPublish != 0 || r.PublishUnknown != 1 {
				t.Fatal(r)
			}
		})
	}
}

func TestKafkaRejectsForeignFramesAndConflictingIDs(t *testing.T) {
	m := newMeasurements()
	m.begin("x", 1, 2)
	f := kafkaFrame(1, "x")
	m.observe(2, f)
	bad := f
	bad.Status = "stored"
	m.observe(1, bad)
	bad = f
	bad.Content = "not_this_run"
	m.observe(1, bad)
	bad = f
	bad.To = 3
	m.observe(1, bad)
	m.observe(1, f)
	bad = f
	bad.Type, bad.Delivery, bad.ID = "chat", "stored", fmt.Sprintf("%024x", 2)
	m.observe(1, bad)
	m.begin("other", 1, 2)
	bad = f
	bad.Content = "other"
	m.observe(1, bad)
	r := m.progress()
	if r.InvalidFrames != 4 || r.IDMismatches != 2 || r.Accepted != 1 || r.Acknowledged != 0 {
		t.Fatal(r)
	}
}

type kafkaMockOptions struct {
	delay                                 time.Duration
	latePublish, unknown, replay, noStore bool
}

// 一个有序的模拟消费者，接收循环可持续受理，与异步保存解耦。
func enableKafkaMock(t *testing.T, s *burstMock, o kafkaMockOptions) {
	t.Helper()
	jobs := make(chan func(), 2000)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			case job := <-jobs:
				timer := time.NewTimer(o.delay)
				select {
				case <-timer.C:
					job()
				case <-stop:
					timer.Stop()
					return
				}
			}
		}
	}()
	t.Cleanup(func() { close(stop); wg.Wait() })
	sequence := 0
	s.kafkaSend = func(sender *mockPeer, from, to int64, content string) {
		s.mu.Lock()
		sequence++
		id := sequence
		s.mu.Unlock()
		frame := serverMessage{Type: "chat", ID: fmt.Sprintf("%024x", id), From: from, To: to, Content: content, Delivery: "stored"}
		publish := frame
		publish.Type, publish.Status, publish.Delivery = "chat_publish_result", "accepted", ""
		if o.unknown {
			publish.Status = "unknown"
		}
		if !o.latePublish {
			_ = sender.write(publish)
			if o.replay {
				_ = sender.write(publish)
			}
		}
		if o.noStore {
			return
		}
		jobs <- func() {
			s.mu.Lock()
			s.history = append(s.history, frame)
			target := s.peers[to]
			s.mu.Unlock()
			if target != nil {
				_ = target.write(frame)
				if o.replay {
					_ = target.write(frame)
				}
			}
			_ = sender.write(frame)
			if o.replay {
				_ = sender.write(frame)
			}
			if o.latePublish {
				_ = sender.write(publish)
			}
		}
	}
}

func TestKafkaBurstPhasesReplayAndExactLatencies(t *testing.T) {
	for _, wait := range []string{"stored", "accepted"} {
		t.Run(wait, func(t *testing.T) {
			s, c, api := newBurstMock(t)
			enableKafkaMock(t, s, kafkaMockOptions{delay: 10 * time.Millisecond, latePublish: wait == "stored", replay: true})
			c.WaitFor, c.MaxInFlight = wait, 10
			c.Phases = []burstPhase{{"burst", 10, 1}, {"recovery", 0, 1}}
			r := runBurst(context.Background(), c, api, "kafka-"+wait, nil)
			if r.Status != "passed" || r.Messages.Accepted != 10 || r.Messages.Acknowledged != 10 || r.Messages.Received != 10 || r.Audit.Matched != 10 || r.StatisticsVersion != 3 {
				t.Fatalf("%+v messages=%+v", r, r.Messages)
			}
			if r.Stages[0].Accepted != 10 || r.Stages[0].AcceptanceLatency.Samples != 10 || r.Messages.AcceptanceLatency.Samples != 10 || r.Stages[1].Accepted != 0 || r.PeakInFlight > 10 {
				t.Fatal(r)
			}
			if r.Messages.DuplicateAck == 0 || r.Messages.DuplicateReceive == 0 {
				t.Fatal("replay evidence missing")
			}
		})
	}
}

func TestKafkaAdmissionModeBuildsBoundedBacklogAndDrains(t *testing.T) {
	s, c, api := newBurstMock(t)
	enableKafkaMock(t, s, kafkaMockOptions{delay: 80 * time.Millisecond})
	c.WaitFor, c.MaxInFlight = "accepted", 3
	c.TimeoutMs, c.DrainSeconds = 500, 2
	c.Phases = []burstPhase{{"burst", 40, 1}, {"recovery", 0, 1}}
	peakPending := 0
	r := runBurst(context.Background(), c, api, "bounded", func(r burstReport) { peakPending = max(peakPending, r.Messages.AcceptedPendingSave) })
	if r.Status != "failed" || r.Stages[0].InFlightLimited == 0 || r.PeakInFlight > 3 || r.PeakInFlight <= 1 || r.Messages.Accepted != r.Messages.Written || r.Messages.MissingAck != 0 || r.Messages.MissingReceive != 0 || r.Audit.Matched != r.Messages.Written {
		t.Fatal(r)
	}
	if peakPending == 0 {
		t.Fatal("did not observe bounded save backlog")
	}
	stage := r.Stages[0]
	if stage.Offered != stage.Written+stage.Busy+stage.GeneratorLate+stage.InFlightLimited+stage.WriteErrors {
		t.Fatal("offered accounting", stage)
	}
}

func TestKafkaAcceptedWithoutStoreCannotPass(t *testing.T) {
	s, c, api := newBurstMock(t)
	enableKafkaMock(t, s, kafkaMockOptions{noStore: true})
	c.WaitFor, c.MaxInFlight = "accepted", 4
	c.Phases = []burstPhase{{"burst", 4, 1}}
	r := runBurst(context.Background(), c, api, "not-stored", nil)
	if r.Status != "failed" || r.Messages.Accepted != 4 || r.Messages.Acknowledged != 0 || r.Messages.MissingAck != 4 || r.Audit.NotFound != 4 {
		t.Fatal(r)
	}
}

func TestKafkaUnknownDoesNotResendAndLateSaveIsAudited(t *testing.T) {
	s, c, api := newBurstMock(t)
	enableKafkaMock(t, s, kafkaMockOptions{delay: 30 * time.Millisecond, unknown: true})
	c.WaitFor, c.MaxInFlight = "accepted", 10
	c.Phases = []burstPhase{{"burst", 10, 1}}
	r := runBurst(context.Background(), c, api, "unknown", nil)
	if r.Messages.Written != 2 || r.Messages.PublishUnknown != 2 || r.Messages.UnresolvedPublish != 0 || r.Messages.Accepted != 0 || r.Audit.Matched != 2 || r.Messages.Acknowledged != 2 {
		t.Fatal(r)
	}
}

func TestKafkaCancellationStopsWhileMessagesRemainInFlight(t *testing.T) {
	s, c, api := newBurstMock(t)
	enableKafkaMock(t, s, kafkaMockOptions{delay: time.Second})
	c.WaitFor, c.MaxInFlight = "accepted", 3
	c.Phases = []burstPhase{{"burst", 50, 10}}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	started := time.Now()
	r := runBurst(ctx, c, api, "cancel-accepted", nil)
	if r.Status != "stopped" || time.Since(started) > 2*time.Second || r.PeakInFlight > 3 {
		t.Fatalf("cancel did not stop bounded writer/readers: %+v", r)
	}
}

func TestKafkaBurstCapabilitiesAndConfiguration(t *testing.T) {
	d := &dashboard{}
	w := httptest.NewRecorder()
	d.serveBurst(w, httptest.NewRequest("GET", "/ws-loadtest-control/burst/status", nil))
	var state burstState
	if json.Unmarshal(w.Body.Bytes(), &state) != nil || !state.Supported || !state.KafkaSupported {
		t.Fatal("missing Kafka capability")
	}
	_, config, _ := newBurstMock(t)
	for _, wait := range []string{"", "stored", "accepted"} {
		config.WaitFor = wait
		if err := validateBurst(config); err != nil {
			t.Fatal(err)
		}
	}
	config.WaitFor = "received"
	if validateBurst(config) == nil {
		t.Fatal("invalid wait mode accepted")
	}
	config.WaitFor, config.MaxInFlight = "accepted", 20001
	if validateBurst(config) == nil {
		t.Fatal("unbounded in-flight accepted")
	}
}
