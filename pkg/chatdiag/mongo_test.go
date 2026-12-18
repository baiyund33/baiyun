package chatdiag

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestMongoOptionFiltersEventsAndKeepsDriverDurations(t *testing.T) {
	c := New(true, "test", "mongo_pool_checkout", "mongo_command_insert")
	opts := options.Client()
	MongoOption(c, "business")(opts)
	if opts.PoolMonitor == nil || opts.Monitor == nil {
		t.Fatal("missing monitors")
	}
	// 建连、归还和开始取连接，不能重复计入已完成的取连接耗时。
	for _, kind := range []string{event.ConnectionCreated, event.ConnectionCheckedIn, event.ConnectionCheckOutStarted} {
		opts.PoolMonitor.Event(&event.PoolEvent{Type: kind, Duration: time.Second})
	}
	opts.PoolMonitor.Event(&event.PoolEvent{Type: event.ConnectionCheckedOut, Duration: 250 * time.Microsecond})
	opts.PoolMonitor.Event(&event.PoolEvent{Type: event.ConnectionCheckOutFailed, Duration: 3 * time.Millisecond})
	pool := c.metrics["mongo_pool_checkout"].take()
	if pool.count != 2 || pool.errors != 1 || pool.total != 3250*time.Microsecond {
		t.Fatalf("incorrect checkout accounting: count=%d errors=%d total=%v", pool.count, pool.errors, pool.total)
	}
	ctx := context.Background()
	for _, command := range []event.CommandFinishedEvent{
		{CommandName: "find", DatabaseName: "business", Duration: time.Second},
		{CommandName: "insert", DatabaseName: "other", Duration: time.Second},
	} {
		opts.Monitor.Succeeded(ctx, &event.CommandSucceededEvent{CommandFinishedEvent: command})
		opts.Monitor.Failed(ctx, &event.CommandFailedEvent{CommandFinishedEvent: command})
	}
	opts.Monitor.Succeeded(ctx, &event.CommandSucceededEvent{CommandFinishedEvent: event.CommandFinishedEvent{
		CommandName: "insert", DatabaseName: "business", Duration: 750 * time.Microsecond,
	}})
	opts.Monitor.Failed(ctx, &event.CommandFailedEvent{CommandFinishedEvent: event.CommandFinishedEvent{
		CommandName: "insert", DatabaseName: "business", Duration: 4 * time.Millisecond,
	}})
	command := c.metrics["mongo_command_insert"].take()
	if command.count != 2 || command.errors != 1 || command.total != 4750*time.Microsecond {
		t.Fatalf("incorrect insert accounting: count=%d errors=%d total=%v", command.count, command.errors, command.total)
	}
}

func TestMongoOptionDisabledDoesNotReplaceExistingMonitors(t *testing.T) {
	pool := &event.PoolMonitor{}
	command := &event.CommandMonitor{}
	opts := options.Client().SetPoolMonitor(pool).SetMonitor(command)
	MongoOption(nil, "business")(opts)
	if opts.PoolMonitor != pool || opts.Monitor != command {
		t.Fatal("disabled diagnostics changed client options")
	}
}

func TestObserveDurationBoundariesAndDisabledCollector(t *testing.T) {
	var disabled *Collector
	disabled.ObserveDuration("mongo", time.Second, true)
	c := New(true, "test", "mongo")
	c.ObserveDuration("unregistered", time.Second, true)
	c.ObserveDuration("mongo", -time.Second, false)
	c.ObserveDuration("mongo", 1500*time.Microsecond, false)
	c.ObserveDuration("mongo", 12*time.Second, true)
	w := c.metrics["mongo"].take()
	if w.count != 3 || w.errors != 1 || w.bins[0] != 1 || w.bins[2] != 1 || w.bins[limitMS+1] != 1 {
		t.Fatal("duration boundaries changed")
	}
	if w.total != 12*time.Second+1500*time.Microsecond || w.max != 12*time.Second {
		t.Fatal("driver durations were not preserved")
	}
}
