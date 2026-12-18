package profileevent

import (
	"context"
	"errors"
	"sync"
)

// Task 管理后台用户资料事件消费协程的启动与优雅停机。
type Task struct {
	consumer *Consumer
	cancel   context.CancelFunc
	done     chan struct{}

	stopOnce sync.Once
	closeErr error
	runErr   error
}

func StartTask(parent context.Context, consumer *Consumer) (*Task, error) {
	if parent == nil {
		return nil, errors.New("父上下文不能为空")
	}
	if consumer == nil {
		return nil, nil
	}
	ctx, cancel := context.WithCancel(parent)
	task := &Task{
		consumer: consumer,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	go func() {
		defer close(task.done)
		task.runErr = consumer.Run(ctx)
	}()
	return task, nil
}

// Stop 先取消消费上下文、等待正在处理的消息收尾退出，最后再关闭 Kafka Reader。
func (t *Task) Stop() error {
	if t == nil {
		return nil
	}
	t.stopOnce.Do(func() {
		t.cancel()
		<-t.done
		t.closeErr = errors.Join(t.runErr, t.consumer.Close())
	})
	return t.closeErr
}
