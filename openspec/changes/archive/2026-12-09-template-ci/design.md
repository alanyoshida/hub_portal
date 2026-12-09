# Design

## Context

O template é independente de stack: o sistema pode ser escrito em qualquer linguagem. O `hub/pipeline.sh` testa o modelo (Docker, `openfga/cli`), roda a conformidade (o `hub-conformance` do `PATH` ou a imagem publicada, com `--network host`), registra e publica (`curl`, `jq`). A conformidade precisa do sistema no ar na porta de `upstream` do `hub/hub-dev.yaml`, com `HUB_ROUTE`, `HUB_JWKS_URL`, `HUB_AUTHZ_URL` e `HUB_RUNTIME_CREDENTIAL`. Os sistemas já precisam de uma imagem para ir ao cluster.

## Goals / Non-Goals

**Goals:**
- Todo repositório criado do template ter CI que testa o modelo e roda a conformidade, sem escrever nada específico do Hub.
- O registro e a publicação do modelo acontecerem sozinhos na `main` quando o repositório estiver ligado a um Hub.

**Non-Goals:**
- Publicar a imagem do sistema ou implantá-lo: cada time tem o seu registro e o seu deploy.
- Rodar os testes próprios do sistema: o time acrescenta os dele ao workflow ou a outro.

## Decisions

### O sistema sobe pela imagem do `Dockerfile` da raiz

Para não depender da stack, o workflow constrói o `Dockerfile` da raiz e roda o container com `--network host`, a mesma rede que as ferramentas usam: o sistema serve na porta do `upstream` e alcança as chaves e a API de autorização em `localhost`. As variáveis vêm de `hub/hub-dev.yaml` (`route`, `credential`, `authz_listen`), então o que roda na CI é o que roda na máquina. `HUB_SYSTEM_IMAGE` usa uma imagem já construída, para times que constroem em outro lugar e para o teste do template no Hub, que usa a imagem do exemplo.

Alternativa considerada: um script `hub/start.sh` que o time escreve para subir o sistema. Exige escrever algo, quando a imagem já existe para o deploy.

### O passo mora no `pipeline.sh`

`conformance-image` fica no `hub/pipeline.sh`, que o time não edita, e não só no workflow: roda igual na máquina e em qualquer CI, e o Hub o testa no `template-check.sh`. O workflow só chama o script.

### Registro só na `main`, só com o Hub configurado

O job de registro roda num push na `main`, depois do contrato passar. `HUB_URL` e `HUB_INTERNAL_ADDRESS` são variáveis do repositório; `HUB_REGISTRATION_KEY` é segredo. Sem `HUB_URL` ou sem a chave, o job escreve um aviso e termina bem, para o repositório criado do template passar antes de alguém pedir a chave a um admin. `HUB_RUNNER` escolhe o runner, já que um Hub interno não é alcançável dos runners do GitHub.

### Sem `Dockerfile`, a conformidade é pulada com aviso

Um repositório recém-criado ainda não tem sistema. O workflow mostra um aviso (`::warning::`) e não falha; os testes do modelo rodam do mesmo jeito.

## Risks / Trade-offs

- [O sistema não serve na porta do `upstream` dentro do container] → A conformidade falha ao esperar o sistema e o passo mostra a saída dele; o `AGENTS.md` diz que a imagem precisa servir na porta do `upstream`.
- [Um time remove o `Dockerfile` e a conformidade some sem falhar] → O aviso aparece em toda execução; o Hub ainda recusa o registro de modelo inválido e a revisão do admin continua.
