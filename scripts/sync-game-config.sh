#!/usr/bin/env bash
# 从 configs/local/settings.json 生成运营配置表与热更新 game.yaml
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

SETTINGS="${ROOT}/configs/local/settings.json"
if [[ ! -f "$SETTINGS" ]]; then
  echo "missing $SETTINGS" >&2
  exit 1
fi

python3 <<'PY'
import json
from datetime import datetime, timezone
from pathlib import Path

root = Path(".")
settings_path = root / "configs/local/settings.json"
settings = json.loads(settings_path.read_text(encoding="utf-8"))
table = settings["gameTable"]
deploy = settings["deploy"]

meta = {
    "version": settings.get("version", "1"),
    "env": settings.get("env", "local"),
    "description": "抢凳子运营配置表（由 settings.json 生成，勿手改）",
    "generatedAt": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
    "source": "configs/local/settings.json",
    "rows": [
        {"key": "room_size", "value": table["room_size"], "label": "开房人数", "unit": "人", "group": "匹配"},
        {"key": "match_timeout_sec", "value": table["match_timeout_sec"], "label": "匹配超时", "unit": "秒", "group": "匹配", "note": "预留字段"},
        {"key": "fill_bots", "value": table["fill_bots"], "label": "是否补机器人", "unit": "bool", "group": "匹配"},
        {"key": "bot_fill_after_sec", "value": table["bot_fill_after_sec"], "label": "补 bot 等待", "unit": "秒", "group": "匹配"},
        {"key": "bot_join_interval_sec", "value": table["bot_join_interval_sec"], "label": "机器人加入间隔", "unit": "秒", "group": "匹配"},
        {"key": "round_countdown_sec", "value": table["round_countdown_sec"], "label": "开抢倒计时", "unit": "秒", "group": "对局"},
        {"key": "grab_window_sec", "value": table["grab_window_sec"], "label": "抢凳窗口", "unit": "秒", "group": "对局"},
        {"key": "bot_grab_delay_ms", "value": table["bot_grab_delay_ms"], "label": "机器人抢凳延迟", "unit": "毫秒", "group": "对局", "note": "实际约 [d, 2d]"},
    ],
}

def yaml_bool(v: bool) -> str:
    return "true" if v else "false"

yaml_lines = ["game:"]
for key in [
    "room_size",
    "round_countdown_sec",
    "grab_window_sec",
    "match_timeout_sec",
    "fill_bots",
    "bot_fill_after_sec",
    "bot_join_interval_sec",
    "bot_grab_delay_ms",
]:
    val = table[key]
    if isinstance(val, bool):
        val = yaml_bool(val)
    yaml_lines.append(f"  {key}: {val}")

game_yaml = deploy["gameYaml"]
table_json = deploy["gameTableJson"]
Path(game_yaml).parent.mkdir(parents=True, exist_ok=True)
Path(game_yaml).write_text("\n".join(yaml_lines) + "\n", encoding="utf-8")
Path(table_json).parent.mkdir(parents=True, exist_ok=True)
Path(table_json).write_text(json.dumps(meta, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

print(f"wrote {game_yaml}")
print(f"wrote {table_json}")
PY
