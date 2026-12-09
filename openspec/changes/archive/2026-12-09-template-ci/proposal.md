# Proposal

## Why

O template traz o passo de pipeline (`hub/pipeline.sh`), mas nada que o rode. A Agenda Clínica, o primeiro sistema criado a partir dele, foi publicada no GitHub sem CI: os testes do modelo e a conformidade só rodam quando alguém executa `make pipeline` na própria máquina, e o registro no Hub depende de alguém lembrar de fazê-lo. Todo sistema criado do template herda a mesma lacuna.

## What Changes

- O template ganha `.github/workflows/hub.yml`. Em todo push e pull request, ele testa o modelo de permissões, constrói a imagem do sistema a partir do `Dockerfile` da raiz, sobe o container com as variáveis do Hub local e roda a conformidade. Num push na `main`, registra o sistema e publica o modelo quando o repositório tem `HUB_URL` (variável) e `HUB_REGISTRATION_KEY` (segredo); sem eles, avisa e não falha.
- `hub/pipeline.sh` ganha o passo `conformance-image`, que sobe o sistema a partir da imagem (a do `Dockerfile` da raiz ou `HUB_SYSTEM_IMAGE`) com as variáveis lidas de `hub/hub-dev.yaml`, roda a conformidade, mostra a saída do sistema se algo falhar e remove o container.
- Sem `Dockerfile` na raiz, o workflow avisa que a conformidade não rodou, para que o repositório recém-criado do template já passe.
- O runner do registro pode ser escolhido pela variável `HUB_RUNNER`, para quando o Hub só é alcançável de dentro da rede.
- `AGENTS.md` e `README.md` do template explicam o workflow e o que ele espera do sistema (um `Dockerfile` que sirva na porta do `upstream`).
- No Hub: `make lint` passa o `actionlint` também no workflow do template, e o teste do template roda a conformidade pelo `conformance-image`, com a imagem do sistema de exemplo.

## Capabilities

### New Capabilities

Nenhuma.

### Modified Capabilities

- `contract-kit`: novo requisito "CI do template".

## Impact

- `templates/hub-system/.github/workflows/hub.yml`, `templates/hub-system/hub/pipeline.sh`, `AGENTS.md` e `README.md` do template.
- `Makefile` (lint) e `scripts/template-check.sh` do Hub.
- Republicação do template e sincronização da Agenda Clínica, que passa a ter CI.
