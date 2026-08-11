package config

import (
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	rest.RestConf
	DataRedis redis.RedisConf
	GatewayID string
	WebDir    string
	UserRpc   zrpc.RpcClientConf
	MatchRpc  zrpc.RpcClientConf
	GameRpc   zrpc.RpcClientConf
	CmdRoutes []CmdRoute
}

type CmdRoute struct {
	Min     int32
	Max     int32
	Service string
}
