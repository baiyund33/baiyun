package config

import (
	"github.com/zeromicro/go-zero/zrpc"

	"baiyun/pkg/pgstore"
)

type Config struct {
	zrpc.RpcServerConf
	UserRpc    zrpc.RpcClientConf
	Postgres   pgstore.Config
	PaySeconds int64 `json:",default=900"`
}
