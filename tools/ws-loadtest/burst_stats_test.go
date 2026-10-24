package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func populatedBurst(n int) *burstMeter {
	b := &burstMeter{report: burstReport{Stages: []burstStage{{Name: "load", Written: n, Ack: n, Received: n}}}, m: newMeasurements(), items: map[string]*burstItem{}, started: time.Now()}
	for i := 0; i < n; i++ {
		key := fmt.Sprint(i)
		b.m.beginStage(key, 1, 2, 0)
		b.m.writeResult(key, nil)
		f := serverMessage{Type: "chat", ID: fmt.Sprintf("%024x", i), From: 1, To: 2, Content: key, Delivery: "forwarded"}
		b.m.observe(1, f)
		f.Delivery = ""
		b.m.observe(2, f)
	}
	return b
}

func TestBurstLiveAndFinalStatisticsAgree(t *testing.T) {
	b := populatedBurst(300000)
	live := b.point()
	if live.PercentilesFinal || live.Messages.Written != 300000 || live.Messages.Received != 300000 || live.Messages.AckLatency.Samples != 0 {
		t.Fatal("live sampling must only read counters")
	}
	final := b.snapshot()
	if !final.PercentilesFinal || final.Messages.AckLatency.Samples != 300000 || final.Stages[0].ReceiveLatency.Samples != 300000 || final.Messages.Acknowledged != live.Messages.Acknowledged {
		t.Fatal("final exact statistics differ")
	}
	final.Stages[0].Ack = 0
	if b.liveSnapshot().Stages[0].Ack != 300000 {
		t.Fatal("snapshot aliases mutable stage state")
	}
	if len(live.Generator) != 1 || live.Generator[0].Goroutines == 0 {
		t.Fatal("missing generator telemetry")
	}
}

func TestCountersHandleAckBeforeWriteAndInvalidFrames(t *testing.T) {
	m := newMeasurements()
	m.begin("x", 1, 2)
	f := serverMessage{Type: "chat", ID: "000000000000000000000001", From: 1, To: 2, Content: "x", Delivery: "forwarded"}
	m.observe(1, f)
	m.observe(1, f)
	if m.progress().MissingAck < 0 {
		t.Fatal("negative pending count")
	}
	m.writeResult("x", nil)
	m.observe(2, f)
	r := m.snapshot()
	if r.Written != 1 || r.Acknowledged != 1 || r.Received != 1 || r.MissingAck != 0 || r.DuplicateAck != 1 || r.AckLatency.Samples != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestGeneratorSamplerCPUAndGC(t *testing.T) {
	s := generatorSampler{}
	a := s.sample("load", time.Millisecond)
	b := s.sample("load", 2*time.Millisecond)
	if a.Goroutines == 0 || b.TotalAllocatedBytes < b.HeapBytes || b.GCCycles < a.GCCycles || b.SnapshotMs != 2 {
		t.Fatal(a, b)
	}
	if a.CPUSeconds != nil && (b.CPUPercent == nil || *b.CPUPercent < 0 || *b.CPUSeconds < *a.CPUSeconds) {
		t.Fatal("invalid process CPU telemetry")
	}
}

func BenchmarkBurstLiveSnapshot(b *testing.B) {
	for _, n := range []int{1000, 120000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			m := populatedBurst(n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m.liveSnapshot()
			}
		})
	}
}

// 显式开启的长时隔离验证。只有本机httptest假服务，无生产网络、账号或数据库。
func TestBurstLongProfile(t *testing.T) {
	if os.Getenv("BAIYUN_BURST_LONG_TEST") != "1" {
		t.Skip("set BAIYUN_BURST_LONG_TEST=1 for 180s local mock profile")
	}
	s, c, api := newBurstMock(t)
	c.Users = 500
	c.TimeoutMs = 10000
	c.DrainSeconds = 60
	c.AuditPages = 100
	c.Phases = []burstPhase{{"baseline", 20, 15}, {"burst", 1000, 120}, {"recovery", 0, 15}, {"sustained", 100, 30}}
	for i := 1; i <= 500; i++ {
		s.base.users[fmt.Sprintf("wsbench%04d", i)] = int64(i)
		s.base.friends[int64(i)] = map[int64]bool{int64((i-1)^1) + 1: true}
	}
	r := runBurst(context.Background(), c, api, "local-long-profile", nil)
	if dir := os.Getenv("BAIYUN_BURST_LONG_DIR"); dir != "" {
		if e := writeJSON(filepath.Join(dir, "local-long-report.json"), r); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("status=%s written=%d late=%d/%d ackP99=%.2fms generatorSamples=%d", r.Status, r.Messages.Written, r.Stages[1].GeneratorLate, r.Stages[3].GeneratorLate, r.Stages[1].AckLatency.P99, len(r.Generator))
	if r.Messages.Written != r.Messages.Received || r.Messages.Written != r.Audit.Matched || r.Messages.hasFailures() || r.Audit.Errors != 0 || r.Audit.Unresolved != 0 {
		t.Fatal("delivery/audit correctness failed")
	}
	if r.Status != "passed" {
		t.Fatal("local generator did not meet the unchanged target; inspect saved report")
	}
}
