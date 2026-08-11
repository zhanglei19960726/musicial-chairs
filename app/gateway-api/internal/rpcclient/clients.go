package rpcclient

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/app/gateway-api/internal/config"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Clients struct {
	User  pb.UserClient
	Match pb.MatchClient
	Game  pb.GameClient
	rdb   *redis.Redis

	mu    sync.Mutex
	conns map[string]*grpc.ClientConn // advertise addr -> conn
}

func NewClients(c config.Config, rdb *redis.Redis) *Clients {
	return &Clients{
		User:  pb.NewUserClient(zrpc.MustNewClient(c.UserRpc).Conn()),
		Match: pb.NewMatchClient(zrpc.MustNewClient(c.MatchRpc).Conn()),
		Game:  pb.NewGameClient(zrpc.MustNewClient(c.GameRpc).Conn()),
		rdb:   rdb,
		conns: make(map[string]*grpc.ClientConn),
	}
}

func (c *Clients) Dispatch(ctx context.Context, service string, req *pb.DispatchJSONReq) (*pb.DispatchJSONResp, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	switch service {
	case "user":
		return c.User.DispatchJSON(ctx, req)
	case "match":
		return c.Match.DispatchJSON(ctx, req)
	case "game":
		return c.dispatchGame(ctx, req)
	default:
		return &pb.DispatchJSONResp{Cmd: req.Cmd, Seq: req.Seq, Code: 404, Msg: "unknown service"}, nil
	}
}

func (c *Clients) dispatchGame(ctx context.Context, req *pb.DispatchJSONReq) (*pb.DispatchJSONResp, error) {
	// room-affinity: GrabStool must hit the owning game instance
	if req.Cmd == pb.CMD_GRAB_STOOL_REQ && c.rdb != nil {
		if addr := c.resolveRoomAddr(req); addr != "" {
			cli, err := c.gameAt(addr)
			if err == nil {
				return cli.DispatchJSON(ctx, req)
			}
		}
	}
	return c.Game.DispatchJSON(ctx, req)
}

func (c *Clients) resolveRoomAddr(req *pb.DispatchJSONReq) string {
	var grab protocol.GrabStoolReq
	_ = json.Unmarshal(req.DataJson, &grab)
	roomID := grab.RoomID
	if roomID == "" && req.PlayerId != "" {
		roomID, _ = redisstore.GetPlayerRoom(c.rdb, req.PlayerId)
	}
	if roomID == "" {
		return ""
	}
	addr, err := redisstore.GetRoomNodeAddr(c.rdb, roomID)
	if err != nil {
		return ""
	}
	return addr
}

func (c *Clients) gameAt(addr string) (pb.GameClient, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if conn, ok := c.conns[addr]; ok {
		return pb.NewGameClient(conn), nil
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	c.conns[addr] = conn
	return pb.NewGameClient(conn), nil
}
