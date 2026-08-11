# 服务发现（etcd）与直连

> 返回 [README](../README.md) · 相关：[architecture](architecture.md) · [deploy](deploy.md)

微服务之间通过 **etcd** 做注册与发现，gateway 和 match 无需硬编码 RPC 地址即可调用 user / match / game。本地开发或无 etcd 环境时，可使用 **直连模式**（`*-direct.yaml`）简化部署。

## etcd 模式（默认）

### 服务端注册

每个 RPC 进程启动时向 etcd 注册自己的监听地址，Key 按服务类型区分。示例：[`app/user-rpc/etc/user.yaml`](../app/user-rpc/etc/user.yaml)

```yaml
ListenOn: 0.0.0.0:9001
Etcd:
  Hosts:
    - 127.0.0.1:2379
  Key: user.rpc
```

| 服务 | Etcd.Key | ListenOn |
|------|----------|----------|
| user-rpc | `user.rpc` | `:9001` |
| match-rpc | `match.rpc` | `:9002` |
| game-rpc | `game.rpc` | `:9003` |

同一 Key 下可注册多个实例（如扩容多个 game 节点），go-zero 客户端默认做负载均衡。但**房间相关请求**不走通用负载均衡，而是走下文介绍的房间亲和机制。

### 客户端发现

调用方（gateway、match→game）在配置中指定相同的 Etcd Key，go-zero 自动解析可用实例列表。例如：

```yaml
UserRpc:
  Etcd:
    Hosts: [127.0.0.1:2379]
    Key: user.rpc
  NonBlock: true
  Timeout: 5000
```

- `NonBlock: true`：启动时下游未就绪不阻塞进程，适合 gateway 先于 RPC 启动的场景。
- `Timeout`：单次 RPC 超时，避免长时间挂起。

**建议启动顺序：** 先起三个 RPC（user / match / game），再起 gateway，确保首次请求时下游已注册。

## 直连模式（无 etcd）

本地快速调试或没有 etcd 时，可使用 `*-direct.yaml`，在客户端配置中写死 `Endpoints`：

```bash
go run ./app/user-rpc  -f app/user-rpc/etc/user-direct.yaml &
go run ./app/game-rpc  -f app/game-rpc/etc/game-direct.yaml &
go run ./app/match-rpc -f app/match-rpc/etc/match-direct.yaml &
go run ./app/gateway-api -f app/gateway-api/etc/gateway-direct.yaml
```

| 模式 | 服务端 | 客户端 |
|------|--------|--------|
| etcd | `Etcd.Hosts` + `Key` | 同样配 `Etcd` |
| 直连 | 可不写 Etcd | `Endpoints: ["127.0.0.1:端口"]` |

直连模式下服务端可不注册 etcd，但**房间亲和仍依赖 Redis**，game 多实例时 `AdvertiseAddr` 配置同样重要。

## 房间亲和（game 多实例）

房间状态（存活玩家、凳子占用、当前 phase）保存在**单个 game 进程内存**中，不能通过 etcd 随机负载均衡访问。因此需要「房间亲和」：同一 `roomId` 的所有请求必须路由到创建该房间的 game 实例。

**实现步骤：**

1. **开房时**：game 在 Redis 写入 `mc:room:node:{roomId}` = 本实例的 `AdvertiseAddr`
2. **玩家绑定**：`mc:player:room:{playerId}` = roomId，便于查询玩家所在房间
3. **抢凳时**：gateway 对 **`GRAB_STOOL`（20209）** 读 `mc:room:node:{roomId}` 得到地址，**绕过 etcd 负载均衡**，直连该 game 实例。其他 game CMD 仍走 etcd 默认路由。

下图说明为何不能依赖 etcd 默认负载均衡处理抢凳请求：

```mermaid
sequenceDiagram
  participant Match as match_rpc
  participant GameA as game_node_A
  participant Redis
  participant GW as gateway
  participant H5

  Match->>GameA: CreateRoom经etcd负载选中A
  GameA->>Redis: SET room_node = AdvertiseAddr_A
  GameA-->>H5: ROOM_CREATED
  H5->>GW: GRAB_STOOL
  GW->>Redis: GET room_node
  Redis-->>GW: addr_A
  GW->>GameA: DispatchJSON直连A
  Note over GW,GameA: 不会误打到game_node_B
```

**配置要点：** [`app/game-rpc/etc/game.yaml`](../app/game-rpc/etc/game.yaml)

```yaml
ListenOn: 0.0.0.0:9003
AdvertiseAddr: 127.0.0.1:9003   # 必须是对端可拨号地址
NodeID: game-1
```

- `AdvertiseAddr` 必须是**其他服务能拨通的地址**（如 `127.0.0.1:9003` 或内网 IP），gateway 会用它建立 gRPC 连接。
- 扩容第二实例时改 `ListenOn` 端口与 `AdvertiseAddr` / `NodeID`，`Etcd.Key` 仍为 `game.rpc`。
- **不要**把 `AdvertiseAddr` 写成 `0.0.0.0:端口`，对端无法据此连接。

房间内部 phase 状态机见 [design/room.md](design/room.md)。亲和 Key 见 [design/room.md#存储设计](design/room.md#存储设计)。
