# HTTP / WebSocket API

> 返回 [README](../README.md) · 相关：[protocol](protocol.md) · [design](design.md) · [discovery](discovery.md)

H5 客户端通过 gateway-api 与后端通信。基础地址（默认）：`http://127.0.0.1:8890`  
WS：`ws://127.0.0.1:8890/ws?token=<token>`

**通信分层：**

- **HTTP**：登录、建角、**登出**等低频、需标准 REST 语义的操作。
- **WebSocket**：匹配、抢凳、房间推送等实时业务，统一走 CMD 信封协议。
- **HTTP `/api/v1/dispatch`**：可选的通用 CMD 转发入口，便于调试或非 WS 场景。

## HTTP

### `GET /healthz`

健康检查，用于部署探活。

### `POST /api/v1/login`

账号不存在则自动注册（演示用，生产环境应接入独立账号体系）。

**请求：**

```json
{ "username": "alice", "password": "123" }
```

**响应示例：**

```json
{
  "cmd": 20002,
  "code": 0,
  "msg": "ok",
  "data": {
    "token": "...",
    "player_id": "...",
    "has_character": false
  }
}
```

### `POST /api/v1/character`

创建或更新角色，需先登录。Header：`Authorization: Bearer <token>`

```json
{ "nickname": "爱丽丝", "avatar": "avatar1" }
```

### `POST /api/v1/logout`

登出并清理会话。Header：`Authorization: Bearer <token>`

服务端会依次：取消匹配队列、退出当前房间（若有）、删除 token 与网关路由键。

**响应：**

```json
{ "code": 0, "msg": "ok", "data": {} }
```

客户端应关闭 WebSocket 并清除本地 token。

### `POST /api/v1/dispatch`

通用 CMD 转发，body 为 [协议信封](protocol.md)；需登录时同样带 Bearer。

### 静态资源

| 路径 | 说明 |
|------|------|
| `GET /` | `web/index.html` |
| `GET /css/:file` | 样式 |
| `GET /js/:file` | 脚本 |

API 定义文件：[`app/gateway-api/gateway.api`](../app/gateway-api/gateway.api)。

## WebSocket

WS 是游戏主通道，匹配进度、房间事件、抢凳结果均通过 WS 推送。

**建连流程：**

1. 先 HTTP 登录拿到 `token`。
2. 连接 `/ws?token=...`；无效 token 在升级前返回 401。
3. 成功后服务端推送 `AUTH_OK (20218)`，表示鉴权通过、可收发业务 CMD。
4. 之后客户端发送 `START_MATCH`、`GRAB_STOOL`、`LEAVE_ROOM` 等请求，服务端推送 `ROOM_CREATED`、`ROOM_UPDATE`、`COUNTDOWN` 等事件。

**心跳保活（双层）：**

| 层 | 机制 | 周期 / 超时 |
|----|------|-------------|
| WebSocket 控制帧 | gateway `writePump` 发 Ping；浏览器自动回 Pong | Ping ~25s；无 Pong ~60s 断开 |
| 应用层 CMD | 客户端发 `HEARTBEAT_REQ (20901)`，网关本地回 `HEARTBEAT_RSP (20902)`，**不转发 RPC** | 客户端约 20s 一次；约 50s 无应答则关连并重连 |

任一入站消息或 Pong 都会：

1. 刷新读超时（`pongWait`）
2. 续期 Redis `mc:player:gw:{playerId}`（TTL **120s**），保证推送路由在连接存活期间有效

客户端在仍持有 token 时，WS 异常断开会自动重连；HTTP 登出会停止心跳并禁止重连。

**约定：** 密码登录只走 HTTP；WS 仅做 token 鉴权与业务 CMD，不在 WS 上传输明文密码。

## 鉴权与建连时序

下图展示从登录到 WS 就绪的完整过程：

```mermaid
sequenceDiagram
  participant H5
  participant GW as gateway_api
  participant User as user_rpc
  participant Redis

  H5->>GW: POST /api/v1/login
  GW->>User: DispatchJSON LOGIN_REQ
  User->>Redis: Set account/token
  User-->>H5: token player_id has_character

  opt has_character为false
    H5->>GW: POST /api/v1/character Bearer
    GW->>User: CREATE_CHAR_REQ
    User-->>H5: nickname avatar
  end

  H5->>GW: WS upgrade /ws?token=
  GW->>Redis: Get mc:token:xxx
  alt token有效
    GW->>Redis: Set mc:player:gw
    GW-->>H5: AUTH_OK 20218
  else 无效
    GW-->>H5: HTTP 401
  end
```

### 登出时序

```mermaid
sequenceDiagram
  participant H5
  participant GW as gateway_api
  participant Match as match_rpc
  participant Game as game_rpc
  participant Redis

  H5->>GW: POST /api/v1/logout Bearer
  GW->>Match: CANCEL_MATCH_REQ
  Match->>Redis: LREM queue / ZREM wait
  GW->>Redis: GET player:room
  opt 在房间内
    GW->>Game: LEAVE_ROOM_REQ
    Game->>Redis: DEL room:node / player:room / lobby:*
  end
  GW->>Redis: DEL token / player:gw
  GW-->>H5: code=0
  H5->>H5: 关闭WS_清除localStorage
```

**说明：**

- 登录成功后，user-rpc 在 Redis 写入 `mc:token:{token}` → `playerId` 映射，供 gateway WS 鉴权使用。
- WS 建连成功后，gateway 写入 `mc:player:gw:{playerId}` → 本网关地址，供 game/match 下行推送时路由到正确的网关实例。
- 若 `has_character` 为 false，需先调用 `/api/v1/character` 建角，否则部分业务可能受限。

## 端到端顺序

一次完整对局的客户端调用顺序如下：

```text
login → (可选) character → WS 建连 → START_MATCH
  → ROOM_CREATED → (ROOM_UPDATE 机器人逐个加入)
  → COUNTDOWN / ROUND_START
  → GRAB_STOOL → STOOL_TAKEN / ROUND_RESULT → GAME_OVER
  → 回大厅；任意时刻可 LEAVE_ROOM 或 POST /logout
```

- 前半段（login → START_MATCH）由客户端主动发起；`MATCH_UPDATE` 在排队阶段异步推送。
- 进入房间大厅后，以 `ROOM_UPDATE` 反映人数变化；满员后由 `COUNTDOWN` 开局。
- 后半段主要由服务端推送驱动；Grabbing 阶段客户端点击「开抢」发送 `GRAB_STOOL`（`stool_id` 可空，服务端随机分配凳子）。

匹配 / 房间状态机与分阶段时序见 [design.md](design.md)（分册：[sequences](design/sequences.md) · [match](design/match.md) · [room](design/room.md)）。  
各模块存储设计见对应文档的「存储设计」章节。  
字段定义见 [protocol.md](protocol.md)。

## 存储设计

网关与推送相关 Redis 数据为 **protobuf**；用户域见 [sequences.md#存储设计用户域](design/sequences.md#存储设计用户域)，排行榜见 [room.md#存储设计](design/room.md#存储设计)。

定义：[`storage.proto`](../rpc/proto/storage.proto) · 封装：[`redisstore`](../pkg/redisstore/store.go)  
实现：[`hub.go`](../app/gateway-api/internal/ws/hub.go)、[`push.go`](../pkg/push/push.go)

### `mc:player:gw:{playerId}` → `PlayerGWRecord`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `gateway_id` | string | 如 `gw-1`，对应 gateway yaml |

| 属性 | 说明 |
|------|------|
| **Redis 类型** | String（pb bytes） |
| **TTL** | 120 秒；心跳 / 任意入站消息续期 |

| 操作 | 场景 |
|------|------|
| `SETEX` | WebSocket 连接成功 |
| 续期 | `HEARTBEAT_REQ`、业务 CMD |
| `DEL` | WS 断开、HTTP 登出 |

### Pub/Sub Channel

| Channel | Redis 类型 | 持久化 | 说明 |
|---------|------------|--------|------|
| `mc:push` | Pub/Sub | 否 | 未命中 `player:gw` 时的兜底广播 |
| `mc:push:gw:{GatewayID}` | Pub/Sub | 否 | 定向到指定 gateway 实例 |

#### 消息体 `PushMessage`（protobuf）

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `player_id` | string | 目标玩家 |
| `gateway` | string | 可选；非空时仅该 GW 投递 |
| `envelope` | `StorageEnvelope` | 见下 |

#### `StorageEnvelope`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `cmd` | int32 | CMD 命令字 |
| `seq` | int64 | 序号 |
| `code` | int32 | 0=成功 |
| `msg` | string | |
| `data` | bytes | 业务载荷（多为 JSON bytes，与 WS 信封 `data` 一致） |

gateway 订阅后反序列化 `PushMessage`，再把 envelope 转成 JSON `protocol.Envelope` 下发客户端。

### `GET /api/v1/leaderboard`（HTTP 响应仍为 JSON）

| Redis 操作 | 说明 |
|------------|------|
| `ZREVRANGE mc:rank:{type} ... WITHSCORES` | Top N（member/score 非 pb） |
| `ZREVRANK` / `ZSCORE` | 当前玩家名次与分数 |
| `GET mc:player:{id}` | 反序列化 `CharacterRecord` 补全昵称、头像 |

#### 响应 `rank.Board`（JSON）

| 字段 | JSON 类型 | 说明 |
|------|-----------|------|
| `type` | string | `grabs` \| `wins` |
| `entries` | array | `Entry[]` |
| `my_rank` | number（`int`） | 可选 |
| `my_score` | number（`int64`） | 可选 |

#### `Entry`

| 字段 | JSON 类型 | 说明 |
|------|-----------|------|
| `rank` | number（`int`） | 1 起 |
| `player_id` | string | |
| `nickname` | string | |
| `avatar` | string | |
| `score` | number（`int64`） | 与 ZSet score 一致 |
