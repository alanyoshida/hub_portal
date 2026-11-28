#!/usr/bin/env bash
# Exports the system template (templates/hub-system) to a directory of its
# own, as a new git repository, ready to push as the template repository.
#
#   ./scripts/export-template.sh ../hub-system
set -euo pipefail
dest="${1:?uso: $0 <diretório de destino>}"
src="$(cd "$(dirname "$0")/.." && pwd)/templates/hub-system"

if [[ -e "$dest" && -n "$(ls -A "$dest" 2>/dev/null)" ]]; then
  echo "$dest já existe e não está vazio" >&2
  exit 1
fi
mkdir -p "$dest"
cp -R "$src/." "$dest/"
chmod +x "$dest/hub/pipeline.sh"
git -C "$dest" init -q -b main
git -C "$dest" add -A
echo "template exportado para $dest (repositório git iniciado, arquivos adicionados; faça o primeiro commit e publique)"
