# 配置热更新

> 返回 [README](../README.md) · 相关：[design](design.md) · [deploy](deploy.md)

## 机制

1. `match-rpc` / `game-rpc` 启动时读取 `ConfigDir`（默认 `configs/deploy`，相对仓库根）。
2. [`pkg/configwatch`](../pkg/configwatch) 监听目录下 `.yaml` / `.yml` / `.bytes`。
3. 变更后 debounce（约 200ms）加载到 [`pkg/gameconf`](../pkg/gameconf) 内存 Store。
4. **已开房间**使用开房快照；**新匹配 / 新房间**用最新配置。

可对接 config-center：发布产物落到同一目录即可。

## 配置文件

仓库内实际文件 [`configs/deploy/game.yaml`](../configs/deploy/game.yaml)（演示用较快节奏，可按需修改）：

```yaml
game:
  room_size: 4
  round_countdown_sec: 2
  grab_window_sec: 4
  match_timeout_sec: 60
  fill_bots: true
  bot_fill_after_sec: 2
  bot_join_interval_sec: 3
  bot_grab_delay_ms: 400
```

若某字段缺失或非法，[`pkg/gameconf`](../pkg/gameconf/gameconf.go) 的 `Default()` 提供兜底默认值：

| 字段 | 兜底 | 含义 |
|------|------|------|
| `room_size` | 4（至少 2） | 开房人数 |
| `round_countdown_sec` | 3 | 开抢前倒计时（秒） |
| `grab_window_sec` | 5 | 抢凳窗口（秒） |
| `match_timeout_sec` | 60 | 匹配相关超时（预留） |
| `fill_bots` | true | 是否补机器人 |
| `bot_fill_after_sec` | 5 | 有真人后等待多久才开始补 bot |
| `bot_join_interval_sec` | 3 | 每个机器人加入的间隔（秒） |
| `bot_grab_delay_ms` | 800 | 机器人抢凳延迟基准；实际约 `[d, 2d]` |

凳子数不进配置：始终为「当前存活人数 - 1」。

各字段与 Redis / 行为对照见 [design.md#功能--key--配置](design.md#功能--key--配置)。

## 验证

1. 修改 `configs/deploy/game.yaml` 中 `bot_fill_after_sec` 并保存。
2. 观察 match/game 日志出现 `config updated` / `configwatch applied`。
3. 新开一局观察等待补 bot 的时间是否变化。
