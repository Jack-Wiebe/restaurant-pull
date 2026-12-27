#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
api_addr="${API_ADDR:-127.0.0.1:8080}"
web_host="${WEB_HOST:-127.0.0.1}"
web_port="${WEB_PORT:-3000}"
tmpdir="$(mktemp -d)"

api_pid=""
web_pid=""

cleanup() {
  if [[ -n "$web_pid" ]]; then
    kill "$web_pid" 2>/dev/null || true
  fi
  if [[ -n "$api_pid" ]]; then
    kill "$api_pid" 2>/dev/null || true
  fi
  wait 2>/dev/null || true
  rm -rf "$tmpdir"
}
trap cleanup EXIT INT TERM

(cd "$root/services/api" && go build -o "$tmpdir/restaurant-pull-api" ./cmd/server)

(
  cd "$root/services/api"
  exec "$tmpdir/restaurant-pull-api" \
    -addr "$api_addr" \
    -fixtures ../../fixtures \
    -data data/submissions.json
) &
api_pid=$!

(
  cd "$root/web"
  export GO_API_URL="http://$api_addr"
  exec pnpm exec next dev -H "$web_host" -p "$web_port"
) &
web_pid=$!

echo "API: http://$api_addr"
echo "Web: http://$web_host:$web_port"

wait -n "$api_pid" "$web_pid"
