# Tasks

## 1. Gateway

- [x] 1.1 Dar ao filtro de origem os caminhos isentos como parâmetro e aplicá-lo a toda a origem de um sistema, antes da sessão e do encaminhamento, e verificar com testes do gateway: escrita `same-site`, `cross-site` e com `Origin` de outro sistema recusadas sem chegar ao sistema, `same-origin` e sem cabeçalhos encaminhadas, `GET` de outra origem encaminhado, e os testes atuais do Hub e de `/_hub/` passando

## 2. Contrato e documentação

- [x] 2.1 Atualizar o `AGENTS.md` do template (o gateway recusa as escritas de outra origem; o filtro do sistema é defesa a mais), `docs/architecture.md` e `docs/hub-menu.md`, e verificar com `grep` que nenhum texto diz que o filtro dos caminhos do sistema é só do sistema

## 3. Ponta a ponta

- [x] 3.1 Acrescentar ao teste de isolamento a escrita forjada num caminho do sistema, e verificar com `make e2e`, `make test`, `make lint` e `./scripts/kind-check.sh`
