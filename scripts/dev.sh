#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

export PATH="$(go env GOPATH)/bin:$PATH"

echo "starting game..."
go run ./app/game-rpc -f app/game-rpc/etc/game.yaml &
sleep 1
echo "starting user..."
go run ./app/user-rpc -f app/user-rpc/etc/user.yaml &
sleep 1
echo "starting match..."
go run ./app/match-rpc -f app/match-rpc/etc/match.yaml &
sleep 1
echo "starting gateway..."
go run ./app/gateway-api -f app/gateway-api/etc/gateway.yaml &
wait
