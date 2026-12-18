package chatdiag

import (
	"sync"
	"testing"
	"time"
)

func TestWindowPercentileAndOverflow(t *testing.T) {
	w := &window{count: 100, max: 12 * time.Second}
	w.bins[2] = 94
	w.bins[10] = 4
	w.bins[limitMS+1] = 2
	if w.percentile(95) != 10 || w.percentile(99) != 12000 {
		t.Fatal("unexpected upper bounds")
	}
	if (&window{}).percentile(95) != 0 {
		t.Fatal("empty window")
	}
}
func TestConcurrentObserveAndWindowSwap(t *testing.T) {
	c := New(true, "test", "sql")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 2000; j++ {
				c.Observe("sql", time.Now(), j%2 == 0)
			}
		}()
	}
	var count, failed uint64
	for i := 0; i < 20; i++ {
		w := c.metrics["sql"].take()
		count += w.count
		failed += w.errors
	}
	wg.Wait()
	w := c.metrics["sql"].take()
	count += w.count
	failed += w.errors
	if count != 16000 || failed != 8000 {
		t.Fatalf("lost observations: %d %d", count, failed)
	}
	if c.metrics["sql"].take().count != 0 {
		t.Fatal("window not reset")
	}
}
func TestDisabledAndLifecycle(t *testing.T) {
	c := New(false, "test", "sql")
	if c != nil {
		t.Fatal("disabled collector allocated")
	}
	c.Observe("sql", time.Now(), false)
	c.Start(nil)
	c.Stop()
	c = New(true, "test", "sql")
	c.Observe("unknown", time.Now(), true)
	c.Start(nil)
	c.Stop()
	c.Stop()
}
