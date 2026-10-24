// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package svc

import (
	"baiyun/apps/im/api/internal/config"
	"baiyun/apps/im/rpc/imclient"

	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Config config.Config

	ImRpc imclient.Im
}

func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{
		Config: c,

		ImRpc: imclient.NewIm(zrpc.MustNewClient(c.ImRpc)),
	}
}
