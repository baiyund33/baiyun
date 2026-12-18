package svc

import (
	immodels "baiyun/apps/im/models"
	"baiyun/apps/im/rpc/internal/config"
	"baiyun/apps/social/rpc/socialclient"
	"baiyun/apps/user/rpc/userclient"

	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Config config.Config

	ChatLogModel immodels.ChatLogModel

	UserRpc   userclient.User
	SocialRpc socialclient.Social
}

func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{
		Config:    c,
		SocialRpc: socialclient.NewSocial(zrpc.MustNewClient(c.SocialRpc)),

		ChatLogModel: immodels.NewChatLogModel(
			c.Mongo.Url,
			c.Mongo.Db,
			"chat_log",
		),

		UserRpc: userclient.NewUser(
			zrpc.MustNewClient(c.UserRpc),
		),
	}
}
