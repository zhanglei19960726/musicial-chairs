# 架构（go-zero）

> 返回 [README](../README.md) · 相关：[design](design.md) · [discovery](discovery.md) · [deploy](deploy.md)

本项目采用 go-zero 微服务架构，将对外网关、用户、匹配、对局拆分为独立进程，通过 etcd 做服务发现，Redis 做共享状态与推送路由。整体风格对齐工作区内的 [config-center](../../config-center) 等项目。

## 分层约定

代码按职责分为 `app`（可运行服务）、`pkg`（共享库）、`rpc`（协议定义）三层，避免循环依赖：

| 目录 | 职责 |
|------|------|
| `app/*` | 可独立运行的服务进程（api / rpc） |
| `pkg/*` | 无 main 的共享库，禁止反向依赖 `app` |
| `rpc/proto` | protobuf 源文件 |
| `rpc/pb` | protoc 生成物 |
| `docs/` | 设计与运维文档 |
| `web/` | 前端静态资源（由 gateway 托管） |
| `configs/deploy/` | 运行时可热更新的游戏配置 |
| `deploy/` | 中间件 compose |

单 module：`musical-chairs`（不使用 go.work 多 module）。  
`pkg` 不得 import `app`，保证共享库可被任意服务引用而不产生反向依赖。

## 服务与端口

四个进程各司其职，可独立水平扩展：

| 服务路径 | 框架 | 端口 | 职责 |
|----------|------|------|------|
| `app/gateway-api` | `rest` + `.api` + WS | 8890 | 对外入口、鉴权、CMD 路由、推送、静态 H5 |
| `app/user-rpc` | `zrpc` | 9001 | 登录、角色、token |
| `app/match-rpc` | `zrpc` | 9002 | 匹配队列、补机器人、调 CreateRoom |
| `app/game-rpc` | `zrpc` | 9003 | 房间 Actor、倒计时、抢凳、结算 |

- **gateway-api** 是唯一对外暴露 HTTP/WS 的入口，H5 只与它通信。
- **user-rpc** 处理账号与 token，数据持久在 Redis（演示项目未接 MySQL）。见 [sequences#存储设计](design/sequences.md#存储设计用户域)。
- **match-rpc** 管理全局匹配队列，凑房后调用 game 创建房间。
- **game-rpc** 持有房间状态，是抢凳逻辑的权威来源。

## 调用关系

下图展示客户端到各服务、以及服务之间的主要调用链：

```mermaid
flowchart LR
  H5[H5_Client] -->|HTTP_WS| GW[gateway_api]
  GW -->|etcd_zrpc| User[user_rpc]
  GW -->|etcd_zrpc| Match[match_rpc]
  GW -->|etcd_zrpc| Game[game_rpc]
  Match -->|CreateRoom| Game
  User --> Redis[(Redis)]
  Match --> Redis
  Game --> Redis
  User --> Etcd[(etcd)]
  Match --> Etcd
  Game --> Etcd
  GW --> Etcd
```

**关键设计：**

- 网关按 `CmdRoutes`（命令字区间）选择下游 service，**不解析业务 data**，保持网关轻薄、业务下沉到各 RPC。
- 各 RPC 形态统一：`Dispatch` / `DispatchJSON` → `internal/cmd.Dispatcher` → `logic`，与 config-center 的 CMD 协议风格一致。
- 局内抢凳不走 etcd 负载均衡，而是走**房间亲和**：gateway 读 Redis `mc:room:node:{roomId}` 直连持有房间的 game 实例。详见 [discovery.md](discovery.md)。
- 匹配与房间的状态转换、时序图见 [design.md](design.md)（[sequences](design/sequences.md) · [match](design/match.md) · [room](design/room.md)）。
- Redis 存储为 protobuf（[`storage.proto`](../rpc/proto/storage.proto)），总览见 [design.md#存储总览](design.md#存储总览)。

## 包路径

| 旧路径（已废弃） | 新路径 |
|------------------|--------|
| `musical-chairs/gateway/...` | `musical-chairs/app/gateway-api/...` |
| `musical-chairs/user/...` | `musical-chairs/app/user-rpc/...` |
| `musical-chairs/match/...` | `musical-chairs/app/match-rpc/...` |
| `musical-chairs/game/...` | `musical-chairs/app/game-rpc/...` |
| `musical-chairs/common/...` | `musical-chairs/pkg/...` |
| `musical-chairs/pb` | `musical-chairs/rpc/pb` |

## 单个服务内部结构（示例：user-rpc）

每个 RPC 服务遵循 go-zero 标准目录布局：入口 `main`、配置 `etc/`、业务逻辑 `internal/`。

```text
app/user-rpc/
├── user.go              # main
├── etc/
│   ├── user.yaml        # etcd 注册
│   └── user-direct.yaml # Endpoints 直连
└── internal/
    ├── config/
    ├── cmd/             # CMD Dispatcher
    ├── logic/
    ├── server/          # gRPC Server 实现
    └── svc/             # ServiceContext
```

gateway 额外包含：`gateway.api`、`internal/ws`、`internal/rpcclient`、`internal/types`（goctl 风格）。  
WS 连接管理、CMD 路由、Redis 推送订阅均在 gateway 内完成。

## Redis 配置键名

各服务使用 **`DataRedis`** 字段名连接业务 Redis，避免与 `zrpc.RpcServerConf` 内嵌字段的 `Redis` 键冲突。这是 go-zero 配置结构体嵌套时的常见命名约定。

## 启动 cwd

一律在**仓库根目录**启动，使相对路径生效：

- `-f app/user-rpc/etc/user.yaml`
- `ConfigDir: configs/deploy`
- `WebDir: web`
