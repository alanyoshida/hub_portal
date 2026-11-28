#!/usr/bin/env bash
# Publishes templates/hub-system to its own repository, marked as a template
# on GitHub, so teams start systems with "Use this template". Each run makes
# one commit with the Hub commit it came from; nothing changes when the
# template did not.
#
#   ./scripts/publish-template.sh [owner/name]     (default alanyoshida/hub-system-template)
#
# TEMPLATE_REMOTE pushes to another git remote instead (a path or URL), without
# touching GitHub; tests use it.
set -euo pipefail
cd "$(dirname "$0")/.."

repo="${1:-alanyoshida/hub-system-template}"
src="$PWD/templates/hub-system"
origin="$(git rev-parse --short HEAD)"
if [[ -n "$(git status --porcelain -- templates/hub-system)" ]]; then
  echo "templates/hub-system tem mudanças sem commit; faça o commit antes de publicar" >&2
  exit 1
fi

git_gh() { git -c credential.helper= -c 'credential.helper=!gh auth git-credential' "$@"; }

if [[ -n "${TEMPLATE_REMOTE:-}" ]]; then
  remote="$TEMPLATE_REMOTE"
else
  remote="https://github.com/$repo.git"
  if ! gh repo view "$repo" >/dev/null 2>&1; then
    gh repo create "$repo" --public \
      --description "Template para sistemas atrás do Hub: contrato, Hub local, conformidade e pipeline"
  fi
  gh repo edit "$repo" --template >/dev/null
fi

work="$(mktemp -d)"
trap '[[ -n "$work" && -d "$work" ]] && rm -rf -- "$work"' EXIT
git init -q -b main "$work"
git -C "$work" remote add origin "$remote"
if git_gh -C "$work" fetch -q origin main 2>/dev/null; then
  git -C "$work" reset -q --hard FETCH_HEAD
fi

# Replace everything but .git with the template.
find "$work" -mindepth 1 -maxdepth 1 ! -name .git -exec rm -rf -- {} +
cp -R "$src/." "$work/"
chmod +x "$work/hub/pipeline.sh"

git -C "$work" add -A
if git -C "$work" diff --cached --quiet; then
  echo "o template publicado já está igual a templates/hub-system ($origin)"
  exit 0
fi
git -C "$work" -c user.name="$(git config user.name)" -c user.email="$(git config user.email)" \
  commit -q -m "Sincroniza com hub_portal $origin"
git_gh -C "$work" push -q origin HEAD:main
echo "template publicado em $remote a partir de hub_portal $origin"
