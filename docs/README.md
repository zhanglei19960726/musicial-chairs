# 文档索引

本目录为抢凳子项目设计与运维文档，入口见仓库根 [README.md](../README.md)。

| 文档 | 说明 |
|------|------|
| [architecture.md](architecture.md) | go-zero 分层与目录约定 |
| [design.md](design.md) | 玩法总览与文档索引 |
| [design/sequences.md](design/sequences.md) | 分阶段端到端时序 |
| [design/match.md](design/match.md) | 匹配状态机、凑房、补 bot |
| [design/room.md](design/room.md) | 房间状态机、抢凳、退出登出 |
| [design/concurrency.md](design/concurrency.md) | 房间亲和与 Actor 并发 |
| [api.md](api.md) | HTTP / WS 与鉴权时序（含推送存储） |
| [database.md](database.md) | 存储设计索引（跳转各模块锚点） |
| [protocol.md](protocol.md) | CMD 与 data |
| [discovery.md](discovery.md) | etcd / 直连 / 房间亲和时序 |
| [config.md](config.md) | 热更新 |
| [deploy.md](deploy.md) | 启动、扩容、FAQ |
