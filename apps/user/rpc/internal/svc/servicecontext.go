package svc

import (
	"baiyun/apps/user/rpc/internal/config"
	"baiyun/apps/user/rpc/models"
	"baiyun/pkg/readcache"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type ServiceContext struct {
	Config    config.Config
	MysqlConn sqlx.SqlConn
	ReadCache *readcache.Cache
	UserModel models.UserModel
}

func NewServiceContext(c config.Config) *ServiceContext {
	cache, err := readcache.New(c.ReadCache)
	if err != nil {
		panic(err)
	}
	conn := sqlx.NewMysql(c.Mysql.DataSource)
	return &ServiceContext{
		Config:    c,
		MysqlConn: conn,
		ReadCache: cache,

		UserModel: models.NewUserModel(conn),
	}
}
