# Proposal

## Why

O Hub só tem o overlay `dev`, que sobe Postgres, Keycloak e OpenFGA de desenvolvimento, senhas fixas e endereços `http://localhost`. Nada no repositório diz como o Hub vai para produção, e as origens próprias dos sistemas trouxeram exigências que o `dev` não mostra: endereços `https` (os cookies `__Host-` exigem `Secure`), um domínio curinga com certificado, e de preferência um site diferente do do Hub. As imagens do gateway e do admin também não são publicadas em lugar nenhum: só as ferramentas do contrato vão para o GHCR.

## What Changes

- Novo overlay `deploy/k8s/prod`: a base com os valores de produção nos ConfigMaps (`HUB_PUBLIC_URL` e `HUB_SYSTEMS_URL` em `https`, sistemas num site diferente do do Hub), Ingress com TLS para o host do Hub e para o curinga dos sistemas, a chave do OpenFGA (`HUB_OPENFGA_TOKEN`) vinda do Secret, um PodDisruptionBudget para as réplicas do gateway e as imagens publicadas. Banco, Keycloak, OpenFGA, certificados e segredos vêm do ambiente; o overlay não sobe nenhum deles. Os domínios são de exemplo (`.example`) e a equipe que opera troca pelos dela.
- Publicação das imagens `hub-gateway` e `hub-admin` no GHCR a cada push na `main` e a cada tag `v*`, como já acontece com as ferramentas do contrato.
- Um teste que renderiza o overlay e recusa o que não pode ir para produção: endereço `http` ou `localhost`, sistemas no mesmo site do Hub, ConfigMaps do gateway e do admin divergentes, Ingress sem TLS para algum host, imagem `dev` ou `latest`, recursos de desenvolvimento (`hub-deps`), gateway sem chave do OpenFGA ou sem PodDisruptionBudget.
- A base troca o host curinga de exemplo para um site diferente do do Hub, como a própria recomendação pede.
- `docs/development.md` ganha a seção de produção: o que o ambiente fornece, como fixar a versão das imagens e o que o Ingress precisa para os fluxos SSE.

## Capabilities

### New Capabilities

- `hub-deployment`: como o Hub vai para produção: o overlay, as imagens publicadas e a verificação do overlay.

### Modified Capabilities

Nenhuma.

## Impact

- `deploy/k8s/prod/`, `deploy/k8s/base/hub.yaml` (host de exemplo), um teste Go que roda `kubectl kustomize` e `.github/workflows/` (publicação das imagens).
- `docs/development.md`, `docs/architecture.md`.
- O teste do overlay precisa de `kubectl`; na CI ele não pode ser pulado.
