package main

import (
	"flag"
	"fmt"

	"musical-chairs/app/match-rpc/internal/cmd"
	"musical-chairs/app/match-rpc/internal/config"
	"musical-chairs/app/match-rpc/internal/logic"
	"musical-chairs/app/match-rpc/internal/server"
	"musical-chairs/app/match-rpc/internal/svc"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "app/match-rpc/etc/match.yaml", "config file")

func main() {
	flag.Parse()
	var c config.Config
	conf.MustLoad(*configFile, &c)
	ctx := svc.NewServiceContext(c)
	dispatcher := cmd.NewDispatcher(logic.NewMatchLogic(ctx))

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterMatchServer(grpcServer, server.NewMatchServer(dispatcher))
		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()
	fmt.Printf("Starting match rpc at %s...\n", c.ListenOn)
	s.Start()
}
