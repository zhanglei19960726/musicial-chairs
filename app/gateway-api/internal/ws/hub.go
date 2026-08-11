package ws

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"musical-chairs/app/gateway-api/internal/config"
	"musical-chairs/app/gateway-api/internal/rpcclient"
	ccmd "musical-chairs/pkg/cmd"
	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/pkg/redisx"
	"musical-chairs/rpc/pb"

	"github.com/gorilla/websocket"
	goredis "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

const (
	// writeWait: 单次写超时
	writeWait = 10 * time.Second
	// pingPeriod: 服务端 WebSocket Ping 间隔（须 < pongWait）
	pingPeriod = 25 * time.Second
	// pongWait: 未收到 Pong / 业务心跳则断开
	pongWait = 60 * time.Second
	// playerGWTTL: mc:player:gw 存活时间；心跳会续期
	playerGWTTL = 120
)

var upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

type Hub struct {
	mu      sync.RWMutex
	conns   map[string]*Conn
	rdb     *redis.Redis
	sub     *goredis.Client
	clients *rpcclient.Clients
	routes  []config.CmdRoute
	gwID    string
	cancel  context.CancelFunc
}

type Conn struct {
	PlayerID string
	ws       *websocket.Conn
	send     chan []byte
	hub      *Hub
}

func NewHub(rdb *redis.Redis, sub *goredis.Client, clients *rpcclient.Clients, routes []config.CmdRoute, gwID string) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	h := &Hub{
		conns:   make(map[string]*Conn),
		rdb:     rdb,
		sub:     sub,
		clients: clients,
		routes:  routes,
		gwID:    gwID,
		cancel:  cancel,
	}
	go h.subscribe(ctx)
	return h
}

func (h *Hub) subscribe(ctx context.Context) {
	pubsub := h.sub.Subscribe(ctx, redisx.GWChannel(h.gwID), redisx.KeyPushChannel)
	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			_ = pubsub.Close()
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			playerID, gateway, env, err := redisstore.UnmarshalPushMessage(msg.Payload)
			if err != nil {
				continue
			}
			if gateway != "" && gateway != h.gwID {
				continue
			}
			h.SendTo(playerID, env)
		}
	}
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Error(w, "token required", http.StatusUnauthorized)
		return
	}
	pid, err := redisstore.GetTokenPlayerID(h.rdb, token)
	if err != nil || pid == "" {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &Conn{
		PlayerID: pid,
		ws:       conn,
		send:     make(chan []byte, 64),
		hub:      h,
	}
	h.mu.Lock()
	if old, ok := h.conns[pid]; ok {
		_ = old.ws.Close()
	}
	h.conns[pid] = c
	h.mu.Unlock()
	c.touchPlayerGW()

	authRaw, _ := json.Marshal(protocol.AuthOKData{PlayerID: pid})
	c.writeEnvelope(protocol.Envelope{Cmd: ccmd.AuthOK, Code: 0, Msg: "ok", Data: authRaw})

	go c.writePump()
	c.readPump()
}

func (h *Hub) SendTo(playerID string, env protocol.Envelope) {
	h.mu.RLock()
	c, ok := h.conns[playerID]
	h.mu.RUnlock()
	if !ok {
		return
	}
	raw, _ := json.Marshal(env)
	select {
	case c.send <- raw:
	default:
	}
}

func (h *Hub) routeService(cmd int32) string {
	for _, r := range h.routes {
		if cmd >= r.Min && cmd <= r.Max {
			return r.Service
		}
	}
	return ccmd.ServiceFor(cmd)
}

func (c *Conn) touchPlayerGW() {
	_ = redisstore.SetPlayerGW(c.hub.rdb, c.PlayerID, c.hub.gwID, playerGWTTL)
}

func (c *Conn) touchAlive() {
	_ = c.ws.SetReadDeadline(time.Now().Add(pongWait))
	c.touchPlayerGW()
}

func (c *Conn) cancelMatchQueue() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = c.hub.clients.Dispatch(ctx, "match", &pb.DispatchJSONReq{
		Cmd:      pb.CMD_CANCEL_MATCH_REQ,
		PlayerId: c.PlayerID,
	})
}

func (c *Conn) writeEnvelope(env protocol.Envelope) {
	raw, _ := json.Marshal(env)
	select {
	case c.send <- raw:
	default:
	}
}

func (c *Conn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.ws.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.ws.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.ws.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Conn) readPump() {
	defer func() {
		c.hub.mu.Lock()
		if cur, ok := c.hub.conns[c.PlayerID]; ok && cur == c {
			delete(c.hub.conns, c.PlayerID)
		}
		c.hub.mu.Unlock()
		_ = redisstore.DelPlayerGW(c.hub.rdb, c.PlayerID)
		c.cancelMatchQueue()
		_ = c.ws.Close()
	}()
	c.ws.SetReadLimit(1 << 20)
	c.touchAlive()
	c.ws.SetPongHandler(func(string) error {
		c.touchAlive()
		return nil
	})
	for {
		_, data, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		c.touchAlive()

		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}

		// 应用层心跳：网关本地应答，不转发 RPC
		if env.Cmd == ccmd.HeartbeatReq {
			c.writeEnvelope(protocol.Envelope{
				Cmd:  ccmd.HeartbeatRsp,
				Seq:  env.Seq,
				Code: 0,
				Msg:  "ok",
			})
			continue
		}

		svcName := c.hub.routeService(env.Cmd)
		if svcName == "" || svcName == "gateway" {
			c.writeEnvelope(protocol.Envelope{Cmd: env.Cmd, Seq: env.Seq, Code: 404, Msg: "unknown cmd"})
			continue
		}
		rsp, err := c.hub.clients.Dispatch(context.Background(), svcName, &pb.DispatchJSONReq{
			Cmd: pb.CMD(env.Cmd), Seq: env.Seq, DataJson: env.Data, PlayerId: c.PlayerID,
		})
		if err != nil {
			log.Printf("[ws] dispatch err: %v", err)
			c.writeEnvelope(protocol.Envelope{Cmd: env.Cmd, Seq: env.Seq, Code: 500, Msg: err.Error()})
			continue
		}
		c.writeEnvelope(protocol.Envelope{
			Cmd: int32(rsp.Cmd), Seq: rsp.Seq, Code: rsp.Code, Msg: rsp.Msg, Data: rsp.DataJson,
		})
	}
}
