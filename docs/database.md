# 数据设计（索引）

> 存储设计已并入各模块设计文档。  
> Redis Value 使用 **protobuf**（[`rpc/proto/storage.proto`](../rpc/proto/storage.proto)），读写封装 [`pkg/redisstore`](../pkg/redisstore/store.go)。  
> 总览：**[design.md#存储总览](design.md#存储总览)**

## Key → Protobuf 速查

| Key | Protobuf 消息 |
|-----|---------------|
| `mc:account:{username}` | `AccountRecord` |
| `mc:token:{token}` | `TokenRecord` |
| `mc:player:{playerId}` | `CharacterRecord` |
| `mc:match:queue`（元素） | `PlayerInfoRecord` |
| `mc:match:wait` | ZSet：member=`player_id`，score=`int64`（非 pb） |
| `mc:match:form_lock` | `FormLockRecord` |
| `mc:match:lobby:room` | `LobbyRoomRecord` |
| `mc:match:lobby:since` | `LobbySinceRecord` |
| `mc:match:lobby:bot:next` | `LobbyBotNextRecord` |
| `mc:room:node:{roomId}` | `RoomNodeRecord` |
| `mc:player:room:{playerId}` | `PlayerRoomRecord` |
| `mc:player:gw:{playerId}` | `PlayerGWRecord` |
| `mc:push` / `mc:push:gw:*` | `PushMessage` |
| `mc:rank:grabs` / `wins` | ZSet：member=`player_id`，score=`int64`（非 pb） |

## 按模块查找

| 域 | 设计文档 | 锚点 |
|----|----------|------|
| 用户（账号 / token / 角色） | [design/sequences.md](design/sequences.md) | [#存储设计用户域](design/sequences.md#存储设计用户域) |
| 网关 / 推送 / 读榜 API | [api.md](api.md) | [#存储设计](api.md#存储设计) |
| 匹配（队列 / lobby / 锁） | [design/match.md](design/match.md) | [#存储设计](design/match.md#存储设计) |
| 房间（亲和 / 内存 / 排行榜） | [design/room.md](design/room.md) | [#存储设计](design/room.md#存储设计) |
| 并发（亲和 Key / 凑房锁） | [design/concurrency.md](design/concurrency.md) | [#存储设计](design/concurrency.md#存储设计) |

Key 常量：[`pkg/redisx/redisx.go`](../pkg/redisx/redisx.go)
