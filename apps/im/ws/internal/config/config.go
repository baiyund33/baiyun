// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	// go-zero 定义的 HTTP 服务配置结构体类型，包含服务名称、监听地址、端口、超时等配置。
	// 例如 YAML 中配置了 Port: 8890，经过 MustLoad 后，c.RestConf.Port 就是 8890。
	rest.RestConf

	//验证登录接口签发的 JWT。
	Auth struct {
		AccessSecret string
	}
	//AllowedOrigins：限制哪些浏览器页面可以连接。
	AllowedOrigins []string

	SocialRpc   zrpc.RpcClientConf
	AccountRpc  zrpc.RpcClientConf `json:",optional"`
	InquiryOnly bool               `json:",default=false"`

	// MongoDB 消息存储配置。
	Mongo struct {
		Url string
		Db  string
	} `json:",optional"`

	Kafka KafkaConfig `json:",optional"`
}

type KafkaConfig struct {
	Enabled bool `json:",default=false"`

	Brokers []string `json:",optional"`
	Topic   string   `json:",optional"`
	GroupID string   `json:",optional"`

	// 等待Kafka确认写入的时间，不代表消息已保存到MongoDB。
	PublishTimeoutMs int `json:",default=3000"`

	// 每个分区积攒一批Mongo写入；1表示逐条模式，便于对照。
	MongoBatchSize   int `json:",default=100"`
	MongoBatchWaitMs int `json:",default=10"`
}
