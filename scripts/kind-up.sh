#!/usr/bin/env bash
# Runs the Hub in a local kind cluster named hub-portal, with development
# Postgres and Keycloak, and port-forwards it for the browser:
#   Hub:      http://localhost:18300   (gateway)
#   Keycloak: http://localhost:18280
# Stop the port-forwards with Ctrl+C; remove the cluster with `make kind-down`.
# With --no-forward it stops once the Hub is rolled out, for scripts and CI.
set -euo pipefail
cd "$(dirname "$0")/.."

forward=1
case "${1:-}" in
  "") ;;
  --no-forward) forward=0 ;;
  *) echo "uso: $0 [--no-forward]" >&2; exit 2 ;;
esac

cluster=hub-portal
if ! kind get clusters | grep -qx "$cluster"; then
  kind create cluster --name "$cluster" --wait 120s
fi
ctx="kind-$cluster"
k() { kubectl --context "$ctx" "$@"; }

docker build --target gateway -t hub-gateway:dev .
docker build --target admin -t hub-admin:dev .
kind load docker-image --name "$cluster" hub-gateway:dev hub-admin:dev

key=$(mktemp)
trap 'rm -f "$key"' EXIT
go run ./cmd/gateway genkey >"$key"

k apply -f - <<EOF
apiVersion: v1
kind: Namespace
metadata: { name: hub }
---
apiVersion: v1
kind: Namespace
metadata: { name: hub-deps }
EOF
k -n hub-deps create configmap keycloak-realm --from-file=hub-realm.json=deploy/local/keycloak/hub-realm.json \
  --dry-run=client -o yaml | k apply -f -
k -n hub create secret generic hub-secrets \
  --from-literal=database-url='postgres://hub:hub@postgres.hub-deps.svc:5432/hub?sslmode=disable' \
  --from-literal=oidc-client-secret=hub-gateway-dev-secret \
  --dry-run=client -o yaml | k apply -f -
# Keep an existing key so sessions and tokens survive a redeploy.
if ! k -n hub get secret hub-signing-key >/dev/null 2>&1; then
  k -n hub create secret generic hub-signing-key --from-file=signing-key.pem="$key"
fi

k apply -k deploy/k8s/dev
k -n hub-deps rollout status deploy/postgres deploy/keycloak deploy/openfga --timeout=300s
k -n hub rollout restart deploy/hub-admin deploy/hub-gateway
k -n hub rollout status deploy/hub-admin deploy/hub-gateway --timeout=300s

if [ "$forward" = 0 ]; then
  echo "Hub implantado no cluster $cluster."
  exit 0
fi
echo "Hub em http://localhost:18300 e Keycloak em http://localhost:18280 (Ctrl+C encerra)."
kubectl --context "$ctx" -n hub-deps port-forward svc/keycloak 18280:8080 >/dev/null 2>&1 &
keycloak_pf=$!
trap 'rm -f "$key"; kill $keycloak_pf 2>/dev/null || true' EXIT
k -n hub port-forward svc/hub-gateway 18300:80
