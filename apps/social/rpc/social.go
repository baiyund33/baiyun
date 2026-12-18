package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	"baiyun/apps/social/rpc/internal/config"
	"baiyun/apps/social/rpc/internal/server"
	"baiyun/apps/social/rpc/internal/svc"
	"baiyun/apps/social/rpc/social"
	"baiyun/pkg/chatdiag"
	"baiyun/pkg/profileevent"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/social.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	// 关闭普通SQL成功日志，保留慢查询、错误和独立诊断汇总。
	sqlx.DisableStmtLog()
	ctx := svc.NewServiceContext(c)
	db, err := ctx.SQLConn.RawDB()
	if err != nil {
		panic(err)
	}
	defer db.Close()
	defer ctx.ReadCache.Close()
	defer ctx.PermissionCache.Close()
	profileTask, err := profileevent.StartTask(context.Background(), ctx.ProfileConsumer)
	if err != nil {
		_ = ctx.ProfileConsumer.Close()
		panic(err)
	}
	stopProfileConsumer := func() {
		if stopErr := profileTask.Stop(); stopErr != nil {
			fmt.Fprintln(os.Stderr, "关闭用户资料事件消费者失败：", stopErr)
		}
	}
	proc.AddShutdownListener(stopProfileConsumer)
	defer stopProfileConsumer()
	fmt.Printf("Friend permission cache: enabled=%t, profile events consumer: enabled=%t\n",
		ctx.PermissionCache != nil, ctx.ProfileConsumer != nil)
	warmCtx, cancelWarm := context.WithTimeout(context.Background(), 2*time.Second)
	if err := ctx.PermissionCache.Warmup(warmCtx); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	cancelWarm()
	ctx.Diagnostics = chatdiag.New(os.Getenv("BAIYUN_CHAT_DIAGNOSTICS") == "true", "social-rpc", "friend_sql_mutual", "permission_check")
	ctx.Diagnostics.Start(func() (sql.DBStats, error) {
		ctx.PermissionCache.LogStats()
		db, err := ctx.SQLConn.RawDB()
		if err != nil {
			return sql.DBStats{}, err
		}
		return db.Stats(), nil
	})
	defer ctx.Diagnostics.Stop()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		social.RegisterSocialServer(grpcServer, server.NewSocialServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
