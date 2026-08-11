# 房间设计

> 返回 [设计总览](../design.md) · 相关：[match](match.md) · [concurrency](concurrency.md) · [discovery](../discovery.md)

每个房间是一个 **Room Actor**（独立 goroutine + `inbox` 串行事件），实现见 [`room.go`](../../app/game-rpc/internal/room/room.go)。

## 功能 ↔ 数据 ↔ 配置

| 功能 | Redis / 内存 | 热更新配置 |
|------|--------------|------------|
| 房间亲和 | `mc:room:node:{roomId}` → `RoomNodeRecord` | 服务 yaml `AdvertiseAddr` / `NodeID` |
| 玩家所在房 | `mc:player:room:{playerId}` → `PlayerRoomRecord` | — |
| 大厅指针 | `mc:match:lobby:*` | `bot_fill_*`（match 侧） |
| phase / stools / alive | **仅内存** | `round_countdown_sec`、`grab_window_sec` |
| bot 抢凳延迟 | 内存定时投递 inbox | `bot_grab_delay_ms` |
| 胜场 / 抢凳榜 | `mc:rank:wins` / `mc:rank:grabs` | — |

## 存储设计

权威对局状态在 **game 进程内存**；Redis 记录房间所在节点、玩家所在房间 ID 与排行榜。

Value 编码（String Key）：**protobuf**，见 [`storage.proto`](../../rpc/proto/storage.proto)。

### Redis Key 一览

| Key | Redis 类型 | Protobuf 消息 | TTL | 写入方 |
|-----|------------|---------------|-----|--------|
| `mc:room:node:{roomId}` | String | `RoomNodeRecord` | 7200s | game bindRoom |
| `mc:player:room:{playerId}` | String | `PlayerRoomRecord` | 7200s | game bindRoom（仅真人） |

#### `RoomNodeRecord`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `advertise_addr` | string | game 节点可拨号地址，如 `127.0.0.1:9003` |
| `node_id` | string | 逻辑节点名，如 `game-1`（排查用） |

gateway 抢凳等请求读 `advertise_addr` 直连持房实例（见 [discovery.md](../discovery.md)）。  
（旧版独立 Key `mc:room:node:{id}:id` 已合并进本消息，不再使用。）

#### `PlayerRoomRecord`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `room_id` | string | 当前所在房间 UUID |

| 规则 | 说明 |
|------|------|
| 唯一性 | 一个玩家同时最多绑定一个 `room_id` |
| 已在房 | 拒绝 `JoinRoom` / 新 `CreateLobby` |
| 读 | `GRAB_STOOL`、`LEAVE_ROOM` 可省略 `room_id` 时从此 Key 回填 |
| 删 | `LEAVE_ROOM`、终局 teardown、登出 |

bot **不**写 `mc:player:room:*`。

### 内存状态（不落 Redis）

实现类型见 `app/game-rpc/internal/room/room.go`。WS/HTTP 推送载荷仍为 JSON（`pkg/protocol`）。

| 字段 | Go 类型 | 说明 |
|------|---------|------|
| `ID` | `string` | 房间 UUID |
| `phase` | `Phase`（`string`） | `lobby` / `countdown` / `grabbing` / `settle` / `finished` |
| `round` | `int` | 当前轮次，从 1 起 |
| `players` | `map[string]*Player` | key=`player_id` |
| `order` | `[]string` | 玩家顺序 |
| `stools` | `map[string]string` | stool_id → player_id |
| `Cfg.RoomSize` | `int` | 开房人数快照 |
| `Cfg.RoundCountdownSec` | `int` | 倒计时秒数 |
| `Cfg.GrabWindowSec` | `int` | 抢凳窗口秒数 |
| `Cfg.BotGrabDelayMs` | `int` | bot 抢凳延迟毫秒 |

#### `Player`（内存）

| 字段 | Go 类型 | 说明 |
|------|---------|------|
| `Info` | `protocol.PlayerInfo` | 与 `PlayerInfoRecord` 字段同构 |
| `Seated` | `string` | 当前入座 stool_id，空串表示未入座 |
| `Alive` | `bool` | 是否存活 |

#### `protocol.PlayerInfo` / `PlayerInfoRecord`

| 字段 | 类型 | 说明 |
|------|------|------|
| `player_id` | string | |
| `nickname` | string | |
| `avatar` | string | |
| `is_bot` | bool | |

#### `protocol.RoomUpdateData`（大厅推送，JSON）

| 字段 | JSON 类型 | 说明 |
|------|-----------|------|
| `room_id` | string | |
| `players` | array | `PlayerInfo[]` |
| `current` | int | 当前人数 |
| `target` | int | `room_size` |

### 排行榜（Redis ZSet）

实现：[`rank.go`](../../pkg/rank/rank.go)

| Key | Redis 类型 | member | score | 说明 |
|-----|------------|--------|-------|------|
| `mc:rank:grabs` | **ZSet** | `player_id`（string） | `int64` 抢凳次数 | 真人成功占座 +1 |
| `mc:rank:wins` | **ZSet** | `player_id`（string） | `int64` 胜场数 | `GAME_OVER` 胜者 +1 |

bot 不计入；无 TTL。读榜 HTTP `GET /api/v1/leaderboard`：`ZREVRANGE` + 回查 `mc:player:{id}`（`CharacterRecord` pb）补昵称头像。API 响应仍为 JSON，见 [api.md#存储设计](../api.md#存储设计)。

### 生命周期

| 事件 | Redis / 内存 |
|------|----------------|
| `CreateLobby` / `CreateAndStart` | `SETEX room:node`、`player:room`（pb）；内存新建 Room |
| 抢凳成功（真人） | 内存更新；`ZINCRBY mc:rank:grabs` |
| `GAME_OVER` | 内存 `finished`；≈2s 后 `DEL` 亲和 Key |
| `LEAVE` 致销毁 | `DEL room:node`、`player:room`、相关 `lobby:*` |

## Phase

| Phase | 常量 | 推送 |
|-------|------|------|
| lobby | `PhaseLobby` | `ROOM_CREATED` / `ROOM_UPDATE` |
| countdown | `PhaseCountdown` | `COUNTDOWN` |
| grabbing | `PhaseGrabbing` | `ROUND_START`；接受 Grab |
| settle | `PhaseSettle` | `ROUND_RESULT` |
| finished | `PhaseFinished` | `GAME_OVER` 后关闭 |

**行为摘要：**

- **Lobby**：等待凑满；可 `LEAVE_ROOM`；最后真人离开则销毁。
- **Countdown**：满员或上轮结算后；禁止 Grab；结束投递 `evStartGrab`。
- **Grabbing**：开放抢凳；bot 延迟 `evBotGrab`；窗口到或凳满 → Settle。
- **Settle**：未入座淘汰；存活 > 1 回 Countdown，否则 Finished。
- **Finished**：`GAME_OVER`，约 2s 后 teardown Redis。

```mermaid
stateDiagram-v2
  [*] --> Lobby: CreateLobby
  Lobby --> Countdown: 满员
  [*] --> Countdown: CreateAndStart全真人
  Countdown --> Grabbing: 倒计时结束_evStartGrab
  Grabbing --> Settle: 窗口结束或凳子抢完
  Settle --> Countdown: 存活人数大于1_下一轮
  Settle --> Finished: 存活人数小于等于1
  Finished --> [*]: close房间

  note right of Countdown
    广播COUNTDOWN
    禁止Grab
  end note
  note right of Grabbing
    广播ROUND_START
    tryOccupy先到先得
    bot延迟Grab入inbox
  end note
  note right of Settle
    未入座淘汰
    广播ROUND_RESULT
  end note
  note right of Finished
    广播GAME_OVER
  end note
```

## Actor inbox

定时器**只投递事件**，不直接改 `stools` / phase。

| 事件 | 来源 | 作用 |
|------|------|------|
| `evStartGrab` | 倒计时定时器 | → Grabbing |
| `evTickGrabWindow` | 抢座窗口定时器 | 触发 settle |
| `evGrab` | 真人 `GRAB_STOOL` | tryOccupy |
| `evBotGrab` | bot 延迟任务 | 自动抢凳 |
| `evSettle` | 凳子全占满 | 提前结算 |

```mermaid
flowchart LR
  subgraph sources [事件来源]
    timerCD[倒计时结束]
    timerGW[抢座窗口结束]
    human[真人GRAB_STOOL]
    bot[bot延迟Grab]
  end
  subgraph actor [RoomLoop串行]
    inbox[inbox_channel]
    handle[处理事件改phase/stools]
  end
  timerCD -->|evStartGrab| inbox
  timerGW -->|evTickGrabWindow| inbox
  human -->|evGrab| inbox
  bot -->|evBotGrab| inbox
  inbox --> handle
```

## 抢凳时序

gateway 对 **`GRAB_STOOL`** 读 `mc:room:node:{roomId}`，直连持有房间的 game 节点（见 [discovery](../discovery.md)）。

```mermaid
sequenceDiagram
  participant H5
  participant GW as gateway
  participant Redis
  participant Game as game_RoomActor

  Note over Game: phase=Grabbing
  H5->>GW: GRAB_STOOL_REQ room_id stool_id
  GW->>Redis: GET mc:room:node:roomId
  GW->>Game: DispatchJSON直连该节点
  Game->>Game: inbox_evGrab_tryOccupy
  alt 成功
    Game-->>H5: GRAB_STOOL_RSP ok
    Game-->>H5: STOOL_TAKEN广播
  else 失败
    Game-->>H5: GRAB_STOOL_RSP reason
  end
  opt 凳子全占满或窗口到
    Game->>Game: settle
    Game-->>H5: ROUND_RESULT
  end
```

失败 `reason` 见 [protocol.md](../protocol.md#抢凳-reason)。并发保障见 [concurrency.md](concurrency.md)。

## 匹配与房间衔接

```mermaid
flowchart TD
  subgraph matchSide [match_rpc]
    Q[Queued玩家]
    F[TryFormRoom]
    B[tryGradualBots]
  end
  subgraph gameSide [game_rpc]
    L[Lobby]
    C[Countdown]
    G[Grabbing]
    S[Settle]
    Fin[Finished]
  end
  Q --> F
  F -->|未满员| L
  F -->|满员真人| C
  L --> B
  B -->|FillBots| L
  L -->|满员| C
  C --> G --> S
  S -->|多轮| C
  S --> Fin
```

分界点是 **`ROOM_CREATED`**。match 仅在大厅阶段补 bot；对局由 game 独立运转。

## 退出房间与登出

### `LEAVE_ROOM`

可带 `room_id`；缺省从 `mc:player:room` 读取。

| 场景 | 行为 |
|------|------|
| 大厅未满员 | 移除玩家，广播 `ROOM_UPDATE` |
| 最后一名真人离开 | 销毁房间（含剩余 bot），清理 Redis |
| 对局中离开 | 退出对局；无真人则销毁 |

实现：[`LeaveRoom`](../../app/game-rpc/internal/logic/gamelogic.go) → `Room.Leave` → 条件满足时 `Manager.Destroy`。

### `POST /api/v1/logout`

gateway 编排（[api.md](../api.md#post-apiv1logout)）：

1. `CANCEL_MATCH`
2. `LEAVE_ROOM`
3. `DEL mc:token:*`、`DEL mc:player:gw:*`

客户端关闭 WS 并清本地 token。

### 房间数据清理

| 触发 | 清理 |
|------|------|
| `GAME_OVER` 约 2s 后 | `room:node*`、`player:room`、`lobby:*` |
| 最后真人 `LEAVE_ROOM` | 同上 |
| 登出 | 经 `LEAVE_ROOM` 间接触发 |
| `FillBots` 满员 | 清 `lobby:room` / `since` / `bot:next` |

teardown 注册于 [`servicecontext.go`](../../app/game-rpc/internal/svc/servicecontext.go)。
