// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package main

import (
	"flag"
	"fmt"
	"os"

	"baiyun/apps/im/ws/internal/config"
	"baiyun/apps/im/ws/internal/handler"
	"baiyun/apps/im/ws/internal/svc"
	"baiyun/pkg/chatdiag"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/stores/mon"
	"github.com/zeromicro/go-zero/rest"
)

var configFile = flag.String("f", "etc/im.yaml", "the config file")

func main() {
	flag.Parse()

	// 声明一个 config.Config 类型的变量 c，还没有读取配置文件。
	// 此时字段是各自的默认零值：直到执行mustload才把 YAML 配置文件中的值读取并填入 c
	var c config.Config
	// 读取配置文件，将配置填入结构体；加载失败时直接终止程序 将*configFile 指定的配置文件内容，填入结构体变量 c
	conf.MustLoad(*configFile, &c)

	// 关闭Mongo普通成功日志，保留慢查询、错误和独立诊断汇总。
	mon.DisableInfoLog()

	// 使用已经加载的 HTTP 配置，创建 go-zero HTTP 服务，并赋给 server
	// c.RestConf	从配置变量 c 中取出 HTTP 配置，例如监听地址、端口
	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	// 必须先创建统计器，再将监控选项交给首次初始化的Mongo业务Client。
	diagnostics := chatdiag.New(os.Getenv("BAIYUN_CHAT_DIAGNOSTICS") == "true", "im-ws",
		"permission_rpc", "mongo_insert",
		"kafka_fetch", "kafka_dispatch_wait", "kafka_mongo_save", "kafka_forward", "kafka_commit",
		"kafka_mongo_save_batch",
		"mongo_pool_checkout", "mongo_command_insert")
	ctx := svc.NewServiceContext(c, diagnostics)
	stopOrders := ctx.StartOrders(os.Getenv("BAIYUN_IM_TRADE_DSN"))
	defer stopOrders()
	if c.Kafka.Enabled {
		fmt.Printf("Kafka Mongo batch: size=%d wait=%dms\n", c.Kafka.MongoBatchSize, c.Kafka.MongoBatchWaitMs)
	}
	defer ctx.ChatProducer.Close() // 在当前main()函数退出前，关闭Kafka生产者并释放资源。

	ctx.Diagnostics.Start(nil)
	defer ctx.Diagnostics.Stop()
	ctx.ChatConsumer.SetDiagnostics(ctx.Diagnostics)
	// 把接口路径和对应的处理函数注册到 HTTP 服务上，同时把服务依赖交给处理函数。
	handler.RegisterHandlers(server, ctx)

	stopConsumer, err := startChatConsumer(ctx)
	if err != nil {
		_ = ctx.ChatConsumer.Close()
		panic(err)
	}
	defer stopConsumer()

	fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)
	// 开始监听，接收请求。
	server.Start()
}
