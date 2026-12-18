package svc

import (
	"baiyun/apps/account/api/internal/config"
	"baiyun/apps/account/rpc/accountclient"
	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Config  config.Config
	Account accountclient.Account
}

func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{Config: c, Account: accountclient.NewAccount(zrpc.MustNewClient(c.AccountRpc))}
}
