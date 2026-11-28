# Proposal

## Why

O kit do contrato existe, mas só dentro do repositório do Hub: para usar o Hub local e a suíte de conformidade, um time precisa clonar o Hub e compilar as ferramentas, e o template só existe como uma pasta a exportar. Sem distribuição, nenhum time de fora consegue começar um sistema, e o contrato nunca foi testado por quem não conhece o Hub por dentro.

## What Changes

- **Ferramentas publicadas**: as imagens `hub-dev-gateway` e `hub-conformance` passam a ser publicadas no GitHub Container Registry (`ghcr.io/alanyoshida/...`), para amd64 e arm64, por um workflow a cada envio ao `main` e a cada tag de versão. As ferramentas também podem ser instaladas com `go install`.
- **Template publicado**: `templates/hub-system` passa a ser publicado no repositório `alanyoshida/hub-system-template`, marcado como template no GitHub, por um script que sincroniza o conteúdo.
- **Template sem depender do Hub**: o `Makefile` e o `pipeline.sh` do template usam as ferramentas instaladas ou, na falta delas, as imagens publicadas; as referências do `AGENTS.md` à documentação do Hub viram links públicos.
- **Piloto**: um agente que só conhece o template constrói o sistema Agenda Clínica; o resultado é verificado com a conformidade e no cluster kind, e o que faltou no contrato volta como correção do template.

## Capabilities

### New Capabilities

Nenhuma.

### Modified Capabilities

- `contract-kit`: as ferramentas e o template passam a ser distribuídos fora do repositório do Hub, e o template funciona só com o que foi publicado.

## Impact

- **Build**: `Dockerfile` com compilação cruzada para várias arquiteturas.
- **CI**: novo `.github/workflows/tools.yml` (testes das ferramentas, build e publicação das imagens).
- **Template**: `Makefile`, `hub/pipeline.sh`, `README.md` e `AGENTS.md` do template; o `pipeline.sh` do exemplo continua idêntico ao do template.
- **Scripts**: `scripts/publish-template.sh`.
- **Fora do repositório**: pacotes no GHCR, o repositório `alanyoshida/hub-system-template` e o repositório local do piloto.
