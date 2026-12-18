package svc

import (
	"github.com/zeromicro/go-zero/zrpc"

	"baiyun/apps/trade/rpc/internal/config"
	"baiyun/apps/trade/rpc/models"
	"baiyun/apps/user/rpc/userclient"
	"baiyun/pkg/pgstore"
)

type ServiceContext struct {
	Store *models.Store
	Users userclient.User
}

func NewServiceContext(c config.Config) *ServiceContext {
	if c.PaySeconds < 3 || c.PaySeconds > 86400 {
		panic("PaySeconds 需在 3 到 86400 之间")
	}
	conn, e := pgstore.Open(c.Postgres, "BAIYUN_TRADE_POSTGRES_DSN")
	if e != nil {
		panic(e)
	}
	db, e := conn.RawDB()
	if e != nil {
		panic(e)
	}
	return &ServiceContext{Store: &models.Store{DB: db, PaySeconds: c.PaySeconds}, Users: userclient.NewUser(zrpc.MustNewClient(c.UserRpc))}
}
