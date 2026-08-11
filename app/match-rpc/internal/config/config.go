package config

import (
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	DataRedis redis.RedisConf
	ConfigDir string
	GameRpc   zrpc.RpcClientConf
}
