// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package svc

import (
	"baiyun/apps/account/rpc/accountclient"
	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/ws/internal/config"
	"baiyun/apps/im/ws/internal/connection"
	"baiyun/apps/social/rpc/socialclient"
	"baiyun/pkg/chatdiag"

	"github.com/zeromicro/go-zero/zrpc"

	chatmq "baiyun/apps/im/ws/internal/mq"
)

type ServiceContext struct {
	Diagnostics *chatdiag.Collector
	// 已加载的配置，把 im.go 已经读取好的配置保存下来，后续无需重新加载 YAML。
	Config config.Config

	// 所有请求共享的在线连接管理器。根据用户ID找到对应的连接
	Connections *connection.Manager
	// 咨询窗口不能计为普通私聊或群聊的在线设备。
	InquiryConnections *connection.Manager

	//社交服务客户端
	SocialRpc  socialclient.Social
	AccountRpc accountclient.Account

	// 聊天消息的数据访问入口。
	ChatLogModel immodels.ChatLogModel

	//
	ChatProducer *chatmq.Producer

	// 聊天事件消费者：读取事件并处理。
	ChatConsumer *chatmq.Consumer
}

func NewServiceContext(c config.Config, diagnostics *chatdiag.Collector) *ServiceContext {
	var accounts accountclient.Account
	if len(c.AccountRpc.Endpoints) > 0 || c.AccountRpc.Target != "" || len(c.AccountRpc.Etcd.Hosts) > 0 {
		accounts = accountclient.NewAccount(zrpc.MustNewClient(c.AccountRpc))
	}
	if c.InquiryOnly && (accounts == nil || c.Kafka.Enabled) {
		panic("咨询专用模式要求配置 AccountRpc 且禁用 Kafka")
	}
	producer, err := chatmq.NewProducer(c.Kafka)
	if err != nil {
		panic(err)
	}

	// handler和消费者必须共用这一份连接登记表。
	connections := connection.NewManager()

	var chatLogModel immodels.ChatLogModel
	if !c.InquiryOnly {
		chatLogModel = immodels.NewChatLogModel(
			c.Mongo.Url,
			c.Mongo.Db,
			"chat_log",
			chatdiag.MongoOption(diagnostics, c.Mongo.Db),
		)
	}
	consumer, err := chatmq.NewConsumer(
		c.Kafka,
		chatLogModel,
		connections,
	)
	if err != nil {
		_ = producer.Close()
		panic(err)
	}

	// 返回这个工具箱的指针，让 handler 和 logic 使用同一个对象。
	return &ServiceContext{
		Diagnostics: diagnostics,
		AccountRpc:  accounts,
		Config:      c,
		// 创建在线连接管理器。刚创建时没有用户连接，用户完成 WebSocket 握手后才登记进去。
		Connections:        connections,
		InquiryConnections: connection.NewManager(),
		// zrpc.MustNewClient(...)：创建 RPC 客户端。
		SocialRpc: socialclient.NewSocial(zrpc.MustNewClient(c.SocialRpc)),

		ChatLogModel: chatLogModel,

		ChatProducer: producer,
		ChatConsumer: consumer,
	}
}
