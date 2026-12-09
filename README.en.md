# Hub

[![CI](https://img.shields.io/github/actions/workflow/status/alanyoshida/hub_portal/ci.yml?branch=main&style=flat-square&label=CI)](https://github.com/alanyoshida/hub_portal/actions/workflows/ci.yml)
[![Site](https://img.shields.io/github/actions/workflow/status/alanyoshida/hub_portal/pages.yml?branch=main&style=flat-square&label=site)](https://alanyoshida.github.io/hub_portal/en/)
[![MIT License](https://img.shields.io/badge/license-MIT-1f3fa6?style=flat-square)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/alanyoshida/hub_portal?style=flat-square&logo=go&logoColor=white)](go.mod)
[![React](https://img.shields.io/badge/React-19-1d1f24?style=flat-square&logo=react)](web/package.json)
[![Keycloak](https://img.shields.io/badge/sign--in-Keycloak-1d1f24?style=flat-square&logo=keycloak)](https://www.keycloak.org)
[![OpenFGA](https://img.shields.io/badge/authorization-OpenFGA-1d1f24?style=flat-square)](https://openfga.dev)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-kustomize-1d1f24?style=flat-square&logo=kubernetes&logoColor=white)](deploy/k8s)

**Your system doesn’t implement login.** Hub is the single front door to your internal systems: people sign in once through Keycloak, Hub decides in OpenFGA who gets into each system and with which permissions, and the system receives the identity in a signed token.

[Website](https://alanyoshida.github.io/hub_portal/en/) · [Português](README.md) · [Template repository](https://github.com/alanyoshida/hub-system-template)

The portal, the contract and the technical documentation are in Portuguese; this page and the site’s landing page are also in English.

![A system's access screen in Hub: roles built from the model's permissions, granted to AD groups](docs/assets/screens/acesso.png)

## Contract as code

Each system declares its permissions in its own repository, in `hub/authz/model.fga`, and its pipeline publishes the model to Hub. The system’s owning group builds roles from those permissions in the portal and grants them to AD groups. Before every release, the conformance suite proves the system meets the contract:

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

The contract lives in the template’s [`AGENTS.md`](templates/hub-system/AGENTS.md), written for people and for LLM agents. A team builds the system in any stack, without knowing Hub’s internals.

## How a system gets in

| No. | Step | Who | What happens |
|-----|------|-----|--------------|
| 0001 | Registration | System pipeline | With a registration key, the pipeline registers the system and publishes its permission model |
| 0002 | Approval | Hub admin | The admin approves and names the owning group, or refuses with a reason |
| 0003 | Access | Owning group | The owner builds roles and grants them to AD groups |
| 0004 | Entry | Person | People see only the systems where they hold a role; each system opens at its own address, entered through Hub, and the gateway forwards with the identity token |
| 0005 | Inside the system | Gateway | The Hub menu joins every page, with notifications and the person’s other systems |

| Home screen | Hub menu inside a system |
|---|---|
| ![Home screen with the person's systems](docs/assets/screens/inicio.png) | ![Hub menu open inside Cadastro de Pets](docs/assets/screens/menu.png) |
| **Systems protocol book** | **Audit log** |
| ![Systems screen with inline approval](docs/assets/screens/aprovar.png) | ![Audit log of administrative changes](docs/assets/screens/auditoria.png) |

Screens from the real portal, with demonstration data. All of them are in [Telas do portal](docs/portal.md) (Portuguese).

## Architecture

![Hub architecture](docs/assets/architecture.en.svg)

| No. | Link | What goes through |
|-----|------|-------------------|
| 01 | Person → gateway | Hub screens and `/api/` at Hub’s address, and each system at its own (`<route>.<systems domain>`), over HTTPS |
| 02 | Gateway ↔ Keycloak | OIDC sign-in; Keycloak federates AD and returns the groups |
| 03 | Gateway → admin | Hub screens and API, with the identity token |
| 04 | Gateway → systems | The requested path, at the system’s root, with a 60-second ES256 token and the injected Hub menu |
| 05 | Systems → `hub-authz` | Record-level rules, notifications and public keys, with the runtime credential |
| 06 | Pipeline → gateway | System registration and model publishing, with the registration key |
| 07 | Gateway → OpenFGA | Entry decision and general permissions |
| 08 | Admin → OpenFGA | Models, roles and grants, one store per system |
| 09 | Gateway and admin → Postgres | Sessions, systems, roles, audit and notifications |

Components, flows and security boundaries in [Arquitetura](docs/architecture.md) (Portuguese).

## Getting started

A new system, from the template:

```bash
gh repo create my-org/my-system --template alanyoshida/hub-system-template --private --clone
```

```bash
make dev          # local Hub at http://localhost:18400, in front of the system
make conformance  # checks the contract against the running system
```

Hub itself, from this repository (Go, Node, Docker and kind):

```bash
make up                     # Postgres, Keycloak and OpenFGA
make run-admin              # and, in another terminal, make run-gateway
```

```bash
./scripts/kind-up.sh        # the whole Hub on a kind cluster
```

Prerequisites, local environment, tests, CI and deployment in [Desenvolvimento](docs/development.md) (Portuguese).

## License

[MIT](LICENSE).
