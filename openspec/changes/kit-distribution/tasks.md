# Tasks

## 1. Ferramentas publicadas

- [ ] 1.1 Fazer o `Dockerfile` compilar de forma cruzada (`BUILDPLATFORM`, `TARGETOS`, `TARGETARCH`) e verificar construindo os alvos das ferramentas para amd64 e arm64 com Buildx
- [ ] 1.2 Criar `.github/workflows/tools.yml` (testes sem serviços, build e publicação no GHCR com as etiquetas `main`, `sha-` e de versão) e verificar a sintaxe com `actionlint` ou, sem ele, revisando o YAML contra a documentação
- [ ] 1.3 Documentar no README do Hub como obter as ferramentas (imagens e `go install`) e verificar que `go install ./cmd/hub-dev-gateway ./cmd/hub-conformance` funciona a partir do módulo

## 2. Template independente do Hub

- [ ] 2.1 Fazer o `Makefile` e o `hub/pipeline.sh` do template usarem o binário do `PATH` ou a imagem publicada, com `HUB_TOOLS_VERSION`, e copiar o `pipeline.sh` para o exemplo; verificar com `make example-test` e rodando `make dev` do template sem os binários no `PATH`, com as imagens locais
- [ ] 2.2 Trocar no `AGENTS.md` e no `README.md` do template as referências à documentação do Hub por links públicos, e verificar com o teste do template
- [ ] 2.3 Criar `scripts/publish-template.sh` e verificar exportando para um repositório git local de teste

## 3. Publicação

- [ ] 3.1 Enviar ao `main`, acompanhar o workflow até publicar as duas imagens e verificar baixando-as do GHCR
- [ ] 3.2 Publicar `alanyoshida/hub-system-template` marcado como template e verificar no GitHub

## 4. Piloto

- [ ] 4.1 Criar o repositório local do piloto a partir do template publicado e pedir a um agente isolado o sistema Agenda Clínica, e verificar que `make conformance` passa no repositório dele
- [ ] 4.2 Implantar a Agenda Clínica no kind pelo caminho de um time (pipeline, aprovação, roles, credencial) e verificar no navegador o sistema com o menu, a regra por clínica e a notificação
- [ ] 4.3 Corrigir no template cada lacuna que o piloto encontrar e verificar com `make example-test`

## Workflow follow-up

- Arquivar a mudança e sincronizar as specs.
