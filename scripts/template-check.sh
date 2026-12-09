#!/usr/bin/env bash
# Checks the system template with the example system: exports the template,
# fills its contract files with the example's, and runs the template's model
# tests, the local Hub and the conformance suite through them against the
# running example, the last time from the example's image, as the template's
# CI does. Uses ports 8080, 18400 and 18402, and Docker.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
pids=()
cleanup() {
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  [[ -n "$tmp" && -d "$tmp" ]] && rm -rf -- "$tmp"
}
trap cleanup EXIT

for port in 8080 18400 18402; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
    echo "a porta $port está em uso; libere-a para o teste do template" >&2
    exit 1
  fi
done

echo "== compilar ferramentas e exemplo"
go build -o "$tmp/bin/" ./cmd/hub-dev-gateway ./cmd/hub-conformance ./examples/cadastro-pets

echo "== exportar o template e preencher com o exemplo"
./scripts/export-template.sh "$tmp/repo" >/dev/null
(cd templates/hub-system/hub && find . -type f) | while read -r f; do
  if [[ ! -f "examples/cadastro-pets/hub/$f" ]]; then
    echo "o exemplo não tem hub/${f#./}, que o template traz" >&2
    exit 1
  fi
done
cp -R examples/cadastro-pets/hub/. "$tmp/repo/hub/"

make -s -C "$tmp/repo" model-test

export HUB_ROUTE=cadastro-pets HUB_JWKS_URL=http://localhost:18402/_hub/.well-known/jwks.json \
  HUB_AUTHZ_URL=http://localhost:18402 HUB_RUNTIME_CREDENTIAL=hubrt_local PETS_ADDR=:8080

start_system() {
  "$tmp/bin/cadastro-pets" >"$tmp/pets.log" 2>&1 &
  system=$!
  pids+=("$system")
}

wait_for() { # url, expected status
  for _ in $(seq 1 100); do
    [[ "$(curl -s -o /dev/null -w '%{http_code}' "$1")" == "$2" ]] && return 0
    sleep 0.1
  done
  echo "$1 não respondeu $2" >&2
  cat "$tmp/pets.log" >&2
  exit 1
}

echo "== Hub local pelo template"
"$tmp/bin/hub-dev-gateway" -config "$tmp/repo/hub/hub-dev.yaml" >"$tmp/dev.log" 2>&1 &
dev=$!
pids+=("$dev")
start_system
wait_for http://localhost:8080/healthz 204
body="$(curl -sf -H 'X-Hub-Dev-Pessoa: carla' http://localhost:18400/api/pets)"
[[ "$body" == *'"editavel":true'* ]] || { echo "carla deveria editar pets da clínica dela: $body" >&2; exit 1; }
code="$(curl -s -o /dev/null -w '%{http_code}' -X PATCH -H 'X-Hub-Dev-Pessoa: carla' --data '{"nome":"Mia"}' http://localhost:18400/api/pets/2)"
[[ "$code" == 403 ]] || { echo "carla não edita pet de outra clínica, veio $code" >&2; exit 1; }
code="$(curl -s -o /dev/null -w '%{http_code}' -X PATCH -H 'X-Hub-Dev-Pessoa: davi' --data '{"nome":"Rex"}' http://localhost:18400/api/pets/1)"
[[ "$code" == 403 ]] || { echo "davi não tem pets_editar, veio $code" >&2; exit 1; }
echo "ok: o sistema roda atrás do Hub local com os arquivos do template"
kill "$system" "$dev"
wait "$system" "$dev" 2>/dev/null || true

echo "== conformidade pelo template, com o sistema na imagem (o que a CI do template faz)"
docker build -q -f examples/cadastro-pets/Dockerfile -t cadastro-pets:template-check . >/dev/null
HUB_SYSTEM_IMAGE=cadastro-pets:template-check HUB_CONFORMANCE="$tmp/bin/hub-conformance" \
  "$tmp/repo/hub/pipeline.sh" conformance-image
