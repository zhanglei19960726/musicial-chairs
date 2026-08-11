# 匹配设计

> 返回 [设计总览](../design.md) · 相关：[sequences](sequences.md) · [room](room.md) · [config](../config.md)

匹配由 `match-rpc` 负责，实现见 [`matcher.go`](../../app/match-rpc/internal/matcher/matcher.go)。

## 设计目标

- **多实例安全**：短锁 `mc:match:form_lock` 保证同一时刻只有一个实例「取人 + 开房 / 补 bot」。
- **真人优先**：`wait` ≥ `room_size` 立即 `CreateAndStart`；否则进大厅再逐个补 bot。
- **防重复入队**：已在 `wait` 拒绝再次 `START_MATCH`。
- **失败可恢复**：`CreateLobby` / `CreateRoom` 失败时真人回队。

## 功能 ↔ 数据 ↔ 配置

| 功能 | Redis | 热更新配置 |
|------|-------|------------|
| 入队 / 取消 | `mc:match:queue`、`mc:match:wait` | — |
| 排队人数推送 | `ZCARD wait` → `MATCH_UPDATE.current` | `room_size` → `target` |
| 凑房互斥 | `mc:match:form_lock`（NX，约 10s） | — |
| 共享大厅 | `mc:match:lobby:room` / `since` / `bot:next` | `bot_fill_after_sec`、`bot_join_interval_sec` |
| 是否补 bot | 读 lobby + FillBots | `fill_bots` |
| 开房人数 | — | `room_size` |

## 存储设计

`wait`（ZSet）为排队人数权威源；`queue`（List）为 FIFO 取人。玩家进房间大厅后从 `wait` 移除，补 bot 依赖 `lobby:*`。

Value 编码（除 ZSet member/score）：**protobuf**，见 [`storage.proto`](../../rpc/proto/storage.proto)，读写 [`redisstore`](../../pkg/redisstore/store.go)。

### Key 一览

| Key | Redis 类型 | Protobuf / 内容 | Score / 顺序 | TTL |
|-----|------------|-----------------|--------------|-----|
| `mc:match:queue` | **List** | 元素 = `PlayerInfoRecord` | FIFO（`LPUSH`/`RPOP`） | 无 |
| `mc:match:wait` | **ZSet** | member = `player_id`（string） | score = `int64` Unix 秒 | 无 |
| `mc:match:form_lock` | **String** | `FormLockRecord` | — | NX EX ≈10s |
| `mc:match:lobby:room` | **String** | `LobbyRoomRecord` | — | 7200s |
| `mc:match:lobby:since` | **String** | `LobbySinceRecord` | — | 7200s |
| `mc:match:lobby:bot:next` | **String** | `LobbyBotNextRecord` | — | 7200s |

### `mc:match:queue` → `PlayerInfoRecord`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `player_id` | string | UUID |
| `nickname` | string | |
| `avatar` | string | |
| `is_bot` | bool | 队列中恒为 `false` |

| 命令 | 场景 |
|------|------|
| `LPUSH` | `START_MATCH` 入队（pb bytes） |
| `RPOP` | `TryFormRoom` 取人 |
| `LREM` | `CANCEL_MATCH`、离线断连取消 |
| `RPUSH` | 凑房失败回队 |

### `mc:match:wait`

| 属性 | 说明 |
|------|------|
| **Redis 类型** | Sorted Set |
| **member** | `player_id`（`string`，非 pb） |
| **score** | `int64`，入队 Unix 时间戳 |

| 命令 | 场景 |
|------|------|
| `ZADD` | 入队（防重复：`ZSCORE` 已存在则拒绝） |
| `ZREM` | 出队、取消、已在房间时 reconcile |
| `ZCARD` | → `MATCH_UPDATE.current` |

### `mc:match:form_lock` → `FormLockRecord`

| 字段 | proto 类型 | 说明 |
|------|------------|------|
| `token` | string | 随机 UUID |

`SET key NX EX 10`；释放时反序列化校验 `token` 再 `DEL`。

### `mc:match:lobby:*`

| Key | Protobuf | 字段 | 说明 |
|-----|----------|------|------|
| `lobby:room` | `LobbyRoomRecord` | `room_id` string | 当前共享大厅 |
| `lobby:since` | `LobbySinceRecord` | `since_unix` int64 | 与 `bot_fill_after_sec` 比较 |
| `lobby:bot:next` | `LobbyBotNextRecord` | `next_unix` int64 | 下次允许 `FillBots`；每加 1 bot 设为 `now + bot_join_interval_sec` |

### 生命周期

| 事件 | Redis 变化 |
|------|------------|
| `START_MATCH` | `LPUSH queue`（pb）+ `ZADD wait` |
| `CANCEL_MATCH` / WS 断开 | `LREM` + `ZREM wait` |
| `CreateLobby` | `SET lobby:room` / `lobby:since`（pb）；玩家离 `wait` |
| `FillBots` 未满 | 更新 `bot:next`（pb） |
| 满员 / 开局 | `DEL lobby:*` |

## 玩家侧状态

```mermaid
stateDiagram-v2
  [*] --> Idle: 大厅未匹配
  Idle --> Queued: START_MATCH_入队成功
  Queued --> Idle: CANCEL_MATCH_或从wait移除
  Queued --> Forming: TryFormRoom取出该玩家
  Forming --> Queued: CreateLobby失败_真人回队
  Forming --> InRoom: CreateLobby成功_进入房间大厅
  InRoom --> Idle: 对局结束或LEAVE_ROOM或登出
```

| 状态 | 含义 | Redis / 行为 |
|------|------|----------------|
| Idle | 未在队列 | 不在 `queue` / `wait` |
| Queued | 排队中 | LPUSH + ZADD；收 `MATCH_UPDATE` |
| Forming | 正在凑房 | 已 RPOP；持锁调 CreateLobby / CreateAndStart |
| InRoom | 已进房（概念） | 已离 `wait`；game Actor 接管 |

**转换要点：**

- **Idle → Queued**：`START_MATCH` 且不在 `wait`；已在则 `already matching`。
- **Queued → Idle**：`CANCEL_MATCH`（`LREM` + `ZREM`），或凑房发现已不在 `wait`。
- **Queued → Forming**：持锁 `RPOP`。
- **Forming → Queued**：开房失败回队。
- **Forming → InRoom**：`CreateLobby` → 大厅，或满员 `CreateAndStart` 直接开局。

## 凑房流程（TryFormRoom）

入队或每秒定时触发；先抢 `form_lock`，再「满员优先 → 入大厅 → 逐个补 bot」：

```mermaid
flowchart TD
  trigger[入队或定时1s触发] --> lock{"SET form_lock NX?"}
  lock -->|否| end1[结束_他实例在处理]
  lock -->|是| read[读 wait 与 lobby:room]
  read --> full{"wait大于等于room_size?"}
  full -->|是| popFull[RPOP room_size真人]
  full -->|否| drain{wait大于0?}
  drain -->|是| toLobby[drainToLobby_CreateLobby]
  drain -->|否| botFill{lobby存在且fill_bots?}
  botFill -->|是| oneBot[tryGradualBots_每次1个bot]
  botFill -->|否| unlock2[释放锁]
  popFull --> createFull[CreateAndStart全真人]
  toLobby --> unlock3[释放锁]
  oneBot --> unlock4[释放锁]
  createFull --> unlock5[释放锁]
```

1. **抢锁失败**：他实例在处理，直接返回。
2. **满员开房**：立即 `CreateAndStart`，不经大厅。
3. **入大厅**：`drainToLobby`，推送 `ROOM_CREATED`，玩家离开 `wait`。
4. **逐个补 bot**：大厅超过 `bot_fill_after_sec` 后，每隔 `bot_join_interval_sec` `FillBots(1)` → `ROOM_UPDATE`；满员后 game 开局。
5. **无 Lua**：`SET NX` + List / ZSet 原子命令。

## 凑房时序（含补机器人）

入队见 [sequences.md](sequences.md#3-匹配入队时序)。

```mermaid
sequenceDiagram
  participant M as match_rpc
  participant R as Redis
  participant G as game_rpc
  participant H5

  loop 每秒或入队后触发
    M->>R: SET form_lock NX
    alt 满员真人
      M->>G: CreateAndStart
      G-->>H5: ROOM_CREATED → COUNTDOWN
    else drainToLobby
      M->>G: CreateLobby
      G->>R: SET lobby:room / since
      G-->>H5: ROOM_CREATED
    else tryGradualBots
      M->>R: GET lobby:since / bot:next
      M->>G: FillBots 1 bot
      G-->>H5: ROOM_UPDATE
      opt 满员
        G-->>H5: COUNTDOWN
        M-->>H5: MATCH_UPDATE filled_bot
      end
    end
  end
```

- 进大厅后已离 `wait`，补 bot 靠 `lobby:room` + `since` + `bot:next`。
- 排队阶段 `MATCH_UPDATE.current` = `ZCARD wait`；大厅内人数以 `ROOM_UPDATE` 为准。

## 大厅等待

未满员不立即开局：`CreateLobby` → `PhaseLobby`，客户端「等待 x/y」。  
其他真人 `JoinRoom` 进同一 lobby；满员真人立即 `beginRound`。  
超时后 `tryGradualBots` 逐个加 bot。

## 取消匹配

```mermaid
sequenceDiagram
  participant H5
  participant GW as gateway
  participant M as match_rpc
  participant R as Redis

  H5->>GW: CANCEL_MATCH_REQ
  GW->>M: DispatchJSON
  M->>R: LREM mc:match:queue
  M->>R: ZREM mc:match:wait
  M->>R: PUBLISH MATCH_UPDATE
  R-->>GW: 推送路由
  GW-->>H5: MATCH_UPDATE
```

已在房间大厅时取消匹配无效于房间内人数；应发 `LEAVE_ROOM`（见 [room.md](room.md#退出房间与登出)）。

## 补机器人

| 规则 | 说明 |
|------|------|
| 触发 | ≥1 真人在大厅，且等待 > `bot_fill_after_sec` |
| 节奏 | 每隔 `bot_join_interval_sec` 加 1 个，推送 `ROOM_UPDATE` |
| 满员真人 | 立即开房，不补 bot |
| 身份 | `is_bot=true`，无 WS / token，不写 `mc:player:*` |
| 局内 | Room Actor 延迟 `evBotGrab`（`bot_grab_delay_ms`） |

配置见 [config.md](../config.md)。
