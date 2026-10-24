package chatdiag

import (
	"context"

	"github.com/zeromicro/go-zero/core/stores/mon"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// MongoOption为现有业务Client添加监控，不另建诊断连接池。
// 固定指标需事先注册，选项必须在首次创建业务Client之前传入。
func MongoOption(c *Collector, database string) mon.Option {
	return func(opts *options.ClientOptions) {
		if c == nil {
			return
		}

		opts.SetPoolMonitor(&event.PoolMonitor{
			Event: func(e *event.PoolEvent) {
				switch e.Type {
				case event.ConnectionCheckedOut:
					c.ObserveDuration("mongo_pool_checkout", e.Duration, false)
				case event.ConnectionCheckOutFailed:
					c.ObserveDuration("mongo_pool_checkout", e.Duration, true)
				}
			},
		})

		opts.SetMonitor(&event.CommandMonitor{
			Succeeded: func(_ context.Context, e *event.CommandSucceededEvent) {
				if e.CommandName == "insert" && e.DatabaseName == database {
					c.ObserveDuration("mongo_command_insert", e.Duration, false)
				}
			},
			Failed: func(_ context.Context, e *event.CommandFailedEvent) {
				if e.CommandName == "insert" && e.DatabaseName == database {
					c.ObserveDuration("mongo_command_insert", e.Duration, true)
				}
			},
		})
	}
}
