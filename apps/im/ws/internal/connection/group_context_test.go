package connection

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSendContextIncludesWaitingForWriteLock(t *testing.T) {
	client := &Client{}
	client.writeMu.Lock()
	defer client.writeMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := client.SendContext(ctx, 1, []byte("hi"))
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Fatalf("lock wait not bounded: %v", err)
	}
}
