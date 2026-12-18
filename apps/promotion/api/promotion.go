// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package main

import (
	"flag"
	"fmt"
	"os"

	"baiyun/apps/promotion/api/internal/config"
	"baiyun/apps/promotion/api/internal/handler"
	"baiyun/apps/promotion/api/internal/svc"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
)

var configFile = flag.String("f", "etc/promotion.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	c.Auth.AccessSecret = os.Getenv("BAIYUN_PROMOTION_JWT_SECRET")
	if len(c.Auth.AccessSecret) < 8 {
		panic("请配置与 user-api 一致的 BAIYUN_PROMOTION_JWT_SECRET")
	}
	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	ctx := svc.NewServiceContext(c)
	handler.RegisterHandlers(server, ctx)

	fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)
	server.Start()
}
