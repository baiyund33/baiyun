package config

import (
	"baiyun/pkg/pgstore"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	Postgres pgstore.Config
	UserRpc  zrpc.RpcClientConf
}
