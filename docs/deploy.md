# 部署、运维与 FAQ

> 返回 [README](../README.md) · 相关：[discovery](discovery.md) · [architecture](architecture.md) · [design](design.md)

## 中间件

```bash
docker compose -f deploy/docker-compose.yaml up -d
docker exec mc-etcd etcdctl endpoint health
docker exec mc-redis redis-cli ping
```

## 启动业务（仓库根目录）

```bash
./scripts/run-all.sh
# 日志：.run/*.log ，PID：.run/*.pid
# 浏览器：http://localhost:8890
```

手动：

```bash
go run ./app/user-rpc  -f app/user-rpc/etc/user.yaml &
go run ./app/game-rpc  -f app/game-rpc/etc/game.yaml &
go run ./app/match-rpc -f app/match-rpc/etc/match.yaml &
sleep 2
go run ./app/gateway-api -f app/gateway-api/etc/gateway.yaml
```

直连模式见 [discovery.md](discovery.md)。

## 停止

```bash
kill $(cat .run/*.pid) 2>/dev/null
# 或
lsof -iTCP:8890,9001,9002,9003 -sTCP:LISTEN
```

## 冒烟

```bash
curl -s http://127.0.0.1:8890/healthz
curl -s -X POST http://127.0.0.1:8890/api/v1/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"alice","password":"123"}'
```

## Redis Key

完整数据模型见各模块 **[存储设计](design.md#存储总览)**。  
Protobuf：[`rpc/proto/storage.proto`](../rpc/proto/storage.proto)；常量：[`pkg/redisx/redisx.go`](../pkg/redisx/redisx.go)。

| Key | Protobuf / 说明 |
|-----|-----------------|
| `mc:account:{username}` | `AccountRecord` |
| `mc:token:{token}` | `TokenRecord` |
| `mc:player:{playerId}` | `CharacterRecord` |
| `mc:match:queue` | List of `PlayerInfoRecord` |
| `mc:match:wait` | ZSet；**有效排队人数**以此为准 |
| `mc:match:form_lock` | `FormLockRecord` |
| `mc:match:lobby:room` / `since` / `bot:next` | `LobbyRoomRecord` / `LobbySinceRecord` / `LobbyBotNextRecord` |
| `mc:room:node:{roomId}` | `RoomNodeRecord`（终局后删除） |
| `mc:player:room:{playerId}` | `PlayerRoomRecord`（终局后删除） |
| `mc:player:gw:{playerId}` | `PlayerGWRecord` |
| `mc:push` / `mc:push:gw:{id}` | Pub/Sub：`PushMessage` |
| `mc:rank:grabs` / `mc:rank:wins` | ZSet 排行榜 |

清空演示数据：`docker exec mc-redis redis-cli FLUSHDB`

## 横向扩展

| 组件 | 方式 |
|------|------|
| gateway-api | 多实例 + LB；WS 建议粘滞；独立 `GatewayID` |
| user / match | etcd 多实例，无状态 |
| game | etcd 多实例 + `AdvertiseAddr` 房间亲和 |
| 推送 | Redis Pub/Sub → 持有连接的 gateway |

## 重新生成代码（可选）

```bash
# pb
export PATH="$(go env GOPATH)/bin:$PATH"
protoc --proto_path=rpc/proto \
  --go_out=rpc/pb --go_opt=paths=source_relative \
  --go-grpc_out=rpc/pb --go-grpc_opt=paths=source_relative \
  rpc/proto/cmd.proto rpc/proto/dispatch.proto rpc/proto/storage.proto

# gateway 骨架（勿覆盖已改 logic）
cd app/gateway-api && goctl api go -api gateway.api -dir . -style goZero
```

## FAQ

**1. 8888 端口占用**  
默认网关为 **8890**。确认使用 `app/gateway-api/etc/gateway.yaml`。

**2. gateway 连不上下游**  
先起 RPC 再起网关；检查 etcd `:2379`；或改用 `*-direct.yaml`。

**3. 登录 JSON 异常**  
确认 Redis 已启动。go-zero `Get` 缺 key 时返回空串而非 `redis.Nil`。

**4. 匹配卡住 / 不进房**  
需已建角色；**四个 RPC + gateway 均需运行**（尤其 `game-rpc`，etcd 中应有 `game.rpc`）；重复点匹配返回 `already matching`；单人需先等 `bot_fill_after_sec` 再每隔 `bot_join_interval_sec` 来一个 bot；多人同时入队应由一次凑房连开多房（见 [match.md](design/match.md#示例5-人同时匹配room_size4)）；看 match 日志。

**5. 能进房不能抢凳**  
是否已 `ROUND_START`；`AdvertiseAddr` 是否可达；查 `mc:room:node:*`。

**6. 改配置不生效**  
只影响新局；改 `configs/deploy/game.yaml`，日志应有 `config updated`。

**7. import / 路径找不到**  
确认在仓库根执行，且使用 `app/...`、`pkg/...`、`rpc/pb` 新路径。见 [architecture.md](architecture.md)。
