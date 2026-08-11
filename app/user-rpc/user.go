package main

import (
	"flag"
	"fmt"

	"musical-chairs/rpc/pb"
	"musical-chairs/app/user-rpc/internal/cmd"
	"musical-chairs/app/user-rpc/internal/config"
	"musical-chairs/app/user-rpc/internal/logic"
	"musical-chairs/app/user-rpc/internal/server"
	"musical-chairs/app/user-rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "app/user-rpc/etc/user.yaml", "config file")

func main() {
	flag.Parse()
	var c config.Config
	conf.MustLoad(*configFile, &c)
	ctx := svc.NewServiceContext(c)
	dispatcher := cmd.NewDispatcher(logic.NewUserLogic(ctx))

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterUserServer(grpcServer, server.NewUserServer(ctx, dispatcher))
		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()
	fmt.Printf("Starting user rpc at %s...\n", c.ListenOn)
	s.Start()
}
