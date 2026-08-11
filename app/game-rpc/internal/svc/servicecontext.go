package svc

import (
	"context"
	"log"

	"musical-chairs/pkg/configwatch"
	"musical-chairs/pkg/gameconf"
	"musical-chairs/pkg/push"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/pkg/redisx"
	"musical-chairs/app/game-rpc/internal/config"
	"musical-chairs/app/game-rpc/internal/room"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	Config        config.Config
	Redis         *redis.Redis
	GameConf      *gameconf.Store
	Rooms         *room.Manager
	Push          *push.Publisher
	NodeID        string
	AdvertiseAddr string
	stopWatch     context.CancelFunc
}

func NewServiceContext(c config.Config) *ServiceContext {
	node := c.NodeID
	if node == "" {
		node = "game-" + uuid.NewString()[:8]
	}
	advertise := c.AdvertiseAddr
	if advertise == "" {
		advertise = c.ListenOn
	}
	rdb := redisx.MustNew(c.DataRedis)
	pub := push.NewPublisher(rdb)
	store := gameconf.NewStore()
	dir := c.ConfigDir
	if dir == "" {
		dir = "configs/deploy"
	}
	w, err := configwatch.New(dir, func(name string, data []byte) {
		if err := store.ApplyYAML(data); err != nil {
			log.Printf("[game] apply config %s: %v", name, err)
			return
		}
		log.Printf("[game] config updated: %+v", store.Get())
	})
	ctx, cancel := context.WithCancel(context.Background())
	if err != nil {
		log.Printf("[game] configwatch init failed: %v", err)
	} else {
		_ = w.LoadAll()
		go w.Run(ctx.Done())
	}
	return &ServiceContext{
		Config:        c,
		Redis:         rdb,
		GameConf:      store,
		Rooms: room.NewManager(pub, node, rdb, func(roomID string, realIDs []string) {
			cur, _ := redisstore.GetLobbyRoom(rdb)
			if cur == roomID {
				redisstore.ClearLobbyKeys(rdb)
			}
			_ = redisstore.DelRoomNode(rdb, roomID)
			for _, id := range realIDs {
				_ = redisstore.DelPlayerRoom(rdb, id)
			}
		}),
		Push:          pub,
		NodeID:        node,
		AdvertiseAddr: advertise,
		stopWatch:     cancel,
	}
}
