# Meu Sistema

Sistema atrás do Hub, criado a partir do repositório template `hub-system`.

O contrato com o Hub está em [AGENTS.md](AGENTS.md): validação do token, permissões gerais, regras por registro, notificações e o endereço próprio do sistema. Vale para pessoas e para agentes de LLM.

## Primeiros passos

1. Troque `meu-sistema` pela rota do sistema em `hub/registration.json`, `hub/authz/model.fga`, `hub/authz/model.fga.yaml`, `hub/hub-dev.yaml` e `hub/conformance.yaml`.
2. Declare as permissões e, se precisar, os tipos para regras por registro em `hub/authz/model.fga`, com testes em `hub/authz/model.fga.yaml`.
3. Escreva o sistema na stack que preferir, seguindo o `AGENTS.md`.
4. Declare as rotas em `hub/conformance.yaml`.

## Ferramentas

`hub-dev-gateway` (o Hub local) e `hub-conformance` (a suíte) vêm do [repositório do Hub](https://github.com/alanyoshida/hub_portal). O `Makefile` usa o que estiver no `PATH` e, na falta, as imagens publicadas no GitHub Container Registry, com Docker. Para instalar:

```bash
go install github.com/alanyoshida/hub_portal/cmd/hub-dev-gateway@main
```

```bash
go install github.com/alanyoshida/hub_portal/cmd/hub-conformance@main
```

`HUB_TOOLS_VERSION` escolhe a versão das imagens (padrão `main`; use uma tag do Hub, como `v1.0.0`, para fixar). As imagens rodam com `--network host`, para alcançar o sistema em `localhost`.

Os testes do modelo usam Docker (`openfga/cli`). O `hub/pipeline.sh` usa também `curl` e `jq` para registrar o sistema e publicar o modelo.

| Comando | O que faz |
|---------|-----------|
| `make model-test` | Testa o modelo de permissões |
| `make dev` | Sobe o Hub local em `http://localhost:18400` |
| `make conformance` | Verifica o contrato com o sistema rodando |
| `make pipeline` | Passo de pipeline completo |
| `./hub/pipeline.sh conformance-image` | Constrói a imagem pelo `Dockerfile` da raiz, sobe o sistema e roda a conformidade, como a CI |

A documentação do Hub para os times está em [docs/](https://github.com/alanyoshida/hub_portal/tree/main/docs): o formato de `hub-dev.yaml` e `conformance.yaml` em [contract-files.md](https://github.com/alanyoshida/hub_portal/blob/main/docs/contract-files.md) e a API de registro usada pelo pipeline em [registration-api.md](https://github.com/alanyoshida/hub_portal/blob/main/docs/registration-api.md). O nome em `module` no `hub/authz/model.fga` é livre; a rota é a de `hub/registration.json`.

## CI

O workflow `.github/workflows/hub.yml` já vem pronto. Em todo push e pull request, ele testa o modelo de permissões, constrói a imagem pelo `Dockerfile` da raiz (que precisa servir o sistema na porta de `upstream` do `hub/hub-dev.yaml`) e roda a conformidade contra ela. Num push na `main`, registra o sistema e publica o modelo no Hub. Configure em *Settings → Secrets and variables → Actions*:

| Nome | Tipo | Conteúdo |
|------|------|----------|
| `HUB_URL` | Variável | Endereço do Hub |
| `HUB_REGISTRATION_KEY` | Segredo | Chave de registro emitida por um admin do Hub |
| `HUB_INTERNAL_ADDRESS` | Variável, opcional | Substitui o endereço interno de `hub/registration.json` |
| `HUB_RUNNER` | Variável, opcional | Runner do registro, para um Hub que só é alcançável de dentro da rede (um runner próprio) |
| `HUB_TOOLS_VERSION` | Variável, opcional | Versão das ferramentas do Hub (padrão `main`) |

Sem `HUB_URL` ou sem a chave, a CI avisa que o registro não foi feito e passa; sem `Dockerfile`, avisa que a conformidade não rodou. Os testes do próprio sistema vão em outro workflow: o `hub.yml` é atualizado com o template.

## Pipeline

Em outra CI, o pipeline do sistema roda `hub/pipeline.sh all` depois de subir o sistema para a conformidade (ou `model-test`, `conformance-image`, `register` e `publish`, nessa ordem). O registro e a publicação do modelo usam:

| Variável | Conteúdo |
|----------|----------|
| `HUB_URL` | Endereço do Hub |
| `HUB_REGISTRATION_KEY` | Chave de registro emitida por um admin do Hub, guardada como segredo do pipeline |
| `HUB_INTERNAL_ADDRESS` | Opcional: substitui o endereço interno de `hub/registration.json` |

Depois do primeiro registro, um admin aprova o sistema no Hub e indica o grupo dono. O dono emite a credencial de execução na página de acesso do sistema, se ele usa regras por registro ou envia notificações, e a entrega ao deploy como Secret, na variável `HUB_RUNTIME_CREDENTIAL`.
