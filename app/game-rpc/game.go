package main

import (
	"flag"
	"fmt"

	"musical-chairs/app/game-rpc/internal/cmd"
	"musical-chairs/app/game-rpc/internal/config"
	"musical-chairs/app/game-rpc/internal/logic"
	"musical-chairs/app/game-rpc/internal/server"
	"musical-chairs/app/game-rpc/internal/svc"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "app/game-rpc/etc/game.yaml", "config file")

func main() {
	flag.Parse()
	var c config.Config
	conf.MustLoad(*configFile, &c)
	ctx := svc.NewServiceContext(c)
	dispatcher := cmd.NewDispatcher(logic.NewGameLogic(ctx))

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterGameServer(grpcServer, server.NewGameServer(dispatcher))
		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()
	fmt.Printf("Starting game rpc at %s node=%s advertise=%s...\n", c.ListenOn, ctx.NodeID, ctx.AdvertiseAddr)
	s.Start()
}
