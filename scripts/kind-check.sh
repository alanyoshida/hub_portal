#!/usr/bin/env bash
# Checks the Hub running in the kind cluster (make kind-up, make kind-example):
#  1. the admin and the example system are not reachable from pods that are
#     not the gateway;
#  2. a session created on one gateway replica is accepted by the other;
#  3. the authorization API (hub-authz) is reachable from any namespace;
#  4. the example system works end to end through the Hub, at its own
#     origin, with its clinic rule, and a revoked runtime credential stops
#     working at once;
#  5. the systems' origins are isolated from the Hub and from each other.
set -euo pipefail
cd "$(dirname "$0")/.."
ctx=kind-hub-portal
k() { kubectl --context "$ctx" "$@"; }

echo "== admin e sistema de exemplo bloqueados para quem não é o gateway"
for target in hub-admin.hub.svc:18001 cadastro-pets.pets.svc:8080; do
  for ns in hub default; do
    if k -n "$ns" run "probe-$RANDOM" --rm -i --restart=Never --quiet --image=curlimages/curl:8.11.1 -- \
        curl -s -m 5 -o /dev/null -w '%{http_code}' "http://$target/healthz"; then
      echo " <- namespace $ns alcançou $target: FALHA"
      exit 1
    fi
    echo "namespace $ns: sem acesso a $target (ok)"
  done
done

echo "== api de autorização alcançável de dentro do cluster"
for ns in default pets; do
  code=$(k -n "$ns" run "probe-$RANDOM" --rm -i --restart=Never --quiet --image=curlimages/curl:8.11.1 -- \
    curl -s -m 5 -o /dev/null -w '%{http_code}' http://hub-authz.hub.svc:18002/_hub/healthz || true)
  if [ "$code" != "204" ]; then
    echo "namespace $ns não alcançou hub-authz ($code): FALHA"
    exit 1
  fi
  echo "namespace $ns: alcança hub-authz (ok)"
done

echo "== sessão entre réplicas"
pods=($(k -n hub get pods -l app.kubernetes.io/name=hub-gateway -o jsonpath='{.items[*].metadata.name}'))
if [ "${#pods[@]}" -lt 2 ]; then
  echo "esperava duas réplicas do gateway, há ${#pods[@]}"
  exit 1
fi
# Called directly, not through k(), so $! is the kubectl process itself.
kubectl --context "$ctx" -n hub-deps port-forward svc/keycloak 18280:8080 >/dev/null 2>&1 &
pf1=$!
kubectl --context "$ctx" -n hub port-forward "pod/${pods[0]}" 18300:18000 >/dev/null 2>&1 &
pf2=$!
kubectl --context "$ctx" -n hub port-forward "pod/${pods[1]}" 18301:18000 >/dev/null 2>&1 &
pf3=$!
kubectl --context "$ctx" -n hub port-forward svc/hub-authz 18302:18002 >/dev/null 2>&1 &
pf4=$!
trap 'kill $pf1 $pf2 $pf3 $pf4 2>/dev/null || true' EXIT
for _ in $(seq 1 50); do
  curl -sf -o /dev/null http://localhost:18300/_hub/healthz && curl -sf -o /dev/null http://localhost:18301/_hub/healthz &&
    curl -sf -o /dev/null http://localhost:18280/realms/hub && curl -sf -o /dev/null http://localhost:18302/_hub/healthz && break
  sleep 0.2
done

HUB_E2E_URL=http://localhost:18300 HUB_E2E_SYSTEMS_URL='http://{rota}.localhost:18300' HUB_E2E_SECOND_URL=http://localhost:18301 \
  HUB_E2E_KEYCLOAK_URL=http://localhost:18280 HUB_E2E_AUTHZ_URL=http://localhost:18302 HUB_E2E_KUBE_CONTEXT="$ctx" HUB_E2E_EXAMPLE=1 \
  go test -tags e2e -count=1 -run 'TestSessionWorksOnEveryReplica|TestRealmUsersGetTheirProfiles|TestExample|TestRuntimeCredentialRevocation|TestNotificationsEndToEnd|TestSystemOriginsAreIsolated|TestMenuShowsOnlyThisSystem' -v ./e2e/... |
  grep -E '^(=== RUN|--- |ok|FAIL|PASS|panic|\s+\w+_test\.go:)'
