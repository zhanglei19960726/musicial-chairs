package config

import (
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	DataRedis     redis.RedisConf
	NodeID        string
	AdvertiseAddr string // dialable addr for room affinity, e.g. 127.0.0.1:9003
	ConfigDir     string
}
