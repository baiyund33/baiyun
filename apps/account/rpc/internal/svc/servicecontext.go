package svc

import (
	"baiyun/apps/account/rpc/internal/config"
	"baiyun/apps/account/rpc/models"
	"baiyun/apps/user/rpc/userclient"
	"baiyun/pkg/pgstore"
	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Store *models.Store
	Users userclient.User
}

func NewServiceContext(c config.Config) *ServiceContext {
	users := userclient.NewUser(zrpc.MustNewClient(c.UserRpc))
	conn, err := pgstore.Open(c.Postgres, "BAIYUN_ACCOUNT_POSTGRES_DSN")
	if err != nil {
		panic(err)
	}
	db, err := conn.RawDB()
	if err != nil {
		panic(err)
	}
	return &ServiceContext{Store: &models.Store{DB: db}, Users: users}
}
