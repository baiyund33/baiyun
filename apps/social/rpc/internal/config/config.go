package config

import (
	"baiyun/apps/social/rpc/internal/permissioncache"
	"baiyun/pkg/pgstore"
	"baiyun/pkg/profileevent"
	"baiyun/pkg/readcache"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	Postgres pgstore.Config `json:",optional"`

	UserRpc         zrpc.RpcClientConf
	ReadCache       readcache.Config            `json:",optional"`
	PermissionCache permissioncache.Config      `json:",optional"`
	ProfileEvents   profileevent.ConsumerConfig `json:",optional"`
}
