package svc

import (
	"baiyun/apps/social/rpc/internal/config"
	"baiyun/apps/social/rpc/internal/permissioncache"
	"baiyun/apps/social/rpc/models"
	"baiyun/apps/user/rpc/userclient"
	"baiyun/pkg/chatdiag"
	"baiyun/pkg/pgstore"
	"baiyun/pkg/profileevent"
	"baiyun/pkg/readcache"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Diagnostics          *chatdiag.Collector
	ReadCache            *readcache.Cache
	PermissionCache      *permissioncache.Cache
	ProfileConsumer      *profileevent.Consumer
	ProfileEventsEnabled bool
	Config               config.Config
	SQLConn              sqlx.SqlConn
	FriendRequestModel   models.FriendRequestModel
	UserRpc              userclient.User
	FriendModel          models.FriendModel
	Groups               models.GroupStore
}

func NewServiceContext(c config.Config) *ServiceContext {
	cache, err := readcache.New(c.ReadCache)
	if err != nil {
		panic(err)
	}
	conn, err := pgstore.Open(c.Postgres, "BAIYUN_SOCIAL_POSTGRES_DSN")
	if err != nil {
		_ = cache.Close()
		panic(err)
	}
	permissions, err := permissioncache.New(c.PermissionCache)
	if err != nil {
		cache.Close()
		panic(err)
	}
	friendModel := models.NewFriendModel(conn)
	var invalidator profileevent.BatchInvalidator
	if cache != nil {
		invalidator = cache
	}
	profileConsumer, err := profileevent.NewConsumer(c.ProfileEvents, friendModel, invalidator)
	if err != nil {
		_ = permissions.Close()
		_ = cache.Close()
		panic(err)
	}
	return &ServiceContext{
		ReadCache:            cache,
		PermissionCache:      permissions,
		ProfileConsumer:      profileConsumer,
		ProfileEventsEnabled: profileConsumer != nil,
		Config:               c,
		SQLConn:              conn,
		FriendRequestModel:   models.NewFriendRequestModel(conn),
		UserRpc:              userclient.NewUser(zrpc.MustNewClient(c.UserRpc)),
		FriendModel:          friendModel,
		Groups:               models.NewGroupStore(conn),
	}
}
