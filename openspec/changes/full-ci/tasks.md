# Tasks

## 1. Preparação local

- [x] 1.1 Acrescentar `--no-forward` a `scripts/kind-up.sh` e verificar subindo o cluster com a flag e vendo o script terminar com os pods prontos
- [x] 1.2 Criar `make lint` (`gofmt`, `go vet` com e sem a tag `e2e`, `actionlint`, `openspec validate --specs`) e verificar que passa no código atual e falha com um arquivo desformatado

## 2. Workflow

- [x] 2.1 Criar `.github/workflows/ci.yml` com os jobs `static`, `web`, `go`, `example` e `kind`, gatilhos, concorrência e logs em falha, e verificar com `actionlint`
- [x] 2.2 Documentar a CI e o `make lint` no README

## 3. Verificação no GitHub

- [ ] 3.1 Enviar ao `main`, acompanhar a execução até todos os jobs passarem e corrigir o que só falhar no runner
