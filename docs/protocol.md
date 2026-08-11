# 协议：CMD 信封与 data

> 返回 [README](../README.md) · 相关：[api](api.md) · [design](design.md) · [database](database.md)

DTO 定义：[`pkg/protocol/protocol.go`](../pkg/protocol/protocol.go)  
命令字常量：[`pkg/cmd/cmd.go`](../pkg/cmd/cmd.go)  
Proto：[`rpc/proto/cmd.proto`](../rpc/proto/cmd.proto)

## 统一信封

```json
// 请求
{ "cmd": 20101, "seq": 1, "data": {} }

// 响应 / 推送
{ "cmd": 20102, "seq": 1, "code": 0, "msg": "ok", "data": {} }
```

| 字段 | 说明 |
|------|------|
| `cmd` | 命令字 |
| `seq` | 客户端递增；推送可为 0 |
| `code` | 0 成功 |
| `msg` | 文案 |
| `data` | JSON；网关透传不解析 |

内部 gRPC：`DispatchJSON(cmd, seq, data_json, player_id)`。

## 命令字分段

| 段 | 服务 | CMD | 含义 |
|----|------|-----|------|
| 20001–20099 | user | 20001/20002 | 登录 |
| | | 20003/20004 | 创建角色 |
| | | 20005/20006 | 查询角色 |
| 20101–20199 | match | 20101/20102 | 开始匹配 |
| | | 20103/20104 | 取消匹配 |
| | | 20106 | 匹配进度推送 |
| 20201–20299 | game | 20201/20202 | 创建房间（内部，含 lobby/join/fill_bots） |
| | | 20204 | 房间创建 / 进入大厅 |
| | | 20206 | 倒计时 |
| | | 20208 | 本轮开抢 |
| | | 20209/20210 | 抢凳 |
| | | 20212 | 凳子被占 |
| | | 20214 | 轮次结算 |
| | | 20216 | 终局 |
| | | 20218 | WS AUTH_OK |
| | | 20220/20221 | 退出房间 |
| | | 20222 | 房间状态更新（大厅人数变化） |
| 20901–20999 | gateway | 20901/20902 | WS 心跳 HEARTBEAT（网关本地，不转发 RPC） |

网关路由（`app/gateway-api/etc/gateway.yaml`）：

```yaml
CmdRoutes:
  - Min: 20001
    Max: 20099
    Service: user
  - Min: 20101
    Max: 20199
    Service: match
  - Min: 20201
    Max: 20299
    Service: game
```

`20901–20999` 为网关本地命令（心跳），**不要**配进 `CmdRoutes`；`hub` 在转发前拦截。
## data 示例

### 匹配进度 `20106`

`current` 为 `mc:match:wait` 的 `ZCARD`（有效排队人数），非 `queue` 列表长度。

```json
{ "current": 1, "target": 4, "filled_bot": false }
```

满员且由 bot 补齐开局时，`filled_bot` 为 `true`（通常在对局开始前推送一次）。

### 房间状态更新 `20222`

大厅等待阶段，玩家加入 / 机器人逐个补入时推送：

```json
{
  "room_id": "uuid",
  "players": [
    { "player_id": "...", "nickname": "爱丽丝", "avatar": "avatar1", "is_bot": false },
    { "player_id": "bot_xxxx", "nickname": "小机灵", "avatar": "bot1", "is_bot": true }
  ],
  "current": 2,
  "target": 4
}
```

### 退出房间 `20220` / `20221`

请求（`room_id` 可省略，服务端从 `mc:player:room` 回填）：

```json
{ "room_id": "uuid" }
```

响应：`code=0` 成功；失败时 `msg` 说明原因。

### 房间创建 `20204`

```json
{
  "room_id": "uuid",
  "players": [
    { "player_id": "...", "nickname": "爱丽丝", "avatar": "avatar1", "is_bot": false },
    { "player_id": "bot_xxxx", "nickname": "小机灵", "avatar": "bot1", "is_bot": true }
  ],
  "stools": 3,
  "current": 1,
  "target": 4
}
```

首次进入大厅时推送；`stools` 为当前存活人数 - 1（大厅阶段通常为 0）。

### 倒计时 `20206`

```json
{ "room_id": "...", "seconds": 3, "round": 1 }
```

### 开抢 `20208`

```json
{
  "room_id": "...",
  "round": 1,
  "stools": ["s1", "s2", "s3"],
  "players": []
}
```

### 抢凳请求/响应 `20209` / `20210`

```json
{ "room_id": "...", "stool_id": "s1" }
```

```json
{ "ok": true, "stool_id": "s1" }
```

### 凳子被占 `20212`

```json
{ "room_id": "...", "stool_id": "s1", "player_id": "...", "nickname": "爱丽丝" }
```

### 结算 `20214` / 终局 `20216`

```json
{
  "room_id": "...",
  "round": 1,
  "survivors": [],
  "eliminated": []
}
```

```json
{
  "room_id": "...",
  "winner": { "player_id": "...", "nickname": "...", "avatar": "...", "is_bot": false }
}
```

### 心跳 `20901` / `20902`

应用层保活，由 **gateway 本地处理**，不转发 user/match/game。

```json
// HEARTBEAT_REQ
{ "cmd": 20901, "seq": 12, "data": {} }

// HEARTBEAT_RSP
{ "cmd": 20902, "seq": 12, "code": 0, "msg": "ok" }
```

另有 WebSocket 控制帧 Ping/Pong（约 25s / 60s）作为底层保活。详见 [api.md](api.md#websocket)。

## 抢凳 reason

| reason | 含义 |
|--------|------|
| `not_grabbing` | 不在抢座阶段 |
| `not_alive` | 已淘汰或不在房间 |
| `already_seated` | 本轮已入座 |
| `invalid_stool` | 凳子 ID 非法 |
| `stool_taken` | 已被占用 |
| `room_not_found` | 房间不存在或不在本节点 |
| `room_closed` | 房间已结束并关闭 |
| `busy` / `timeout` | Actor 繁忙或等待超时 |

`START_MATCH` 若玩家已在 `wait` 集合，返回 `code=400`、`msg=already matching`。
