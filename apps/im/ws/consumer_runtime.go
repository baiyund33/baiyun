package main

import (
	"context"
	"fmt"
	"os"

	chatmq "baiyun/apps/im/ws/internal/mq"
	"baiyun/apps/im/ws/internal/svc"

	"github.com/zeromicro/go-zero/core/proc"
)

func startChatConsumer(svcCtx *svc.ServiceContext) (func(), error) {
	// 未启用Kafka时，返回一个不做任何操作的停止函数。
	if svcCtx.ChatConsumer == nil {
		return func() {}, nil
	}

	task, err := chatmq.StartConsumerTask(
		context.Background(),
		svcCtx.ChatConsumer,
	)
	if err != nil {
		return nil, err
	}

	stop := func() {
		if err := task.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "关闭Kafka消费者失败：", err)
		}
	}

	// Linux收到退出信号时，由go-zero调用停止函数。
	proc.AddShutdownListener(stop)

	go func() {
		err, ok := <-task.Errors()

		// 通道正常关闭，或者没有消费错误。
		if !ok || err == nil {
			return
		}

		fmt.Fprintln(
			os.Stderr,
			"Kafka消费者异常，服务即将退出：",
			err,
		)

		// os.Exit不会执行defer，因此在这里显式清理。
		stop()

		if closeErr := svcCtx.ChatProducer.Close(); closeErr != nil {
			fmt.Fprintln(
				os.Stderr,
				"关闭Kafka生产者失败：",
				closeErr,
			)
		}

		os.Exit(1)
	}()

	return stop, nil
}
