package mq

import (
	"context" // 通知任务取消、控制超时
	"errors"  // 创建错误
	"sync"    // 控制并发，这里使用 Once
)

// 任务保存的字段
type ConsumerTask struct {
	consumer *Consumer
	cancel   context.CancelFunc

	done   chan struct{}
	errors chan error

	stopOnce sync.Once
	closeErr error
	runErr   error // done关闭后读取，确保退出尾批提交错误不会被忽略。
}

func StartConsumerTask(parent context.Context, consumer *Consumer) (*ConsumerTask, error) {
	// 检查启动参数,接收父上下文和消费者，返回创建的任务或错误。
	if parent == nil {
		return nil, errors.New("消费者父上下文不能为空")
	}
	if consumer == nil {
		return nil, errors.New("消费者不能为空")
	}

	// 创建可取消的上下文
	ctx, cancel := context.WithCancel(parent)

	// 创建任务对象和通道
	// - done：用于等待任务结束。
	// - errors：容量为 1，可以暂存一个错误。即使入口还没来得及读取，后台任务也能把错误放进去并退出。
	// 这里只报告一次 Run() 的最终错误，因此一个位置就够用。
	task := &ConsumerTask{
		consumer: consumer,
		cancel:   cancel,
		done:     make(chan struct{}),
		errors:   make(chan error, 1),
	}

	// 后台运行消费者
	// 启动一个 goroutine，并发运行其中代码，启动函数不用一直等待消费者。
	go func() {
		// 后台函数退出时关闭通道。defer 按后进先出的顺序执行，所以这里先关闭 errors，再关闭 done
		defer close(task.done)
		defer close(task.errors)

		// 持续消费消息，直到发生错误或者收到取消通知。
		err := consumer.Run(ctx)
		task.runErr = err

		// Run已将正常取消归一为nil；尾批提交失败即使发生在退出时也要上报。
		if err != nil {
			task.errors <- err
		}
	}()

	return task, nil
}

// 对外提供错误通道
// <-chan error 是只读通道：调用方可以接收错误，不能通过这个返回值发送错误。
func (t *ConsumerTask) Errors() <-chan error {
	return t.errors
}

// 安全停止任务
func (t *ConsumerTask) Stop() error {
	// 允许对空任务调用 Stop()，方便统一清理。
	if t == nil {
		return nil
	}
	// 即使多个地方同时调用 Stop()，里面的清理代码也只执行一次；其他调用会等待这次清理完成。
	t.stopOnce.Do(func() {
		// 通知消费循环及正在处理的操作取消。
		t.cancel()

		// <-t.done 没有把结果返回给谁，它只是让当前执行 Stop() 的 goroutine 等待。
		// 等待后台函数关闭 done，确认消费循环已经结束。通道已经关闭时，这行立即返回。
		// 后台消费循环结束时执行：
		// 此时，等待中的 <-t.done 就会结束阻塞，继续执行下一行。
		<-t.done
		// Run先提交已完成尾批，之后才能关闭Reader。
		t.closeErr = errors.Join(t.runErr, t.consumer.Close())
	})

	// 同时返回运行/尾批提交和关闭错误，避免停机取消掩盖故障。
	return t.closeErr
}
