package config

import (
	"baiyun/pkg/readcache"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	Mysql struct {
		DataSource string
	}
	Redisx    redis.RedisConf  `json:",optional"` // 兼容旧配置；新缓存由ReadCache控制。
	ReadCache readcache.Config `json:",optional"`
}
