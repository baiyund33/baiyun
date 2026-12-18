package svc

import (
	"baiyun/apps/user/rpc/internal/config"
	"baiyun/apps/user/rpc/models"
	"baiyun/pkg/pgstore"
	"baiyun/pkg/profileevent"
	"baiyun/pkg/readcache"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type ServiceContext struct {
	Config          config.Config
	SQLConn         sqlx.SqlConn
	ReadCache       *readcache.Cache
	ProfileProducer profileevent.Publisher
	UserModel       models.UserModel
}

func NewServiceContext(c config.Config) *ServiceContext {
	cache, err := readcache.New(c.ReadCache)
	if err != nil {
		panic(err)
	}
	producer, err := profileevent.NewProducer(c.ProfileEvents)
	if err != nil {
		_ = cache.Close()
		panic(err)
	}
	var publisher profileevent.Publisher
	if producer != nil {
		publisher = producer
	}
	conn, err := pgstore.Open(c.Postgres, "BAIYUN_USER_POSTGRES_DSN")
	if err != nil {
		if producer != nil {
			_ = producer.Close()
		}
		_ = cache.Close()
		panic(err)
	}
	return &ServiceContext{
		Config:          c,
		SQLConn:         conn,
		ReadCache:       cache,
		ProfileProducer: publisher,

		UserModel: models.NewUserModel(conn),
	}
}
