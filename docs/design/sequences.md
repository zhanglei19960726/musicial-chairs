# 分阶段时序

> 返回 [设计总览](../design.md) · 相关：[match](match.md) · [room](room.md) · [api](../api.md)

gateway 是对外唯一入口（HTTP 鉴权、WS、CMD 转发）；业务在 user / match / game 三个 RPC。  
按阶段拆图，避免登录、匹配、对局混在一张时序里。

| 阶段 | 本节 | 更细文档 |
|------|------|----------|
| 1. 登录 / 建角 | [登录](#1-登录时序) | [api.md](../api.md#鉴权与建连时序) |
| 2. WS 建连 | [WS](#2-ws-建连时序) | [api.md](../api.md#存储设计) |
| 3. 匹配入队 | [入队](#3-匹配入队时序) | [match.md](match.md#存储设计) |
| 4. 开房 / 大厅 | [开房](#4-开房与大厅时序) | [discovery.md](../discovery.md#房间亲和game-多实例) |
| 5. 对局 | [对局](#5-对局推进时序) | [room.md](room.md#抢凳时序) |

## 1. 登录时序

```mermaid
sequenceDiagram
  participant H5
  participant GW as gateway_api
  participant User as user_rpc
  participant Redis

  H5->>GW: POST /api/v1/login
  GW->>User: LOGIN_REQ
  User->>Redis: GET/SET mc:account:username
  User->>Redis: SETEX mc:token:token → player_id
  User-->>GW: token player_id has_character
  GW-->>H5: LOGIN_RSP

  opt has_character为false
    H5->>GW: POST /api/v1/character Bearer
    GW->>User: CREATE_CHAR_REQ
    User->>Redis: SET mc:player:playerId
    User-->>H5: nickname avatar
  end
```

| 步骤 | Redis | 配置 |
|------|-------|------|
| 注册/登录 | `mc:account:{username}` | 无（演示明文密码） |
| 发 token | `mc:token:{token}` TTL 86400 | 无 |
| 建角 | `mc:player:{playerId}` | 无 |

### 存储设计（用户域）

实现：[`userlogic.go`](../../app/user-rpc/internal/logic/userlogic.go) · Proto：[`storage.proto`](../../rpc/proto/storage.proto) · 封装：[`redisstore`](../../pkg/redisstore/store.go)

Value 均为 **protobuf 二进制**（`proto.Marshal`）。

| Key 模式 | Redis 类型 | Protobuf 消息 | TTL | 写入方 |
|----------|------------|---------------|-----|--------|
| `mc:account:{username}` | String | `AccountRecord` | 无 | user-rpc Login |
| `mc:token:{token}` | String | `TokenRecord` | 86400s | user-rpc Login |
| `mc:player:{playerId}` | String | `CharacterRecord` | 无 | user-rpc CreateCharacter |

#### `AccountRecord`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `player_id` | string | UUID v4 |
| `password` | string | 演示明文；生产须哈希 |

#### `TokenRecord`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `player_id` | string | 32 位 hex |

读：HTTP `Authorization: Bearer`、WS `?token=`；删：`POST /api/v1/logout`。

#### `CharacterRecord`

| 字段 | proto 类型 | 必填 | 说明 |
|------|------------|------|------|
| `player_id` | string | 是 | 与 Key 后缀一致 |
| `nickname` | string | 是 | 展示名，≤12 字 |
| `avatar` | string | 是 | 如 `avatar1`…`avatar5` |
| `is_bot` | bool | 否 | bot 不写此 Key |

| 事件 | Redis 变化 |
|------|------------|
| 首次登录 | `SET account`（pb）；`SETEX token`（pb） |
| 建角 | `SET player`（pb） |
| 登出 | `DEL token`（account / player 保留） |

## 2. WS 建连时序

```mermaid
sequenceDiagram
  participant H5
  participant GW as gateway_api
  participant Redis

  H5->>GW: WS /ws?token=
  GW->>Redis: GET mc:token:token
  alt token有效
    GW->>Redis: SETEX mc:player:gw:playerId → GatewayID
    GW-->>H5: AUTH_OK
  else 无效
    GW-->>H5: HTTP 401
  end
```

| 步骤 | Redis | 说明 |
|------|-------|------|
| 校验 | `mc:token:*` | 无效则 401 |
| 登记网关 | `mc:player:gw:{playerId}` TTL 120s | 下行推送路由；心跳续期；断线 / 登出删除 |

连接存活后客户端周期发送 `HEARTBEAT_REQ`，网关回 `HEARTBEAT_RSP` 并续期 `player:gw`。详见 [api.md 心跳](../api.md#websocket)。

### 存储设计（网关路由）

实现：[`hub.go`](../../app/gateway-api/internal/ws/hub.go)、[`push.go`](../../pkg/push/push.go) · Proto：[`storage.proto`](../../rpc/proto/storage.proto)

| Key | Redis 类型 | Protobuf 消息 | TTL |
|-----|------------|---------------|-----|
| `mc:player:gw:{playerId}` | String | `PlayerGWRecord` | 120s |

#### `PlayerGWRecord`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `gateway_id` | string | 如 `gw-1`，对应 gateway yaml `GatewayID` |

| 操作 | 场景 |
|------|------|
| `SETEX` | WS 建连成功 |
| 续期 | 心跳、任意入站业务消息 |
| `DEL` | WS 断开、HTTP 登出 |

下行推送经 Pub/Sub：`mc:push`（兜底广播）、`mc:push:gw:{GatewayID}`（定向）。消息体为 protobuf `PushMessage`，详见 [api.md#存储设计](../api.md#存储设计)。

## 3. 匹配入队时序

```mermaid
sequenceDiagram
  participant H5
  participant GW as gateway_api
  participant Match as match_rpc
  participant Redis

  H5->>GW: START_MATCH_REQ
  GW->>Match: DispatchJSON
  Match->>Redis: LPUSH mc:match:queue
  Match->>Redis: ZADD mc:match:wait
  Match->>Match: scheduleForm合并触发凑房
  Match-->>GW: START_MATCH_RSP
  GW-->>H5: START_MATCH_RSP
  Match->>Redis: PUBLISH MATCH_UPDATE
  Redis-->>GW: 推送路由
  GW-->>H5: MATCH_UPDATE
```

| 步骤 | Redis / 行为 | 配置 |
|------|--------------|------|
| 入队 | `mc:match:queue` + `mc:match:wait` | `room_size` → `MATCH_UPDATE.target` |
| 防重复 | `ZSCORE wait` | 已在队列 → `already matching` |
| 触发凑房 | `scheduleForm`（进程内合并，见 [match.md](match.md#凑房流程tryformroom)） | — |

Key 类型与字段见 [match.md#存储设计](match.md#存储设计)。

## 4. 开房与大厅时序

未满员：`drainToLobby` → `PhaseLobby` + `ROOM_CREATED`；再按间隔 `FillBots`（每次 1 bot）→ `ROOM_UPDATE`；满员后倒计时。  
`wait ≥ room_size` 时优先 `CreateAndStart` 连开满员房；剩余玩家再建大厅。详见 [match.md](match.md#示例5-人同时匹配room_size4)。

```mermaid
sequenceDiagram
  participant Match as match_rpc
  participant Game as game_rpc
  participant Redis
  participant GW as gateway_api
  participant H5

  Note over Match: drainToLobby
  Match->>Game: CreateLobby真人
  Game->>Redis: SET lobby:room / lobby:since
  Game->>Redis: SETEX room:node / player:room
  Game-->>H5: ROOM_CREATED

  loop 每隔 bot_join_interval_sec
    Note over Match: lobby 等待超过 bot_fill_after_sec
    Match->>Game: FillBots 1个bot
    Game-->>H5: ROOM_UPDATE
  end

  Note over Game: 满员
  Game-->>H5: COUNTDOWN
```

队列 ≥ `room_size` 时走 `CreateAndStart`，跳过大厅，直接 `ROOM_CREATED` + 倒计时。

| 步骤 | Redis | 配置 |
|------|-------|------|
| 大厅指针 | `mc:match:lobby:room` / `since` / `bot:next` | `bot_fill_after_sec`、`bot_join_interval_sec` |
| 亲和 | `mc:room:node:{roomId}`、`mc:player:room:{playerId}` | game `AdvertiseAddr`（服务 yaml） |
| 满员真人 | 不写 lobby Key | `room_size` |

匹配域 Key 见 [match.md#存储设计](match.md#存储设计)；房间亲和见 [room.md#存储设计](room.md#存储设计)。

## 5. 对局推进时序

```mermaid
sequenceDiagram
  participant Game as game_rpc
  participant Redis
  participant GW as gateway_api
  participant H5

  Game->>Redis: PUBLISH COUNTDOWN
  Redis-->>GW: 推送路由
  GW-->>H5: COUNTDOWN
  Game->>Redis: PUBLISH ROUND_START
  Redis-->>GW: 推送路由
  GW-->>H5: ROUND_START

  loop 存活人数大于1
    Note over H5,Game: 玩家GRAB_STOOL见 room.md
    Game->>Redis: PUBLISH ROUND_RESULT
    Redis-->>GW: 推送路由
    GW-->>H5: ROUND_RESULT
    opt 仍大于1人
      Game->>Redis: PUBLISH COUNTDOWN / ROUND_START
      Redis-->>GW: 推送路由
      GW-->>H5: COUNTDOWN / ROUND_START
    end
  end

  Game->>Redis: PUBLISH GAME_OVER
  Redis-->>GW: 推送路由
  GW-->>H5: GAME_OVER
  Note over Game,Redis: 约2秒后清理内存房间与亲和Key
```

| 步骤 | Redis / 内存 | 配置 |
|------|--------------|------|
| 倒计时 / 抢座窗口 | 内存 Room Actor | `round_countdown_sec`、`grab_window_sec` |
| bot 局内 Grab | inbox `evBotGrab` | `bot_grab_delay_ms` |
| 终局清理 | 删 `room:node*`、`player:room`、`lobby:*` | 无 |
| 排行榜 | `mc:rank:grabs` / `mc:rank:wins` | 无 |

内存结构与排行榜见 [room.md#存储设计](room.md#存储设计)。
