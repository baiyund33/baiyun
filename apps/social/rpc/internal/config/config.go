package config

import (
	"baiyun/apps/social/rpc/internal/permissioncache"
	"baiyun/pkg/readcache"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	Mysql struct {
		DataSource string
		// 仅控制本服务共享SQL连接池，默认保持go-zero原有的64。
		MaxOpenConns int `json:",default=64"`
	}

	UserRpc         zrpc.RpcClientConf
	ReadCache       readcache.Config       `json:",optional"`
	PermissionCache permissioncache.Config `json:",optional"`
}
