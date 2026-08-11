#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

mkdir -p "$ROOT/.run"

echo "sync game config from configs/local/settings.json..."
"$ROOT/scripts/sync-game-config.sh"

echo "checking etcd/redis..."
if ! nc -z 127.0.0.1 2379 2>/dev/null; then
  echo "etcd not up on :2379 — start with: docker compose -f deploy/docker-compose.yaml up -d"
  exit 1
fi
if ! nc -z 127.0.0.1 6379 2>/dev/null; then
  echo "redis not up on :6379 — start with: docker compose -f deploy/docker-compose.yaml up -d"
  exit 1
fi

start() {
  local name="$1"; shift
  echo "starting $name: $*"
  "$@" >"$ROOT/.run/$name.log" 2>&1 &
  echo $! >"$ROOT/.run/$name.pid"
}

start user go run ./app/user-rpc -f app/user-rpc/etc/user.yaml
sleep 1
start game go run ./app/game-rpc -f app/game-rpc/etc/game.yaml
sleep 1
start match go run ./app/match-rpc -f app/match-rpc/etc/match.yaml
sleep 2
start gateway go run ./app/gateway-api -f app/gateway-api/etc/gateway.yaml

echo "logs in .run/*.log (etcd discovery enabled)"
echo "open http://localhost:8890"
