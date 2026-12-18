package main

import (
	"flag"
	"fmt"

	"baiyun/apps/trade/rpc/internal/config"
	"baiyun/apps/trade/rpc/internal/server"
	"baiyun/apps/trade/rpc/internal/svc"
	"baiyun/apps/trade/rpc/trade"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/trade.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	ctx := svc.NewServiceContext(c)
	defer ctx.Store.DB.Close()
	stop := ctx.Store.StartExpiry()
	defer stop()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		trade.RegisterTradeServer(grpcServer, server.NewTradeServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
