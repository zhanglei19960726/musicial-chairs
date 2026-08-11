package svc

import (
	"context"
	"encoding/json"
	"log"

	"musical-chairs/pkg/configwatch"
	"musical-chairs/pkg/gameconf"
	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/push"
	"musical-chairs/pkg/redisx"
	"musical-chairs/app/match-rpc/internal/config"
	"musical-chairs/app/match-rpc/internal/matcher"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Config   config.Config
	Redis    *redis.Redis
	GameConf *gameconf.Store
	Push     *push.Publisher
	Matcher  *matcher.Matcher
	GameCli  pb.GameClient
}

type gameCaller struct {
	cli pb.GameClient
}

func (g *gameCaller) dispatchRoom(req protocol.CreateRoomReq) ([]byte, error) {
	raw, _ := json.Marshal(req)
	rsp, err := g.cli.DispatchJSON(context.Background(), &pb.DispatchJSONReq{
		Cmd: pb.CMD_CREATE_ROOM_REQ, DataJson: raw,
	})
	if err != nil {
		return nil, err
	}
	if rsp.Code != 0 {
		return nil, &rpcError{msg: rsp.Msg}
	}
	return rsp.DataJson, nil
}

func (g *gameCaller) CreateRoom(req protocol.CreateRoomReq) (*protocol.RoomCreatedData, error) {
	raw, err := g.dispatchRoom(req)
	if err != nil {
		return nil, err
	}
	var out protocol.RoomCreatedData
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (g *gameCaller) CreateLobby(player protocol.PlayerInfo, cfg protocol.RoomConfig) (*protocol.RoomUpdateData, error) {
	raw, err := g.dispatchRoom(protocol.CreateRoomReq{
		Action: "lobby", Players: []protocol.PlayerInfo{player}, Config: cfg,
	})
	if err != nil {
		return nil, err
	}
	var out protocol.RoomUpdateData
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (g *gameCaller) JoinRoom(roomID string, player protocol.PlayerInfo) (*protocol.RoomUpdateData, error) {
	raw, err := g.dispatchRoom(protocol.CreateRoomReq{
		Action: "join", RoomID: roomID, Players: []protocol.PlayerInfo{player},
	})
	if err != nil {
		return nil, err
	}
	var out protocol.RoomUpdateData
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (g *gameCaller) FillBots(roomID string, bots []protocol.PlayerInfo) (*protocol.RoomUpdateData, error) {
	raw, err := g.dispatchRoom(protocol.CreateRoomReq{
		Action: "fill_bots", RoomID: roomID, Players: bots,
	})
	if err != nil {
		return nil, err
	}
	var out protocol.RoomUpdateData
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (g *gameCaller) LobbyState(roomID string) (*protocol.RoomUpdateData, error) {
	raw, err := g.dispatchRoom(protocol.CreateRoomReq{Action: "state", RoomID: roomID})
	if err != nil {
		return nil, err
	}
	var out protocol.RoomUpdateData
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (g *gameCaller) FindWaitingLobby() (*protocol.RoomUpdateData, error) {
	raw, err := g.dispatchRoom(protocol.CreateRoomReq{Action: "find_lobby"})
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var out protocol.RoomUpdateData
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.RoomID == "" {
		return nil, nil
	}
	return &out, nil
}

type rpcError struct{ msg string }

func (e *rpcError) Error() string { return e.msg }

func NewServiceContext(c config.Config) *ServiceContext {
	rdb := redisx.MustNew(c.DataRedis)
	store := gameconf.NewStore()
	dir := c.ConfigDir
	if dir == "" {
		dir = "configs/deploy"
	}
	w, err := configwatch.New(dir, func(name string, data []byte) {
		if err := store.ApplyYAML(data); err != nil {
			log.Printf("[match] apply config %s: %v", name, err)
			return
		}
		log.Printf("[match] config updated: %+v", store.Get())
	})
	ctx, cancel := context.WithCancel(context.Background())
	_ = cancel
	if err != nil {
		log.Printf("[match] configwatch: %v", err)
	} else {
		_ = w.LoadAll()
		go w.Run(ctx.Done())
	}

	cli := zrpc.MustNewClient(c.GameRpc)
	gameCli := pb.NewGameClient(cli.Conn())
	pub := push.NewPublisher(rdb)
	m := matcher.New(rdb, store, pub, &gameCaller{cli: gameCli})

	return &ServiceContext{
		Config:   c,
		Redis:    rdb,
		GameConf: store,
		Push:     pub,
		Matcher:  m,
		GameCli:  gameCli,
	}
}
