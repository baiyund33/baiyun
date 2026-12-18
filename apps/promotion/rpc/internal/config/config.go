package config

import (
	"github.com/zeromicro/go-zero/zrpc"

	"baiyun/pkg/pgstore"
)

type Config struct {
	zrpc.RpcServerConf
	Postgres   pgstore.Config
	UserRpc    zrpc.RpcClientConf
	AccountRpc zrpc.RpcClientConf
}
