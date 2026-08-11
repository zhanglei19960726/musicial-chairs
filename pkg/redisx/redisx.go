package redisx

import (
	"fmt"
	"log"
	"time"

	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/protobuf/proto"
)

const storageVersionKey = "mc:storage:v2"

func MustNew(c redis.RedisConf) *redis.Redis {
	rdb := redis.MustNewRedis(c)
	if err := migrateStorage(rdb); err != nil {
		log.Printf("[redisx] storage migration: %v", err)
	}
	return rdb
}

// migrateStorage removes legacy JSON-era mc:* keys once when upgrading to protobuf storage.
func migrateStorage(rdb *redis.Redis) error {
	if v, _ := rdb.Get(storageVersionKey); v == "1" {
		return nil
	}
	keys, err := rdb.Keys("mc:*")
	if err != nil {
		return err
	}
	var toDel []string
	for _, k := range keys {
		if k == storageVersionKey {
			continue
		}
		toDel = append(toDel, k)
	}
	if len(toDel) > 0 {
		if _, err := rdb.Del(toDel...); err != nil {
			return err
		}
		log.Printf("[redisx] purged %d legacy redis keys (JSON → protobuf)", len(toDel))
	}
	return rdb.Set(storageVersionKey, "1")
}

const (
	KeyTokenPrefix   = "mc:token:"
	KeyPlayerPrefix  = "mc:player:"
	KeyAccountPrefix = "mc:account:"
	KeyMatchQueue    = "mc:match:queue"
	KeyMatchWait     = "mc:match:wait"
	KeyMatchLock     = "mc:match:form_lock"
	KeyRoomNode      = "mc:room:node:"
	KeyPlayerRoom    = "mc:player:room:"
	KeyPlayerGW      = "mc:player:gw:"
	KeyMatchLobbyRoom  = "mc:match:lobby:room"
	KeyMatchLobbySince = "mc:match:lobby:since"
	KeyMatchLobbyBotNext = "mc:match:lobby:bot:next"
	KeyPushChannel       = "mc:push"
	KeyGWChannel         = "mc:push:gw:"
	KeyRankGrabs         = "mc:rank:grabs"
	KeyRankWins          = "mc:rank:wins"
)

func TokenKey(token string) string     { return KeyTokenPrefix + token }
func PlayerKey(id string) string       { return KeyPlayerPrefix + id }
func AccountKey(name string) string    { return KeyAccountPrefix + name }
func RoomNodeKey(roomID string) string { return KeyRoomNode + roomID }
func PlayerRoomKey(pid string) string  { return KeyPlayerRoom + pid }
func PlayerGWKey(pid string) string    { return KeyPlayerGW + pid }
func GWChannel(gwID string) string     { return KeyGWChannel + gwID }

func TryLock(rdb *redis.Redis, key, val string, ttl time.Duration) (bool, error) {
	sec := int(ttl.Seconds())
	if sec < 1 {
		sec = 1
	}
	return rdb.SetnxEx(key, val, sec)
}

func Unlock(rdb *redis.Redis, key, val string) error {
	cur, err := rdb.Get(key)
	if err == redis.Nil {
		return nil
	}
	if err != nil {
		return err
	}
	var rec pb.FormLockRecord
	if err := proto.Unmarshal([]byte(cur), &rec); err != nil {
		if cur != val {
			return fmt.Errorf("lock owned by others")
		}
	} else if rec.Token != val {
		return fmt.Errorf("lock owned by others")
	}
	_, err = rdb.Del(key)
	return err
}

func ZAddNow(rdb *redis.Redis, key, member string) error {
	_, err := rdb.Zadd(key, time.Now().Unix(), member)
	return err
}

func ZScoreInt(rdb *redis.Redis, key, member string) (int64, bool, error) {
	score, err := rdb.Zscore(key, member)
	if err != nil {
		// go-zero / go-redis: missing member returns Nil
		if err == redis.Nil {
			return 0, false, nil
		}
		return 0, false, err
	}
	return score, true, nil
}
