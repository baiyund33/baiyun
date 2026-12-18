package main

import (
	"flag"
	"fmt"

	"baiyun/apps/user/rpc/internal/config"
	"baiyun/apps/user/rpc/internal/server"
	"baiyun/apps/user/rpc/internal/svc"
	"baiyun/apps/user/rpc/user"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/user.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	// 用户写入包含密码哈希，关闭逐条普通SQL成功日志。
	sqlx.DisableStmtLog()
	ctx := svc.NewServiceContext(c)
	db, err := ctx.SQLConn.RawDB()
	if err != nil {
		panic(err)
	}
	defer db.Close()
	defer ctx.ReadCache.Close()
	if ctx.ProfileProducer != nil {
		defer ctx.ProfileProducer.Close()
	}

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		user.RegisterUserServer(grpcServer, server.NewUserServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
