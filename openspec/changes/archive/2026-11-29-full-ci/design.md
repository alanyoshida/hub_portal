# Design

## Context

As verificações já existem como comandos locais: `make up`, `make test`, `make e2e`, `make example-test`, `make kind-up`, `make kind-example` e `scripts/kind-check.sh`. Os runners `ubuntu-latest` do GitHub têm Docker com Compose, `kind`, `kubectl`, `jq` e `curl`. O workflow `tools.yml` testa só os pacotes sem serviços e publica as imagens das ferramentas.

## Goals / Non-Goals

**Goals:**
- Rodar na CI os mesmos comandos que rodam localmente, sem um segundo jeito de testar.
- Jobs independentes, em paralelo, para que uma falha aponte a área e o tempo total seja o do job mais lento.
- Logs úteis em falha, sem precisar reproduzir localmente para começar a investigar.

**Non-Goals:**
- Publicar imagens do gateway e do admin ou implantar em algum ambiente (fica para a etapa de produção).
- Mudar `tools.yml`: a publicação das ferramentas continua lá, com o próprio teste rápido.
- Proteção de branch obrigatória no GitHub (decisão do dono do repositório).

## Decisions

- **Um workflow `ci.yml` com cinco jobs** (`static`, `web`, `go`, `example`, `kind`), sem dependências entre eles. Alternativa: um job só, sequencial; descartada porque o kind sozinho leva vários minutos e a falha ficaria menos legível.
- **`make up` no runner em vez de `services:` do Actions.** O ambiente local já sobe Postgres, Keycloak com o realm importado, o banco do OpenFGA, as migrações e o OpenFGA com healthchecks e `--wait`; repetir isso em `services:` criaria uma segunda definição que divergiria.
- **A web é compilada no job `go`** antes do e2e, porque o admin serve `web/dist`; o job `web` continua existindo para dar o sinal de TypeScript isolado e rápido.
- **`kind-up.sh --no-forward`**: o script hoje termina num port-forward bloqueante para o navegador. Com a flag ele para depois do rollout. O cluster é criado pelo próprio script, com o `kind` do runner, para usar o mesmo nome e o mesmo caminho do desenvolvimento.
- **`openspec validate --specs` com a mesma versão da CLI usada localmente** (`@fission-ai/openspec@1.15.0` via `npx`), para que a validação não mude de comportamento por atualização da CLI.
- **`actionlint` pela imagem oficial** (`rhysd/actionlint`), em `make lint` e na CI, sem instalar nada no runner.
- **Concorrência**: grupo por workflow e ref, cancelando execuções antigas só em pull requests; envios ao `main` sempre terminam.

## Risks / Trade-offs

- [Tempo do job kind, com build de duas imagens e Keycloak] → cache de módulos do Go pelo `setup-go`; o job roda em paralelo com os outros e tem `timeout-minutes`.
- [Instabilidade de rede ao baixar imagens] → os scripts já esperam com `rollout status` e timeouts; uma falha intermitente aparece com os logs dos pods para diagnóstico.
- [Portas fixas (18000, 18001, 8080, 18400, 18402)] → cada job roda num runner próprio, sem disputa de portas.
