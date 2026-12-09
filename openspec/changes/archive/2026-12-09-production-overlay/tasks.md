# Tasks

## 1. Imagens

- [x] 1.1 Publicar `hub-gateway` e `hub-admin` no GHCR (main, `sha-<commit>`, `v*`; amd64 e arm64) num workflow, e verificar com `actionlint` e com a execução na `main`

## 2. Overlay

- [x] 2.1 Criar `deploy/k8s/prod` (ConfigMaps, Ingress com TLS, `HUB_OPENFGA_TOKEN` do Secret, PodDisruptionBudget do gateway, imagens do GHCR) e trocar o curinga de exemplo da base para outro site, e verificar com `kubectl kustomize deploy/k8s/prod` e `kubectl apply --dry-run=client`
- [x] 2.2 Escrever o teste que renderiza o overlay e confere as regras de produção, falhando na CI sem `kubectl`, e verificar que ele passa com o overlay e falha com cada regra quebrada

## 3. Documentação

- [x] 3.1 Escrever a seção de produção em `docs/development.md` (o que o ambiente fornece, versão das imagens, Ingress e SSE) e atualizar `docs/architecture.md`, e verificar com `npm run build` do site
- [x] 3.2 Rodar `make lint`, `make test` e `./scripts/kind-check.sh`, e verificar que todos passam
