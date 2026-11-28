#!/usr/bin/env bash
# Pipeline step of a system behind the Hub. The same script serves every
# system: what changes is in the files next to it.
#
#   ./hub/pipeline.sh model-test    tests the permission model (authz/model.fga.yaml)
#   ./hub/pipeline.sh conformance   runs hub-conformance against the running system
#   ./hub/pipeline.sh register      registers or updates the system (registration.json)
#   ./hub/pipeline.sh publish       publishes the permission model (authz/model.fga)
#   ./hub/pipeline.sh all           the four steps, in this order
#
# register and publish need HUB_URL and HUB_REGISTRATION_KEY, the key a Hub
# admin issued for this system. HUB_INTERNAL_ADDRESS overrides the address in
# registration.json. conformance needs the system running with the variables
# hub-conformance prints in its help, and hub-conformance in PATH (or
# HUB_CONFORMANCE pointing to it).
set -euo pipefail
cd "$(dirname "$0")"

model_test() {
  echo "== testes do modelo de permissões"
  docker run --rm -v "$PWD/authz:/authz:ro" -w /authz openfga/cli:v0.9.0 model test --tests model.fga.yaml
}

conformance() {
  echo "== conformidade com o Hub"
  local bin="${HUB_CONFORMANCE:-hub-conformance}"
  if ! command -v "$bin" >/dev/null; then
    echo "hub-conformance não encontrado: instale-o ou defina HUB_CONFORMANCE" >&2
    exit 2
  fi
  "$bin" -config conformance.yaml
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
  register) register ;;
  publish) publish ;;
  all) model_test && conformance && register && publish ;;
  *) echo "uso: $0 [model-test|conformance|register|publish|all]" >&2; exit 2 ;;
esac
