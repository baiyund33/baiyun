package svc

import (
	"os"

	"github.com/zeromicro/go-zero/zrpc"

	"baiyun/apps/promotion/api/internal/config"
	"baiyun/apps/promotion/rpc/promotionclient"
)

type ServiceContext struct {
	Config    config.Config
	Promotion promotionclient.Promotion
	CodeKey   []byte
}

func NewServiceContext(c config.Config) *ServiceContext {
	key := os.Getenv("BAIYUN_PROMOTION_CODE_KEY")
	if len(key) < 32 || key == c.Auth.AccessSecret {
		panic("请配置独立、至少32字节的 BAIYUN_PROMOTION_CODE_KEY")
	}
	return &ServiceContext{Config: c, Promotion: promotionclient.NewPromotion(zrpc.MustNewClient(c.PromotionRpc)), CodeKey: []byte(key)}
}
