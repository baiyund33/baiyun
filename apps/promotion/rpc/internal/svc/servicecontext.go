package svc

import (
	"os"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/zrpc"

	"baiyun/apps/account/rpc/accountclient"
	"baiyun/apps/promotion/rpc/internal/config"
	"baiyun/apps/promotion/rpc/models"
	"baiyun/apps/user/rpc/userclient"
	"baiyun/pkg/pgstore"
)

type ServiceContext struct {
	Store    *models.Store
	Users    userclient.User
	Accounts accountclient.Account
	Admins   map[int64]bool
}

func NewServiceContext(c config.Config) *ServiceContext {
	admins := map[int64]bool{}
	if raw := strings.TrimSpace(os.Getenv("BAIYUN_PROMOTION_ADMIN_IDS")); raw != "" {
		for _, v := range strings.Split(raw, ",") {
			id, e := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if e != nil || id < 1 {
				panic("BAIYUN_PROMOTION_ADMIN_IDS 需为逗号分隔的正整数")
			}
			admins[id] = true
		}
	}
	users := userclient.NewUser(zrpc.MustNewClient(c.UserRpc))
	accounts := accountclient.NewAccount(zrpc.MustNewClient(c.AccountRpc))
	conn, e := pgstore.Open(c.Postgres, "BAIYUN_PROMOTION_POSTGRES_DSN")
	if e != nil {
		panic(e)
	}
	db, e := conn.RawDB()
	if e != nil {
		panic(e)
	}
	return &ServiceContext{Store: &models.Store{DB: db}, Users: users, Accounts: accounts, Admins: admins}
}
