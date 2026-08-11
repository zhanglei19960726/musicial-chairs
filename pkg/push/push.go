package push

import (
	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/pkg/redisx"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

type Publisher struct {
	rdb *redis.Redis
}

func NewPublisher(rdb *redis.Redis) *Publisher {
	return &Publisher{rdb: rdb}
}

func (p *Publisher) ToPlayer(playerID string, env protocol.Envelope) error {
	gw, err := redisstore.GetPlayerGW(p.rdb, playerID)
	if err != nil && err != redis.Nil {
		return err
	}
	raw, err := redisstore.MarshalPushMessage(playerID, gw, env)
	if err != nil {
		return err
	}
	channel := redisx.KeyPushChannel
	if gw != "" {
		channel = redisx.GWChannel(gw)
	}
	_, err = p.rdb.Publish(channel, raw)
	return err
}

func (p *Publisher) ToPlayers(playerIDs []string, env protocol.Envelope) {
	for _, id := range playerIDs {
		_ = p.ToPlayer(id, env)
	}
}
