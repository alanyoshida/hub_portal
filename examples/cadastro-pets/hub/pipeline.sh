#!/usr/bin/env bash
# Pipeline step of a system behind the Hub. The same script serves every
# system: what changes is in the files next to it.
#
#   ./hub/pipeline.sh model-test    tests the permission model (authz/model.fga.yaml)
#   ./hub/pipeline.sh conformance   runs hub-conformance against the running system
#   ./hub/pipeline.sh conformance-image
#                                   builds the system from the Dockerfile at the
#                                   repository root (or uses HUB_SYSTEM_IMAGE),
#                                   runs it with the local Hub's variables and
#                                   runs conformance against it (what CI does)
#   ./hub/pipeline.sh register      registers or updates the system (registration.json)
#   ./hub/pipeline.sh publish       publishes the permission model (authz/model.fga)
#   ./hub/pipeline.sh all           the four steps, in this order
#
# register and publish need HUB_URL and HUB_REGISTRATION_KEY, the key a Hub
# admin issued for this system. HUB_INTERNAL_ADDRESS overrides the address in
# registration.json. conformance needs the system running with the variables
# hub-conformance prints in its help; it uses HUB_CONFORMANCE, or
# hub-conformance from PATH, or else the published image
# (${HUB_TOOLS_IMAGES-ghcr.io/alanyoshida/}hub-conformance:${HUB_TOOLS_VERSION:-main}).
set -euo pipefail
cd "$(dirname "$0")"

model_test() {
  echo "== testes do modelo de permissões"
  docker run --rm -v "$PWD/authz:/authz:ro" -w /authz openfga/cli:v0.9.0 model test --tests model.fga.yaml
}

conformance() {
  echo "== conformidade com o Hub"
  if [[ -n "${HUB_CONFORMANCE:-}" ]]; then
    "$HUB_CONFORMANCE" -config conformance.yaml
  elif command -v hub-conformance >/dev/null; then
    hub-conformance -config conformance.yaml
  elif command -v docker >/dev/null; then
    docker run --rm --init --network host -v "$PWD:$PWD:ro" \
      "${HUB_TOOLS_IMAGES-ghcr.io/alanyoshida/}hub-conformance:${HUB_TOOLS_VERSION:-main}" -config "$PWD/conformance.yaml"
  else
    echo "hub-conformance não encontrado: instale com go install github.com/alanyoshida/hub_portal/cmd/hub-conformance@main ou instale o Docker" >&2
    exit 2
  fi
}

# hub_dev reads a top-level value of hub-dev.yaml.
hub_dev() {
  sed -n "s/^$1:[[:space:]]*//p" hub-dev.yaml | head -n1 | sed 's/[[:space:]]*#.*$//; s/^["'\'']//; s/["'\'']$//'
}

conformance_image() {
  local route credential listen port image name
  route="$(hub_dev route)"
  credential="$(hub_dev credential)"
  listen="$(hub_dev authz_listen)"
  port="${listen:-:18402}"
  port="${port##*:}"
  image="${HUB_SYSTEM_IMAGE:-}"
  if [[ -z "$image" ]]; then
    if [[ ! -f ../Dockerfile ]]; then
      echo "sem Dockerfile na raiz do repositório: crie um que sirva o sistema na porta do upstream de hub/hub-dev.yaml, ou defina HUB_SYSTEM_IMAGE" >&2
      exit 2
    fi
    image="hub-system-$route:ci"
    echo "== imagem do sistema"
    docker build -q -t "$image" .. >/dev/null
  fi
  name="hub-system-$route-$$"
  echo "== sistema no ar ($image)"
  docker run -d --name "$name" --network host \
    -e HUB_ROUTE="$route" \
    -e HUB_JWKS_URL="http://localhost:$port/_hub/.well-known/jwks.json" \
    -e HUB_AUTHZ_URL="http://localhost:$port" \
    -e HUB_RUNTIME_CREDENTIAL="${credential:-hubrt_local}" \
    "$image" >/dev/null
  # shellcheck disable=SC2064 # name is fixed now
  trap "status=\$?; if (( status != 0 )); then echo '== saída do sistema' >&2; docker logs '$name' >&2 || true; fi; docker rm -f '$name' >/dev/null 2>&1 || true" EXIT
  conformance
}

need_hub() {
  : "${HUB_URL:?defina HUB_URL, o endereço do Hub}"
  : "${HUB_REGISTRATION_KEY:?defina HUB_REGISTRATION_KEY, a chave de registro emitida no Hub}"
}

hub_put() {
  curl -sS --fail-with-body -X PUT "$HUB_URL$1" \
    -H "Authorization: Bearer $HUB_REGISTRATION_KEY" \
    -H "Content-Type: application/json" \
    --data @-
  echo
}

register() {
  need_hub
  echo "== registro"
  if [[ -n "${HUB_INTERNAL_ADDRESS:-}" ]]; then
    jq --arg address "$HUB_INTERNAL_ADDRESS" '.internal_address = $address' registration.json
  else
    cat registration.json
  fi | hub_put /api/registration/system
}

publish() {
  need_hub
  echo "== modelo de permissões"
  jq -n --rawfile module authz/model.fga '{module: $module}' | hub_put /api/registration/system/permissions
}

case "${1:-all}" in
  model-test) model_test ;;
  conformance) conformance ;;
  conformance-image) conformance_image ;;
  register) register ;;
  publish) publish ;;
  all) model_test && conformance && register && publish ;;
  *) echo "uso: $0 [model-test|conformance|conformance-image|register|publish|all]" >&2; exit 2 ;;
esac
