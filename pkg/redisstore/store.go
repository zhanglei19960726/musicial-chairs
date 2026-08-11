package redisstore

import (
	"fmt"

	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisx"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/protobuf/proto"
)

var errEmpty = fmt.Errorf("redis value empty")

func marshal(m proto.Message) (string, error) {
	b, err := proto.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func unmarshal(data string, m proto.Message) error {
	if data == "" {
		return errEmpty
	}
	return proto.Unmarshal([]byte(data), m)
}

// --- account ---

func GetAccount(rdb *redis.Redis, username string) (*pb.AccountRecord, error) {
	raw, err := rdb.Get(redisx.AccountKey(username))
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	var rec pb.AccountRecord
	if err := unmarshal(raw, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

func SetAccount(rdb *redis.Redis, username string, rec *pb.AccountRecord) error {
	raw, err := marshal(rec)
	if err != nil {
		return err
	}
	return rdb.Set(redisx.AccountKey(username), raw)
}

// --- token ---

func SetToken(rdb *redis.Redis, token, playerID string, ttlSec int) error {
	raw, err := marshal(&pb.TokenRecord{PlayerId: playerID})
	if err != nil {
		return err
	}
	return rdb.Setex(redisx.TokenKey(token), raw, ttlSec)
}

func GetTokenPlayerID(rdb *redis.Redis, token string) (string, error) {
	raw, err := rdb.Get(redisx.TokenKey(token))
	if err != nil {
		return "", err
	}
	if raw == "" {
		return "", nil
	}
	var rec pb.TokenRecord
	if err := unmarshal(raw, &rec); err != nil {
		return "", err
	}
	return rec.PlayerId, nil
}

func DelToken(rdb *redis.Redis, token string) error {
	_, err := rdb.Del(redisx.TokenKey(token))
	return err
}

// --- character ---

func CharacterToProto(c protocol.Character) *pb.CharacterRecord {
	return &pb.CharacterRecord{
		PlayerId: c.PlayerID,
		Nickname: c.Nickname,
		Avatar:   c.Avatar,
		IsBot:    c.IsBot,
	}
}

func CharacterFromProto(c *pb.CharacterRecord) protocol.Character {
	if c == nil {
		return protocol.Character{}
	}
	return protocol.Character{
		PlayerID: c.PlayerId,
		Nickname: c.Nickname,
		Avatar:   c.Avatar,
		IsBot:    c.IsBot,
	}
}

func SetCharacter(rdb *redis.Redis, playerID string, char protocol.Character) error {
	raw, err := marshal(CharacterToProto(char))
	if err != nil {
		return err
	}
	return rdb.Set(redisx.PlayerKey(playerID), raw)
}

func GetCharacter(rdb *redis.Redis, playerID string) (*protocol.Character, error) {
	raw, err := rdb.Get(redisx.PlayerKey(playerID))
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	var rec pb.CharacterRecord
	if err := unmarshal(raw, &rec); err != nil {
		return nil, err
	}
	c := CharacterFromProto(&rec)
	return &c, nil
}

// --- player info (match queue) ---

func PlayerInfoToProto(p protocol.PlayerInfo) *pb.PlayerInfoRecord {
	return &pb.PlayerInfoRecord{
		PlayerId: p.PlayerID,
		Nickname: p.Nickname,
		Avatar:   p.Avatar,
		IsBot:    p.IsBot,
	}
}

func PlayerInfoFromProto(p *pb.PlayerInfoRecord) protocol.PlayerInfo {
	if p == nil {
		return protocol.PlayerInfo{}
	}
	return protocol.PlayerInfo{
		PlayerID: p.PlayerId,
		Nickname: p.Nickname,
		Avatar:   p.Avatar,
		IsBot:    p.IsBot,
	}
}

func MarshalPlayerInfo(p protocol.PlayerInfo) (string, error) {
	return marshal(PlayerInfoToProto(p))
}

func UnmarshalPlayerInfo(raw string) (protocol.PlayerInfo, error) {
	var rec pb.PlayerInfoRecord
	if err := unmarshal(raw, &rec); err != nil {
		return protocol.PlayerInfo{}, err
	}
	return PlayerInfoFromProto(&rec), nil
}

// --- player gateway ---

func SetPlayerGW(rdb *redis.Redis, playerID, gatewayID string, ttlSec int) error {
	raw, err := marshal(&pb.PlayerGWRecord{GatewayId: gatewayID})
	if err != nil {
		return err
	}
	return rdb.Setex(redisx.PlayerGWKey(playerID), raw, ttlSec)
}

func GetPlayerGW(rdb *redis.Redis, playerID string) (string, error) {
	raw, err := rdb.Get(redisx.PlayerGWKey(playerID))
	if err != nil {
		return "", err
	}
	if raw == "" {
		return "", nil
	}
	var rec pb.PlayerGWRecord
	if err := unmarshal(raw, &rec); err != nil {
		return "", err
	}
	return rec.GatewayId, nil
}

func DelPlayerGW(rdb *redis.Redis, playerID string) error {
	_, err := rdb.Del(redisx.PlayerGWKey(playerID))
	return err
}

// --- player room ---

func SetPlayerRoom(rdb *redis.Redis, playerID, roomID string, ttlSec int) error {
	raw, err := marshal(&pb.PlayerRoomRecord{RoomId: roomID})
	if err != nil {
		return err
	}
	return rdb.Setex(redisx.PlayerRoomKey(playerID), raw, ttlSec)
}

func GetPlayerRoom(rdb *redis.Redis, playerID string) (string, error) {
	raw, err := rdb.Get(redisx.PlayerRoomKey(playerID))
	if err != nil {
		return "", err
	}
	if raw == "" {
		return "", nil
	}
	var rec pb.PlayerRoomRecord
	if err := unmarshal(raw, &rec); err != nil {
		return "", err
	}
	return rec.RoomId, nil
}

func DelPlayerRoom(rdb *redis.Redis, playerID string) error {
	_, err := rdb.Del(redisx.PlayerRoomKey(playerID))
	return err
}

// --- room node ---

func SetRoomNode(rdb *redis.Redis, roomID, advertiseAddr, nodeID string, ttlSec int) error {
	raw, err := marshal(&pb.RoomNodeRecord{
		AdvertiseAddr: advertiseAddr,
		NodeId:        nodeID,
	})
	if err != nil {
		return err
	}
	return rdb.Setex(redisx.RoomNodeKey(roomID), raw, ttlSec)
}

func GetRoomNodeAddr(rdb *redis.Redis, roomID string) (string, error) {
	raw, err := rdb.Get(redisx.RoomNodeKey(roomID))
	if err != nil {
		return "", err
	}
	if raw == "" {
		return "", nil
	}
	var rec pb.RoomNodeRecord
	if err := unmarshal(raw, &rec); err != nil {
		return "", err
	}
	return rec.AdvertiseAddr, nil
}

func DelRoomNode(rdb *redis.Redis, roomID string) error {
	_, err := rdb.Del(redisx.RoomNodeKey(roomID))
	return err
}

// --- lobby ---

func SetLobbyRoom(rdb *redis.Redis, roomID string, ttlSec int) error {
	raw, err := marshal(&pb.LobbyRoomRecord{RoomId: roomID})
	if err != nil {
		return err
	}
	return rdb.Setex(redisx.KeyMatchLobbyRoom, raw, ttlSec)
}

func GetLobbyRoom(rdb *redis.Redis) (string, error) {
	raw, err := rdb.Get(redisx.KeyMatchLobbyRoom)
	if err != nil {
		return "", err
	}
	if raw == "" {
		return "", nil
	}
	var rec pb.LobbyRoomRecord
	if err := unmarshal(raw, &rec); err != nil {
		return "", err
	}
	return rec.RoomId, nil
}

func SetLobbySince(rdb *redis.Redis, sinceUnix int64, ttlSec int) error {
	raw, err := marshal(&pb.LobbySinceRecord{SinceUnix: sinceUnix})
	if err != nil {
		return err
	}
	return rdb.Setex(redisx.KeyMatchLobbySince, raw, ttlSec)
}

func GetLobbySince(rdb *redis.Redis) (int64, bool, error) {
	raw, err := rdb.Get(redisx.KeyMatchLobbySince)
	if err != nil {
		return 0, false, err
	}
	if raw == "" {
		return 0, false, nil
	}
	var rec pb.LobbySinceRecord
	if err := unmarshal(raw, &rec); err != nil {
		return 0, false, err
	}
	return rec.SinceUnix, true, nil
}

func SetLobbyBotNext(rdb *redis.Redis, nextUnix int64, ttlSec int) error {
	raw, err := marshal(&pb.LobbyBotNextRecord{NextUnix: nextUnix})
	if err != nil {
		return err
	}
	return rdb.Setex(redisx.KeyMatchLobbyBotNext, raw, ttlSec)
}

func GetLobbyBotNext(rdb *redis.Redis) (int64, bool, error) {
	raw, err := rdb.Get(redisx.KeyMatchLobbyBotNext)
	if err != nil {
		return 0, false, err
	}
	if raw == "" {
		return 0, false, nil
	}
	var rec pb.LobbyBotNextRecord
	if err := unmarshal(raw, &rec); err != nil {
		return 0, false, err
	}
	return rec.NextUnix, true, nil
}

func ClearLobbyKeys(rdb *redis.Redis) {
	_, _ = rdb.Del(redisx.KeyMatchLobbyRoom)
	_, _ = rdb.Del(redisx.KeyMatchLobbySince)
	_, _ = rdb.Del(redisx.KeyMatchLobbyBotNext)
}

// --- form lock ---

func MarshalLockToken(token string) (string, error) {
	return marshal(&pb.FormLockRecord{Token: token})
}

func LockTokenFromRaw(raw string) (string, error) {
	if raw == "" {
		return "", errEmpty
	}
	var rec pb.FormLockRecord
	if err := unmarshal(raw, &rec); err != nil {
		return "", err
	}
	return rec.Token, nil
}

// --- push ---

func EnvelopeToStorage(env protocol.Envelope) *pb.StorageEnvelope {
	return &pb.StorageEnvelope{
		Cmd:  env.Cmd,
		Seq:  env.Seq,
		Code: env.Code,
		Msg:  env.Msg,
		Data: env.Data,
	}
}

func EnvelopeFromStorage(env *pb.StorageEnvelope) protocol.Envelope {
	if env == nil {
		return protocol.Envelope{}
	}
	return protocol.Envelope{
		Cmd:  env.Cmd,
		Seq:  env.Seq,
		Code: env.Code,
		Msg:  env.Msg,
		Data: env.Data,
	}
}

func MarshalPushMessage(playerID, gateway string, env protocol.Envelope) (string, error) {
	return marshal(&pb.PushMessage{
		PlayerId: playerID,
		Gateway:  gateway,
		Envelope: EnvelopeToStorage(env),
	})
}

func UnmarshalPushMessage(raw string) (playerID, gateway string, env protocol.Envelope, err error) {
	var msg pb.PushMessage
	if err = unmarshal(raw, &msg); err != nil {
		return
	}
	return msg.PlayerId, msg.Gateway, EnvelopeFromStorage(msg.Envelope), nil
}
