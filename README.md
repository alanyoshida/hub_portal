# Hub

[![CI](https://img.shields.io/github/actions/workflow/status/alanyoshida/hub_portal/ci.yml?branch=main&style=flat-square&label=CI)](https://github.com/alanyoshida/hub_portal/actions/workflows/ci.yml)
[![Site](https://img.shields.io/github/actions/workflow/status/alanyoshida/hub_portal/pages.yml?branch=main&style=flat-square&label=site)](https://alanyoshida.github.io/hub_portal/)
[![Licença MIT](https://img.shields.io/badge/licen%C3%A7a-MIT-1f3fa6?style=flat-square)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/alanyoshida/hub_portal?style=flat-square&logo=go&logoColor=white)](go.mod)
[![React](https://img.shields.io/badge/React-19-1d1f24?style=flat-square&logo=react)](web/package.json)
[![Keycloak](https://img.shields.io/badge/login-Keycloak-1d1f24?style=flat-square&logo=keycloak)](https://www.keycloak.org)
[![OpenFGA](https://img.shields.io/badge/autoriza%C3%A7%C3%A3o-OpenFGA-1d1f24?style=flat-square)](https://openfga.dev)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-kustomize-1d1f24?style=flat-square&logo=kubernetes&logoColor=white)](deploy/k8s)

**Seu sistema não implementa login.** O Hub é a porta de entrada única dos sistemas internos: a pessoa entra uma vez pelo Keycloak, o Hub decide no OpenFGA quem entra em cada sistema e com quais permissões, e o sistema recebe a identidade num token assinado.

[Site e documentação](https://alanyoshida.github.io/hub_portal/) · [English](README.en.md) · [Repositório template](https://github.com/alanyoshida/hub-system-template)

![Tela de acesso de um sistema no Hub: roles com permissões do modelo, concedidas a grupos do AD](docs/assets/screens/acesso.png)

## Contrato como código

Cada sistema declara as permissões no próprio repositório, em `hub/authz/model.fga`, e o pipeline publica o modelo no Hub. O grupo dono do sistema monta roles com essas permissões no portal e as concede a grupos do AD. Antes de cada entrega, a suíte de conformidade prova que o sistema cumpre o contrato:

```
$ make conformance
ok     responde na raiz                   GET /
ok     permite o menu do Hub              GET /
ok     recusa sem token                   GET /api/pets
ok     recusa sem pets_ler                GET /api/pets
ok     atende com pets_ler                GET /api/pets
…
Todas as 37 verificações passaram.
```

O contrato fica no [`AGENTS.md`](templates/hub-system/AGENTS.md) do template, escrito para pessoas e para agentes de LLM. Um time escreve o sistema na stack que quiser, sem conhecer o Hub por dentro.

## Como um sistema entra no Hub

| Nº | Passo | Quem | O que acontece |
|----|-------|------|----------------|
| 0001 | Registro | Pipeline do sistema | Com a chave de registro, o pipeline registra o sistema e publica o modelo de permissões |
| 0002 | Aprovação | Admin do Hub | O admin aprova e indica o grupo dono, ou recusa com um motivo |
| 0003 | Acesso | Grupo dono | O dono monta roles e as concede a grupos do AD |
| 0004 | Entrada | Pessoa | A pessoa vê só os sistemas em que tem role; cada sistema abre no endereço próprio, entrando pelo Hub, e o gateway encaminha com o token de identidade |
| 0005 | Dentro do sistema | Gateway | O menu do Hub entra em cada página, com notificações e os outros sistemas da pessoa |

| Tela inicial | Menu do Hub dentro de um sistema |
|---|---|
| ![Tela inicial com os sistemas da pessoa](docs/assets/screens/inicio.png) | ![Menu do Hub aberto dentro do Cadastro de Pets](docs/assets/screens/menu.png) |
| **Livro de protocolo dos sistemas** | **Auditoria** |
| ![Tela de Sistemas com aprovação em linha](docs/assets/screens/aprovar.png) | ![Auditoria das mudanças administrativas](docs/assets/screens/auditoria.png) |

As telas são do portal de verdade, com dados de demonstração. Todas estão em [Telas do portal](docs/portal.md).

## Arquitetura

![Arquitetura do Hub](docs/assets/architecture.pt.svg)

| Nº | Ligação | O que passa |
|----|---------|-------------|
| 01 | Pessoa → gateway | Telas e `/api/` do Hub no endereço do Hub, e cada sistema no endereço próprio (`<rota>.<domínio dos sistemas>`), por HTTPS |
| 02 | Gateway ↔ Keycloak | Login OIDC; o Keycloak federa o AD e devolve os grupos |
| 03 | Gateway → admin | Telas e API do Hub, com o token de identidade |
| 04 | Gateway → sistemas | O caminho pedido, na raiz do sistema, com token ES256 de 60 segundos e o menu do Hub injetado |
| 05 | Sistemas → `hub-authz` | Regras por registro, notificações e chaves públicas, com a credencial de execução |
| 06 | Pipeline → gateway | Registro do sistema e publicação do modelo, com a chave de registro |
| 07 | Gateway → OpenFGA | Decisão de entrada e permissões gerais |
| 08 | Admin → OpenFGA | Modelos, roles e concessões, num store por sistema |
| 09 | Gateway e admin → Postgres | Sessões, sistemas, roles, auditoria e notificações |

Peças, caminhos e fronteiras de segurança em [Arquitetura](docs/architecture.md).

## Começar

Um sistema novo, a partir do template:

```bash
gh repo create minha-org/meu-sistema --template alanyoshida/hub-system-template --private --clone
```

```bash
make dev          # Hub local em http://localhost:18400, na frente do sistema
make conformance  # verifica o contrato com o sistema rodando
```

O Hub, a partir deste repositório (Go, Node, Docker e kind):

```bash
make up                     # Postgres, Keycloak e OpenFGA
make run-admin              # e, em outro terminal, make run-gateway
```

```bash
./scripts/kind-up.sh        # o Hub inteiro num cluster kind
```

Pré-requisitos, ambiente local, testes, CI e implantação em [Desenvolvimento](docs/development.md).

## Documentação

| Para | Leia |
|------|------|
| Entender o Hub | [Arquitetura](docs/architecture.md) · [Telas do portal](docs/portal.md) |
| Times de sistemas | [O contrato (AGENTS.md)](templates/hub-system/AGENTS.md) · [Arquivos do contrato](docs/contract-files.md) · [Modelo de permissões](docs/permission-model.md) · [Token de identidade](docs/identity-token.md) · [API de autorização](docs/authz-api.md) · [API de registro](docs/registration-api.md) · [Menu do Hub](docs/hub-menu.md) · [Notificações](docs/notifications.md) |
| Desenvolver o Hub | [Desenvolvimento](docs/development.md) |

O site de documentação ([alanyoshida.github.io/hub_portal](https://alanyoshida.github.io/hub_portal/)) é gerado a partir destes mesmos arquivos.

## Licença

[MIT](LICENSE).
