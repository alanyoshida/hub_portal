#!/usr/bin/env bash
# Captures the portal screenshots used by the README and the site, from a
# fresh kind cluster with the example deployed:
#
#   kind delete cluster --name hub-portal   # if one exists
#   ./scripts/kind-up.sh --no-forward && make kind-example
#   ./scripts/screenshots.sh
#
# Fills the cluster with demonstration data (e2e/demo_test.go) and saves the
# screens to docs/assets/screens/. The data is made up; the screens are the
# real portal.
set -euo pipefail
cd "$(dirname "$0")/.."
ctx=kind-hub-portal

kubectl --context "$ctx" -n hub-deps port-forward svc/keycloak 18280:8080 >/dev/null 2>&1 &
pf1=$!
kubectl --context "$ctx" -n hub port-forward svc/hub-gateway 18300:80 >/dev/null 2>&1 &
pf2=$!
kubectl --context "$ctx" -n hub port-forward svc/hub-authz 18302:18002 >/dev/null 2>&1 &
pf3=$!
trap 'kill $pf1 $pf2 $pf3 2>/dev/null || true' EXIT
for _ in $(seq 1 50); do
  curl -sf -o /dev/null http://localhost:18300/_hub/healthz && curl -sf -o /dev/null http://localhost:18280/realms/hub &&
    curl -sf -o /dev/null http://localhost:18302/_hub/healthz && break
  sleep 0.2
done

if [[ "${SKIP_SEED:-}" != 1 ]]; then
  echo "== dados de demonstração"
  HUB_E2E_URL=http://localhost:18300 HUB_E2E_SYSTEMS_URL='http://{rota}.localhost:18300' HUB_E2E_KEYCLOAK_URL=http://localhost:18280 HUB_E2E_AUTHZ_URL=http://localhost:18302 \
    HUB_E2E_KUBE_CONTEXT="$ctx" HUB_E2E_EXAMPLE=1 \
    go test -tags 'e2e demo' -count=1 -run TestDemoSeed ./e2e/...
fi

echo "== telas"
(cd site && npm ci --silent && npx playwright install chromium >/dev/null &&
  HUB_URL=http://localhost:18300 SYSTEMS_URL='http://{rota}.localhost:18300' node scripts/screenshots.mjs ../docs/assets/screens)
