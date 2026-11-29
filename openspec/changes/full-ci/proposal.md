# Proposal

## Why

A CI de hoje só testa e publica as ferramentas do kit (pacotes sem serviços). Todo o resto roda só na máquina de quem desenvolve: os testes de integração com Postgres e OpenFGA, os de ponta a ponta com Keycloak, o teste do exemplo e do template e a verificação no kind. Uma mudança no `main` pode quebrar o Hub sem ninguém ver, e a próxima etapa (isolamento de origem) mexe no gateway, no menu e no kind, justamente o que não tem rede de proteção.

## What Changes

- **Workflow de CI** (`.github/workflows/ci.yml`) a cada envio ao `main`, a cada pull request e sob demanda, com jobs independentes:
  - **Estático**: `gofmt`, `go vet` (também com a tag `e2e`), `actionlint` nos workflows e `openspec validate --specs`.
  - **Web**: `npm ci` e o build da aplicação (TypeScript e Vite).
  - **Go**: o ambiente local (`make up`) no runner, `go test ./...` e os testes de ponta a ponta (`make e2e`).
  - **Exemplo e template**: `make example-test`.
  - **Kind**: o Hub e o exemplo num cluster kind no runner e `scripts/kind-check.sh` (isolamento de rede, sessão entre réplicas, API de autorização, exemplo de ponta a ponta, revogação de credencial, notificações).
- Em falha, os jobs com serviços mostram os logs dos serviços e dos pods.
- `scripts/kind-up.sh --no-forward` sobe o cluster sem ficar preso no port-forward, para scripts e CI.
- `make lint` reúne as verificações estáticas para rodar igual na máquina local.
- O README documenta a CI e o `make lint`.

## Capabilities

### New Capabilities

- `continuous-integration`: o que a CI do Hub verifica, quando roda e o que mostra em falha.

### Modified Capabilities

Nenhuma.

## Impact

- Novo `.github/workflows/ci.yml`; `.github/workflows/tools.yml` continua responsável pela publicação das ferramentas.
- `scripts/kind-up.sh` ganha `--no-forward`; `Makefile` ganha `lint`.
- Nenhuma mudança no comportamento do Hub, do contrato ou do template.
