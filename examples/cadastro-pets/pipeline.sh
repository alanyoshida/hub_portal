#!/usr/bin/env bash
# Pipeline step of the example system: registers it in the Hub and publishes
# its permission model, with the registration key issued by a Hub admin.
#
#   HUB_URL=https://hub.example HUB_REGISTRATION_KEY=hubk_... ./pipeline.sh
set -euo pipefail
cd "$(dirname "$0")"

: "${HUB_URL:?defina HUB_URL, o endereço do Hub}"
: "${HUB_REGISTRATION_KEY:?defina HUB_REGISTRATION_KEY, a chave de registro emitida no Hub}"
address="${PETS_INTERNAL_ADDRESS:-cadastro-pets.pets.svc.cluster.local:8080}"

hub_put() {
  curl -sS --fail-with-body -X PUT "$HUB_URL$1" \
    -H "Authorization: Bearer $HUB_REGISTRATION_KEY" \
    -H "Content-Type: application/json" \
    --data @-
  echo
}

echo "== registro"
jq -n --arg address "$address" '{
  name: "Cadastro de Pets",
  description: "Sistema de exemplo do Hub: cadastro dos pets atendidos.",
  route: "cadastro-pets",
  internal_address: $address
}' | hub_put /api/registration/system

echo "== modelo de permissões"
jq -n --rawfile module authz/model.fga '{module: $module}' | hub_put /api/registration/system/permissions
