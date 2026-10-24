// Package chatdiag collects bounded, process-local diagnostic windows without payloads.
package chatdiag

import (
	"database/sql"
	"github.com/zeromicro/go-zero/core/logx"
	"sync"
	"time"
)

const limitMS = 10000

type window struct {
	bins          [limitMS + 2]uint64
	count, errors uint64
	total, max    time.Duration
}
type metric struct {
	mu      sync.Mutex
	current *window
}
type Collector struct {
	service string
	metrics map[string]*metric
	done    chan struct{}
	once    sync.Once
	wg      sync.WaitGroup
}

// New returns nil when disabled; Observe and Stop accept a nil receiver.
// Names are fixed at startup: user IDs and message content are never labels.
func New(enabled bool, service string, names ...string) *Collector {
	if !enabled {
		return nil
	}
	c := &Collector{service: service, metrics: make(map[string]*metric), done: make(chan struct{})}
	for _, name := range names {
		c.metrics[name] = &metric{current: &window{}}
	}
	return c
}
func (c *Collector) Observe(name string, start time.Time, failed bool) {
	c.ObserveDuration(name, time.Since(start), failed)
}

// ObserveDuration直接记录驱动提供的耗时，避免重建开始时间引入误差。
// 与Observe复用同一个有界统计窗口和错误计数。
func (c *Collector) ObserveDuration(name string, elapsed time.Duration, failed bool) {
	if c == nil {
		return
	}
	m := c.metrics[name]
	if m == nil {
		return
	}
	if elapsed < 0 {
		elapsed = 0
	}
	// Round up: P95/P99 are 1ms bucket upper bounds, not exact percentiles.
	bucket := int(elapsed / time.Millisecond)
	if elapsed%time.Millisecond != 0 {
		bucket++
	}
	if bucket > limitMS {
		bucket = limitMS + 1
	}
	m.mu.Lock()
	w := m.current
	w.bins[bucket]++
	w.count++
	w.total += elapsed
	if failed {
		w.errors++
	}
	if elapsed > w.max {
		w.max = elapsed
	}
	m.mu.Unlock()
}
func (m *metric) take() *window {
	next := &window{} // Allocation and percentile scan stay outside the request lock.
	m.mu.Lock()
	old := m.current
	m.current = next
	m.mu.Unlock()
	return old
}
func (w *window) percentile(percent uint64) float64 {
	if w.count == 0 {
		return 0
	}
	target := (w.count*percent + 99) / 100
	var seen uint64
	for i, n := range w.bins {
		seen += n
		if seen >= target {
			if i > limitMS {
				return float64(w.max) / float64(time.Millisecond)
			}
			return float64(i)
		}
	}
	return 0
}

// Start must be called once before serving requests. stats must only read the existing pool.
// Windows contain calls completing during the interval; in-flight work is not a sample yet.
func (c *Collector) Start(stats func() (sql.DBStats, error)) {
	if c == nil {
		return
	}
	var previous sql.DBStats
	baselineValid := false
	if stats != nil {
		var err error
		previous, err = stats()
		baselineValid = err == nil
	}
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		since := time.Now()
		emit := func() {
			now := time.Now()
			for name, m := range c.metrics {
				w := m.take()
				avg := 0.0
				if w.count > 0 {
					avg = float64(w.total) / float64(time.Millisecond) / float64(w.count)
				}
				logx.Infow("chat_diag_latency", logx.Field("service", c.service), logx.Field("operation", name),
					logx.Field("windowStart", since.UTC().Format(time.RFC3339Nano)), logx.Field("windowEnd", now.UTC().Format(time.RFC3339Nano)),
					logx.Field("calls", w.count), logx.Field("errors", w.errors), logx.Field("avgMs", avg),
					logx.Field("p95UpperMs", w.percentile(95)), logx.Field("p99UpperMs", w.percentile(99)),
					logx.Field("maxMs", float64(w.max)/float64(time.Millisecond)), logx.Field("overflowSamples", w.bins[limitMS+1]))
			}
			if stats != nil {
				current, err := stats()
				if err != nil {
					logx.Infow("chat_diag_pool_unavailable", logx.Field("service", c.service))
				} else {
					count := current.WaitCount - previous.WaitCount
					duration := current.WaitDuration - previous.WaitDuration
					reset := !baselineValid || count < 0 || duration < 0
					if reset {
						count = 0
						duration = 0
					}
					logx.Infow("chat_diag_pool", logx.Field("service", c.service),
						logx.Field("windowStart", since.UTC().Format(time.RFC3339Nano)), logx.Field("windowEnd", now.UTC().Format(time.RFC3339Nano)),
						logx.Field("maxOpenConnections", current.MaxOpenConnections), logx.Field("openConnections", current.OpenConnections),
						logx.Field("inUse", current.InUse), logx.Field("idle", current.Idle),
						logx.Field("baselineReset", reset), logx.Field("waitCountDelta", count), logx.Field("waitDurationDeltaMs", float64(duration)/float64(time.Millisecond)))
					previous = current
					baselineValid = true
				}
			}
			since = now
		}
		for {
			select {
			case <-ticker.C:
				emit()
			case <-c.done:
				emit()
				return
			}
		}
	}()
}
func (c *Collector) Stop() {
	if c == nil {
		return
	}
	c.once.Do(func() { close(c.done) })
	c.wg.Wait()
}
