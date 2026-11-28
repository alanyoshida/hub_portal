#!/usr/bin/env bash
# Builds the Hub, starts gateway and admin against the local environment
# (`make up`), runs the end-to-end tests and stops both services.
set -euo pipefail
cd "$(dirname "$0")/.."

set -a
. deploy/local/dev.env
set +a

# Each run starts from an empty database of its own, so results do not depend
# on earlier runs or on what was done by hand in the local environment.
compose="docker compose -f deploy/local/compose.yaml"
$compose exec -T postgres psql -q -U hub -d hub -c 'DROP DATABASE IF EXISTS hub_e2e WITH (FORCE)' -c 'CREATE DATABASE hub_e2e'
export HUB_DATABASE_URL="postgres://hub:hub@localhost:55432/hub_e2e?sslmode=disable"

make -s keys
go build -o bin/ ./cmd/...
./bin/admin migrate up

logs=$(mktemp -d)
./bin/admin serve >"$logs/admin.log" 2>&1 &
admin_pid=$!
./bin/gateway serve >"$logs/gateway.log" 2>&1 &
gateway_pid=$!
trap 'kill $gateway_pid $admin_pid 2>/dev/null || true; wait 2>/dev/null || true' EXIT

for _ in $(seq 1 50); do
  if curl -sf -o /dev/null http://localhost:18000/_hub/healthz && curl -sf -o /dev/null http://localhost:18001/healthz; then
    break
  fi
  sleep 0.2
done

if ! go test -tags e2e -count=1 "$@" ./e2e/...; then
  echo "--- gateway.log ---"; tail -n 50 "$logs/gateway.log"
  echo "--- admin.log ---"; tail -n 50 "$logs/admin.log"
  exit 1
fi
