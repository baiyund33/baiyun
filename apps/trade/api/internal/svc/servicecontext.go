package svc

import (
	"github.com/zeromicro/go-zero/zrpc"

	"baiyun/apps/trade/api/internal/config"
	"baiyun/apps/trade/rpc/tradeclient"
)

type ServiceContext struct {
	Config config.Config
	Trade  tradeclient.Trade
}

func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{Config: c, Trade: tradeclient.NewTrade(zrpc.MustNewClient(c.TradeRpc))}
}
