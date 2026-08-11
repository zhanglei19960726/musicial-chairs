package logic

import (
	"fmt"
	"strings"
	"time"

	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/app/game-rpc/internal/svc"

	"github.com/google/uuid"
)

type GameLogic struct {
	svc *svc.ServiceContext
}

func NewGameLogic(s *svc.ServiceContext) *GameLogic {
	return &GameLogic{svc: s}
}

func (l *GameLogic) DispatchRoom(req protocol.CreateRoomReq) (any, error) {
	switch req.Action {
	case "lobby":
		if len(req.Players) == 0 {
			return nil, fmt.Errorf("player required")
		}
		return l.CreateLobby(req.Players[0], req.Config)
	case "join":
		if len(req.Players) == 0 || req.RoomID == "" {
			return nil, fmt.Errorf("room_id and player required")
		}
		return l.JoinRoom(req.RoomID, req.Players[0])
	case "fill_bots":
		if req.RoomID == "" {
			return nil, fmt.Errorf("room_id required")
		}
		return l.FillBots(req.RoomID, req.Players)
	case "state":
		if req.RoomID == "" {
			return nil, fmt.Errorf("room_id required")
		}
		return l.LobbyState(req.RoomID)
	case "find_lobby":
		return l.FindWaitingLobby()
	default:
		return l.CreateRoom(req)
	}
}

func (l *GameLogic) bindRoom(roomID string, players []protocol.PlayerInfo) {
	_ = redisstore.SetRoomNode(l.svc.Redis, roomID, l.svc.AdvertiseAddr, l.svc.NodeID, 7200)
	for _, p := range players {
		if p.IsBot {
			continue
		}
		_ = redisstore.SetPlayerRoom(l.svc.Redis, p.PlayerID, roomID, 7200)
	}
}

func (l *GameLogic) playerInOtherRoom(playerID, roomID string) (string, error) {
	if playerID == "" {
		return "", nil
	}
	cur, _ := redisstore.GetPlayerRoom(l.svc.Redis, playerID)
	if cur == "" || cur == roomID {
		return "", nil
	}
	return cur, fmt.Errorf("already in room")
}

func (l *GameLogic) unbindPlayer(playerID string) {
	_ = redisstore.DelPlayerRoom(l.svc.Redis, playerID)
}

func (l *GameLogic) clearLobbyKey(roomID string) {
	cur, _ := redisstore.GetLobbyRoom(l.svc.Redis)
	if cur == roomID {
		redisstore.ClearLobbyKeys(l.svc.Redis)
	}
}

func (l *GameLogic) normalizeCfg(cfg protocol.RoomConfig) protocol.RoomConfig {
	if cfg.RoomSize == 0 {
		gc := l.svc.GameConf.Get()
		cfg = protocol.RoomConfig{
			RoomSize:          gc.RoomSize,
			RoundCountdownSec: gc.RoundCountdownSec,
			GrabWindowSec:     gc.GrabWindowSec,
			BotGrabDelayMs:    gc.BotGrabDelayMs,
		}
	}
	return cfg
}

func (l *GameLogic) CreateLobby(player protocol.PlayerInfo, cfg protocol.RoomConfig) (*protocol.RoomUpdateData, error) {
	cfg = l.normalizeCfg(cfg)
	if cur, _ := redisstore.GetPlayerRoom(l.svc.Redis, player.PlayerID); cur != "" {
		if data, err := l.LobbyState(cur); err == nil {
			return data, nil
		}
		l.unbindPlayer(player.PlayerID)
	}
	roomID := uuid.NewString()
	l.svc.Rooms.CreateLobby(roomID, []protocol.PlayerInfo{player}, cfg)
	l.bindRoom(roomID, []protocol.PlayerInfo{player})
	_ = redisstore.SetLobbyRoom(l.svc.Redis, roomID, 7200)
	_ = redisstore.SetLobbySince(l.svc.Redis, time.Now().Unix(), 7200)
	r := l.svc.Rooms.Get(roomID)
	if r == nil {
		return nil, fmt.Errorf("create lobby failed")
	}
	data := r.LobbySnapshot()
	if data.Current >= data.Target {
		l.clearLobbyKey(roomID)
	}
	return &data, nil
}

func (l *GameLogic) JoinRoom(roomID string, player protocol.PlayerInfo) (*protocol.RoomUpdateData, error) {
	if _, err := l.playerInOtherRoom(player.PlayerID, roomID); err != nil {
		return nil, err
	}
	r := l.svc.Rooms.Get(roomID)
	if r == nil {
		return nil, fmt.Errorf("room not found")
	}
	if err := r.Join(player); err != nil {
		if strings.Contains(err.Error(), "already in room") {
			data := r.LobbySnapshot()
			return &data, nil
		}
		return nil, err
	}
	l.bindRoom(roomID, []protocol.PlayerInfo{player})
	data := r.LobbySnapshot()
	if data.Current >= data.Target {
		l.clearLobbyKey(roomID)
	}
	return &data, nil
}

func (l *GameLogic) FillBots(roomID string, bots []protocol.PlayerInfo) (*protocol.RoomUpdateData, error) {
	r := l.svc.Rooms.Get(roomID)
	if r == nil {
		return nil, fmt.Errorf("room not found")
	}
	if err := r.AddBots(bots); err != nil {
		return nil, err
	}
	l.bindRoom(roomID, bots)
	data := r.LobbySnapshot()
	if data.Current >= data.Target {
		l.clearLobbyKey(roomID)
	}
	return &data, nil
}

func (l *GameLogic) ensureLobbyKey(roomID string) {
	cur, _ := redisstore.GetLobbyRoom(l.svc.Redis)
	if cur != "" {
		return
	}
	_ = redisstore.SetLobbyRoom(l.svc.Redis, roomID, 7200)
	since, ok, _ := redisstore.GetLobbySince(l.svc.Redis)
	if !ok {
		_ = redisstore.SetLobbySince(l.svc.Redis, time.Now().Unix(), 7200)
	} else if since == 0 {
		_ = redisstore.SetLobbySince(l.svc.Redis, time.Now().Unix(), 7200)
	}
}

func (l *GameLogic) LobbyState(roomID string) (*protocol.RoomUpdateData, error) {
	r := l.svc.Rooms.Get(roomID)
	if r == nil {
		return nil, fmt.Errorf("room not found")
	}
	data := r.LobbySnapshot()
	if data.Current < data.Target {
		l.ensureLobbyKey(roomID)
	}
	return &data, nil
}

func (l *GameLogic) FindWaitingLobby() (*protocol.RoomUpdateData, error) {
	roomID := l.svc.Rooms.FindOpenLobby()
	if roomID == "" {
		return nil, nil
	}
	return l.LobbyState(roomID)
}

func (l *GameLogic) CreateRoom(req protocol.CreateRoomReq) (*protocol.RoomCreatedData, error) {
	if len(req.Players) == 0 {
		return nil, fmt.Errorf("need at least 1 player")
	}
	for _, p := range req.Players {
		if p.IsBot {
			continue
		}
		if _, err := l.playerInOtherRoom(p.PlayerID, ""); err != nil {
			return nil, err
		}
	}
	cfg := l.normalizeCfg(req.Config)
	roomID := uuid.NewString()
	skipCountdown := !hasBot(req.Players)
	l.svc.Rooms.CreateAndStart(roomID, req.Players, cfg, skipCountdown)
	l.bindRoom(roomID, req.Players)
	l.clearLobbyKey(roomID)
	return &protocol.RoomCreatedData{
		RoomID:  roomID,
		Players: req.Players,
		Stools:  len(req.Players) - 1,
	}, nil
}

func hasBot(players []protocol.PlayerInfo) bool {
	for _, p := range players {
		if p.IsBot {
			return true
		}
	}
	return false
}

func (l *GameLogic) purgeRoomRedis(roomID string) {
	l.clearLobbyKey(roomID)
	_ = redisstore.DelRoomNode(l.svc.Redis, roomID)
}

func (l *GameLogic) LeaveRoom(playerID string, req protocol.LeaveRoomReq) error {
	roomID := req.RoomID
	if roomID == "" {
		var err error
		roomID, err = redisstore.GetPlayerRoom(l.svc.Redis, playerID)
		if err != nil || roomID == "" {
			return fmt.Errorf("not in room")
		}
	}
	r := l.svc.Rooms.Get(roomID)
	if r == nil {
		l.unbindPlayer(playerID)
		l.purgeRoomRedis(roomID)
		return nil
	}
	destroyed := r.Leave(playerID)
	l.unbindPlayer(playerID)
	if destroyed {
		l.svc.Rooms.Destroy(roomID, r.RealPlayerIDs())
	}
	return nil
}

func (l *GameLogic) GrabStool(playerID string, req protocol.GrabStoolReq) (*protocol.GrabStoolRsp, error) {
	if req.RoomID == "" {
		if roomID, err := redisstore.GetPlayerRoom(l.svc.Redis, playerID); err == nil {
			req.RoomID = roomID
		}
	}
	r := l.svc.Rooms.Get(req.RoomID)
	if r == nil {
		return &protocol.GrabStoolRsp{OK: false, Reason: "room_not_found"}, nil
	}
	ok, reason := r.Grab(playerID, req.StoolID)
	return &protocol.GrabStoolRsp{OK: ok, StoolID: req.StoolID, Reason: reason}, nil
}
