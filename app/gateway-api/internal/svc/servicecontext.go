package svc

import (
	"musical-chairs/pkg/redisx"
	"musical-chairs/app/gateway-api/internal/config"
	"musical-chairs/app/gateway-api/internal/rpcclient"
	"musical-chairs/app/gateway-api/internal/ws"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	Config  config.Config
	Redis   *redis.Redis
	Clients *rpcclient.Clients
	Hub     *ws.Hub
	GWId    string
}

func NewServiceContext(c config.Config) *ServiceContext {
	gwID := c.GatewayID
	if gwID == "" {
		gwID = "gw-" + uuid.NewString()[:8]
	}
	rdb := redisx.MustNew(c.DataRedis)
	sub := goredis.NewClient(&goredis.Options{Addr: c.DataRedis.Host, Password: c.DataRedis.Pass})
	clients := rpcclient.NewClients(c, rdb)
	hub := ws.NewHub(rdb, sub, clients, c.CmdRoutes, gwID)
	return &ServiceContext{Config: c, Redis: rdb, Clients: clients, Hub: hub, GWId: gwID}
}
