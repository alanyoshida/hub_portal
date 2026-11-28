#!/usr/bin/env bash
# Checks the Hub running in the kind cluster (make kind-up, make kind-example):
#  1. the admin and the example system are not reachable from pods that are
#     not the gateway;
#  2. a session created on one gateway replica is accepted by the other;
#  3. the example system works end to end through the Hub.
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
trap 'kill $pf1 $pf2 $pf3 2>/dev/null || true' EXIT
for _ in $(seq 1 50); do
  curl -sf -o /dev/null http://localhost:18300/_hub/healthz && curl -sf -o /dev/null http://localhost:18301/_hub/healthz &&
    curl -sf -o /dev/null http://localhost:18280/realms/hub && break
  sleep 0.2
done

HUB_E2E_URL=http://localhost:18300 HUB_E2E_SECOND_URL=http://localhost:18301 HUB_E2E_KEYCLOAK_URL=http://localhost:18280 HUB_E2E_EXAMPLE=1 \
  go test -tags e2e -count=1 -run 'TestSessionWorksOnEveryReplica|TestRealmUsersGetTheirProfiles|TestExample' -v ./e2e/... | grep -E '^(=== RUN|--- |ok|FAIL|PASS|\s+example_test)'
