package main

import (
	"context"
	"sync"
	"time"
)

// 固定数量worker，无缓冲任务通道。ramp是整个阶段的发起间隔，不是每worker各自限速。
// 取消或首个致命错误后停止派发，等待已发起任务退出，调用方再统一清理连接。
func runSetupWorkers(parent context.Context, count, concurrency int, ramp time.Duration, job func(context.Context, int) error) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	jobs := make(chan int)
	var workers sync.WaitGroup
	var once sync.Once
	var firstError error
	for range min(count, max(1, concurrency)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					return
				}
				if err := job(ctx, index); err != nil {
					once.Do(func() { firstError = err; cancel() })
					return
				}
			}
		}()
	}
dispatch:
	for i := 0; i < count; i++ {
		if ctx.Err() != nil || (i > 0 && !waitDuration(ctx, ramp)) {
			break
		}
		select {
		case <-ctx.Done():
			break dispatch
		case jobs <- i:
		}
	}
	close(jobs)
	workers.Wait()
	if parent.Err() != nil {
		return parent.Err()
	}
	return firstError
}
