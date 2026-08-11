# 抢凳子 H5 小游戏

基于 **go-zero** 的网关 + 可横向扩展业务 RPC：HTTP 登录/登出发 token，WebSocket 鉴权，CMD 信封路由到 `user` / `match` / `game`；默认 **etcd 服务发现**；配置热更新；人数不足时**逐个**补机器人。

## 目录结构（go-zero 惯例）

```text
musical-chairs/
├── app/
│   ├── gateway-api/     # rest 网关 + WS
│   ├── user-rpc/        # 登录 / 角色
│   ├── match-rpc/       # 匹配 / 补机器人
│   └── game-rpc/        # 房间 Actor / 抢凳
├── pkg/                 # 共享库（cmd / protocol / redisx / …）
├── rpc/
│   ├── proto/           # .proto 源文件
│   └── pb/              # 生成代码
├── docs/                # 设计与运维文档
├── configs/deploy/      # 热更新配置
├── deploy/              # docker-compose（etcd + redis）
├── web/                 # H5 前端
└── scripts/run-all.sh
```

## 快速启动

```bash
# 1. 中间件
docker compose -f deploy/docker-compose.yaml up -d

# 2. 业务（仓库根目录执行）
./scripts/run-all.sh
# 或：
# go run ./app/user-rpc  -f app/user-rpc/etc/user.yaml &
# go run ./app/game-rpc  -f app/game-rpc/etc/game.yaml &
# go run ./app/match-rpc -f app/match-rpc/etc/match.yaml &
# go run ./app/gateway-api -f app/gateway-api/etc/gateway.yaml

# 3. 浏览器
open http://localhost:8890
```

无 etcd 时使用 `app/*/etc/*-direct.yaml`。详见 [docs/discovery.md](docs/discovery.md)、[docs/deploy.md](docs/deploy.md)。

## IDE 运营（Cursor / VS Code）

仓库已配置 `.vscode/`，在 IDE 内即可完成日常运营。

### 一键启动（推荐）

1. `Cmd+Shift+P` → **Tasks: Run Task**
2. 选择 **`dev:full-stack`**
   - 同步运营配置 → 启动 Docker(etcd/redis) → 启动全部服务 → 打开浏览器

### 常用任务

| 任务 | 作用 |
|------|------|
| `dev:full-stack` | 全栈启动并打开 H5 |
| `dev:prepare` | 同步配置 + Docker 依赖 |
| `dev:sync-game-config` | 从 `configs/local/settings.json` 生成 `game.yaml` |
| `dev:docker-deps` | 启动 etcd / redis |
| `dev:stop` | 停止 `.run` 进程与 8890/9001-9003 端口 |
| `dev:open-h5` | 打开 http://127.0.0.1:8890 |
| `dev:logs` | 跟踪 `.run/*.log` |
| `dev:redis-flush` | 清空演示 Redis 数据 |

### 调试启动

**Run and Debug** 面板选择：

- **`musical-chairs (全栈调试)`** — 断点调试四个 Go 服务
- **`musical-chairs (全栈+浏览器)`** — 同上并自动打开 H5

### 终端 Profile

新建终端时可选用：`docker:deps`、`user-rpc`、`match-rpc`、`game-rpc`、`gateway-api`、`run-all`。

### 改运营参数

编辑 [`configs/local/settings.json`](configs/local/settings.json) 中的 `gameTable`（含 `bot_fill_after_sec`、`bot_join_interval_sec` 等），然后运行 **`dev:sync-game-config`**（或任意带 `dev:prepare` 的任务）。

## 文档索引

| 文档 | 内容 |
|------|------|
| [docs/architecture.md](docs/architecture.md) | go-zero 分层、`app`/`pkg`/`rpc` 约定、服务边界 |
| [docs/design.md](docs/design.md) | 玩法总览；各模块含行为 + 存储设计 |
| [docs/database.md](docs/database.md) | 存储设计索引（跳转各模块锚点） |
| [docs/api.md](docs/api.md) | HTTP / WS 接口与鉴权时序 |
| [docs/protocol.md](docs/protocol.md) | CMD 信封、命令字、data 字段、错误码 |
| [docs/discovery.md](docs/discovery.md) | etcd 注册发现、房间亲和、直连模式 |
| [docs/config.md](docs/config.md) | 热更新字段与快照策略 |
| [docs/deploy.md](docs/deploy.md) | 启动、扩容、运维、FAQ |

## 端口

| 服务 | 端口 |
|------|------|
| gateway-api | 8890 |
| user-rpc | 9001 |
| match-rpc | 9002 |
| game-rpc | 9003 |
| redis | 6379 |
| etcd | 2379 |
