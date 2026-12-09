# Tasks

## 1. Passo de pipeline

- [x] 1.1 Acrescentar `conformance-image` ao `hub/pipeline.sh` do template (imagem do `Dockerfile` da raiz ou `HUB_SYSTEM_IMAGE`, variáveis de `hub/hub-dev.yaml`, saída do sistema na falha, container removido), e verificar rodando-o com a imagem da Agenda e com uma imagem que não sobe

## 2. Workflow

- [x] 2.1 Criar `templates/hub-system/.github/workflows/hub.yml` (contrato em todo push e PR, conformidade pulada com aviso sem `Dockerfile`, registro na `main` só com `HUB_URL` e a chave, runner em `HUB_RUNNER`) e incluí-lo no `actionlint` do `make lint`, e verificar com `make lint`
- [x] 2.2 Fazer o `scripts/template-check.sh` rodar a conformidade pelo `conformance-image` com a imagem do sistema de exemplo, e verificar com o teste do template

## 3. Documentação e publicação

- [x] 3.1 Explicar o workflow no `AGENTS.md` e no `README.md` do template e em `docs/development.md`, e verificar com grep
- [ ] 3.2 Republicar o template e sincronizar a Agenda Clínica, e verificar que a CI passa no `hub-system-template` (sem `Dockerfile`) e na Agenda (com a conformidade)
