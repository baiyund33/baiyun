package svc

import (
	"baiyun/apps/social/rpc/internal/config"
	"baiyun/apps/social/rpc/internal/permissioncache"
	"baiyun/apps/social/rpc/models"
	"baiyun/apps/user/rpc/userclient"
	"baiyun/pkg/chatdiag"
	"baiyun/pkg/readcache"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Diagnostics        *chatdiag.Collector
	ReadCache          *readcache.Cache
	PermissionCache    *permissioncache.Cache
	Config             config.Config
	MysqlConn          sqlx.SqlConn
	FriendRequestModel models.FriendRequestModel
	UserRpc            userclient.User
	FriendModel        models.FriendModel
	Groups             models.GroupStore
}

func NewServiceContext(c config.Config) *ServiceContext {
	// database/sql将非正数解释为不限连接，配置错误时应拒绝启动。
	if c.Mysql.MaxOpenConns <= 0 {
		panic("Mysql.MaxOpenConns必须大于0")
	}
	cache, err := readcache.New(c.ReadCache)
	if err != nil {
		panic(err)
	}
	conn := sqlx.NewMysql(c.Mysql.DataSource)
	db, err := conn.RawDB()
	if err != nil {
		cache.Close()
		panic(err)
	}
	// 使用模型和诊断共享的同一连接池；不改空闲数和连接生命周期。
	db.SetMaxOpenConns(c.Mysql.MaxOpenConns)
	permissions, err := permissioncache.New(c.PermissionCache)
	if err != nil {
		cache.Close()
		panic(err)
	}
	return &ServiceContext{
		ReadCache:          cache,
		PermissionCache:    permissions,
		Config:             c,
		MysqlConn:          conn,
		FriendRequestModel: models.NewFriendRequestModel(conn),
		UserRpc:            userclient.NewUser(zrpc.MustNewClient(c.UserRpc)),
		FriendModel:        models.NewFriendModel(conn),
		Groups:             models.NewGroupStore(conn),
	}
}
