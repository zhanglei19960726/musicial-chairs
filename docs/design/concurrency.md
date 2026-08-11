# 并发设计

> 返回 [设计总览](../design.md) · 相关：[room](room.md) · [match](match.md) · [discovery](../discovery.md)

抢凳是并发核心场景，采用「房间亲和 + Actor 串行」两层保障。

## 分层

| 层级 | 方案 | 存储 |
|------|------|------|
| 跨实例 | 房间亲和 | `mc:room:node:{roomId}` → `RoomNodeRecord`（pb） |
| 单房间 | Actor `inbox` 串行 | 内存 stools / phase / alive |
| 定时器 | 只投 inbox，禁止直接改 stools | — |
| 匹配 | `SET NX` 短锁 + List/ZSet；进程内 `scheduleForm` 合并 | `mc:match:form_lock` → `FormLockRecord`（pb，EX 10s） |

## 存储设计

Value 为 protobuf，见 [`storage.proto`](../../rpc/proto/storage.proto)。

| Key | Redis 类型 | Protobuf | 读写方 |
|-----|------------|----------|--------|
| `mc:room:node:{roomId}` | String | `RoomNodeRecord`（`advertise_addr` + `node_id`） | game 写；gateway 抢凳读 `advertise_addr` |
| `mc:match:form_lock` | String | `FormLockRecord`（`token`） | match 凑房互斥，EX ≈10s；抢锁失败短重试 |

房间内存结构与 phase 见 [room.md#存储设计](room.md#存储设计)；匹配队列与连开多房见 [match.md#凑房流程tryformroom](match.md#凑房流程tryformroom)。

## 职责

- **跨实例**：开房时写入 `AdvertiseAddr`；gateway 抢凳读 Key 直连，不走 etcd 随机负载。
- **单房间**：Grab / Tick / Settle 按 inbox 到达顺序处理，先到先得无需分布式锁。
- **定时器**：消除定时器与请求处理之间的竞态。
- **匹配**：多 match 实例靠 `form_lock` 互斥；单实例用 `scheduleForm` 合并并发入队触发，持锁可连开多房；抢不到锁则短退避重试；**无 Lua**。

## 配置与运维注意

| 项 | 位置 | 说明 |
|----|------|------|
| `AdvertiseAddr` | `app/game-rpc/etc/game.yaml` | 必须是对端可拨号地址，勿写 `0.0.0.0` |
| `NodeID` | 同上 | 写入 `RoomNodeRecord.node_id`，便于排查 |
| `DataRedis` | 各服务 yaml | 亲和与推送依赖同一 Redis |
| `GatewayID` | gateway yaml | 决定 `mc:push:gw:{id}` 订阅 |

房间 phase 细节见 [room.md](room.md)；亲和时序见 [discovery.md](../discovery.md)。
