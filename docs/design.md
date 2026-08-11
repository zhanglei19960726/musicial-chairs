# 设计总览

> 返回 [README](../README.md) · 相关：[config](config.md) · [protocol](protocol.md) · [api](api.md)

抢凳子是一款多人在线小游戏：每轮在存活玩家中布置「人数 - 1」把凳子，倒计时结束后大家同时抢座，没抢到的人淘汰，直到只剩一名获胜者。

## 文档索引

各模块设计文档均包含**行为设计**与**存储设计**（Redis 类型、**protobuf 消息**、内存结构）：

| 文档 | 内容 | 存储设计 |
|------|------|----------|
| [design/sequences.md](design/sequences.md) | 分阶段端到端时序（登录 → 对局） | 用户域、网关路由 |
| [design/match.md](design/match.md) | 匹配状态机、凑房（连开多房 / scheduleForm）、补机器人 | 队列、wait、lobby、锁 |
| [design/room.md](design/room.md) | 房间状态机、抢凳、退出与登出 | 亲和、内存 Actor、排行榜 |
| [design/concurrency.md](design/concurrency.md) | 房间亲和与 Actor 并发 | 跨实例 Key 与锁 |
| [api.md](api.md) | HTTP / WS 接口与鉴权 | 推送 Pub/Sub、读榜 API |

## 存储总览

本项目**不接关系型数据库**。持久化与会话落在 **Redis**；对局 phase / stools / alive 在 **game 内存**（Room Actor）。

Key 常量：[`pkg/redisx/redisx.go`](../pkg/redisx/redisx.go)  
Protobuf 定义：[`rpc/proto/storage.proto`](../rpc/proto/storage.proto)（读写封装 [`pkg/redisstore`](../pkg/redisstore/store.go)）  
连接字段名：各服务 yaml 使用 **`DataRedis`**。

### Redis 数据类型速查

| Redis 类型 | 本项目用途 | Value 编码 |
|------------|------------|------------|
| **String** | 账号、token、角色、房间亲和、网关路由、lobby 指针 | **protobuf**（`storage.proto` 消息） |
| **List** | 匹配 FIFO 队列 `mc:match:queue` | 每条为 `PlayerInfoRecord` protobuf |
| **ZSet** | 匹配 wait（score=入队时间）、排行榜（score=次数） | member=`player_id` 字符串，score=`int64` |
| **Pub/Sub** | 下行推送（不持久化） | `PushMessage` protobuf |

HTTP/WS 业务协议仍为 JSON（[`pkg/protocol`](../pkg/protocol/protocol.go)）；仅 **Redis 持久化**使用 protobuf。

### Key → Protobuf

| Key | 消息 |
|-----|------|
| `mc:account:*` | `AccountRecord` |
| `mc:token:*` | `TokenRecord` |
| `mc:player:*` | `CharacterRecord` |
| `mc:match:queue` 元素 | `PlayerInfoRecord` |
| `mc:match:form_lock` | `FormLockRecord` |
| `mc:match:lobby:room` | `LobbyRoomRecord` |
| `mc:match:lobby:since` | `LobbySinceRecord` |
| `mc:match:lobby:bot:next` | `LobbyBotNextRecord` |
| `mc:room:node:*` | `RoomNodeRecord` |
| `mc:player:room:*` | `PlayerRoomRecord` |
| `mc:player:gw:*` | `PlayerGWRecord` |
| Pub/Sub `mc:push*` | `PushMessage` |
| `mc:match:wait` / `mc:rank:*` | ZSet（member/score，非 pb） |

完整字段见 [database.md](database.md)。

### 功能 → Key → 配置

| 功能 | 主服务 | Redis Key | 热更新配置 |
|------|--------|-----------|------------|
| 登录 / 注册 | user | `mc:account:{username}` | — |
| 会话 | user / gateway | `mc:token:{token}` | — |
| 建角 | user | `mc:player:{playerId}` | — |
| WS 路由 | gateway | `mc:player:gw:{playerId}` | `GatewayID` |
| 匹配入队 | match | `mc:match:queue`、`mc:match:wait` | `room_size` |
| 凑房锁 | match | `mc:match:form_lock` | — |
| 房间大厅 | match / game | `mc:match:lobby:*` | `fill_bots`、`bot_fill_*` |
| 房间亲和 | game | `mc:room:node:{roomId}` | `AdvertiseAddr` |
| 玩家所在房 | game | `mc:player:room:{playerId}` | — |
| 推送 | 全服务 | `mc:push`、`mc:push:gw:{id}` | — |
| 排行榜 | game | `mc:rank:grabs`、`mc:rank:wins` | — |
| 对局状态 | game 内存 | （不落 Redis） | `round_countdown_sec` 等 |

配置字段行为见 [config.md](config.md)。

### 服务写所有权

| Key 域 | 主写 | 常见读方 |
|--------|------|----------|
| account / player / token | user-rpc | gateway、match、rank |
| queue / wait / form_lock | match-rpc | match-rpc |
| lobby:* | game / match | match、game |
| room:node / player:room | game-rpc | gateway、game |
| player:gw | gateway | push |
| rank:* | game-rpc | gateway（HTTP 读榜） |

## 体验阶段

1. **大厅与匹配**：登录、建角后「开始匹配」；入队或进入房间大厅，凑满 / 逐个补 bot 后开局。
2. **房间内对局**：按轮次「倒计时 → 抢凳 → 结算」，每轮淘汰未入座玩家。
3. **终局与返回**：推送 `GAME_OVER`，回到大厅可再匹配；也可 `LEAVE_ROOM` / HTTP 登出。

## 核心规则

| 规则 | 配置 / 数据 |
|------|-------------|
| 开房人数 | `room_size`（[config](config.md)） |
| 凳子数 | 当前存活人数 − 1（不进配置） |
| 抢凳判定 | 服务端先到先得；见 [room](design/room.md#抢凳时序) |
| 补机器人 | `fill_bots` + `bot_fill_after_sec` + `bot_join_interval_sec` |
| 房间路由 | Redis `mc:room:node:{roomId}`；见 [room 存储设计](design/room.md#存储设计) |

## 全局流程（玩家视角）

登录 / 建角走 **HTTP**；匹配与对局走 **WebSocket + CMD**。

```mermaid
flowchart TD
  start([打开H5]) --> login[HTTP登录]
  login --> hasChar{已有角色?}
  hasChar -->|否| createChar[HTTP创建角色]
  hasChar -->|是| ws
  createChar --> ws[WS建连带token]
  ws --> lobby[大厅Lobby]
  lobby --> match[开始匹配]
  match --> waiting[匹配队列/等待凑房]
  waiting -->|取消| lobby
  waiting -->|ROOM_CREATED| roomLobby[房间大厅等待]
  roomLobby -->|ROOM_UPDATE| roomLobby
  roomLobby -->|满员| room[对局开始]
  roomLobby -->|LEAVE_ROOM| lobby
  room --> countdown[倒计时]
  countdown --> grab[抢凳]
  grab --> settle[本轮结算]
  settle -->|存活大于1| countdown
  settle -->|仅剩1人| over[GAME_OVER]
  over --> lobby
  lobby --> logout[HTTP登出]
  match --> logout
  roomLobby --> logout
  logout --> start
```

**说明：**

- 「匹配队列」可 `CANCEL_MATCH` 回大厅。
- 未满员时先入**房间大厅**（`ROOM_CREATED`），收 `ROOM_UPDATE`（含 bot 逐个加入）。
- 满员后倒计时开抢；对局中可 `LEAVE_ROOM`。
- `POST /api/v1/logout` 取消匹配、退房并吊销 token，客户端应关 WS。

更细时序见 [sequences.md](design/sequences.md)。
