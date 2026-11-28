# Proposal

## Why

Vários sistemas serão desenvolvidos separadamente, por times diferentes e com agentes de LLM, cada um com seu pipeline e seu container no Kubernetes. Sem um ponto central, cada sistema resolveria login, grupos e controle de acesso do seu jeito. O Hub centraliza identidade e acesso desses sistemas, e esta primeira etapa entrega a base sobre a qual as etapas seguintes (autorização, proxy, contrato, menu e notificações) são construídas.

## What Changes

Esta é a etapa 1 de 5. Ela entrega um Hub em que as pessoas fazem login, os sistemas são registrados e aprovados, e cada pessoa vê os sistemas ligados a ela.

- Login no Hub pelo Keycloak com Authorization Code Flow, com sessão guardada no servidor e logout que também encerra a sessão no Keycloak.
- Perfis derivados dos grupos que chegam no token do Keycloak: admin, dono de sistema e usuário.
- Registro de sistemas por uma API usada pelos pipelines, com nome, descrição, imagem, rota e endereço interno no cluster.
- Chaves de registro emitidas e revogadas pelo admin, uma por time ou pipeline; após o primeiro registro a chave fica ligada àquele sistema.
- Aprovação pelo admin: o primeiro registro de um sistema fica pendente, e na aprovação o admin indica o grupo dono.
- Tela inicial com cards (imagem e descrição) dos sistemas aprovados ligados à pessoa.
- Telas de administração para listar, aprovar, recusar e desativar sistemas.
- Histórico de auditoria das mudanças administrativas.
- Dois serviços desde o início: gateway (ponto único de entrada, login e sessão) e admin (cadastros e telas).

Fora desta etapa, previsto para as seguintes:

- Etapa 2: OpenFGA, roles e concessões, proxy para os sistemas com token de identidade, auditoria de entradas e recusas, sistema de exemplo.
- Etapa 3: kit do contrato (`AGENTS.md`, suite de conformidade, emulador local do gateway).
- Etapa 4: menu do Hub injetado nos sistemas.
- Etapa 5: notificações.

Nesta etapa os cards ainda não levam a um sistema em funcionamento, e a visibilidade dos cards é limitada a admins e donos, porque as concessões por role só existem a partir da etapa 2.

## Capabilities

### New Capabilities

- `hub-authentication`: login pelo Keycloak via OIDC, sessão no servidor, expiração e logout.
- `hub-profiles`: perfis de admin, dono de sistema e usuário derivados dos grupos do token, e o que cada perfil pode fazer no Hub.
- `system-registry`: registro de sistemas pelo pipeline, aprovação pelo admin, grupo dono, dados de apresentação e ciclo de vida do sistema.
- `system-launcher`: tela inicial com os cards dos sistemas que a pessoa pode ver.
- `audit-log`: registro consultável de quem fez qual mudança administrativa e quando.

### Modified Capabilities

Nenhuma. O projeto ainda não tem specs.

## Impact

- **Código**: repositório novo, sem código existente. Surgem dois serviços em Go (gateway e admin) e uma aplicação React.
- **Dependências externas**: Keycloak (com um realm pré-carregado para desenvolvimento e testes end-to-end) e Postgres.
- **APIs novas**: API de registro de sistemas para pipelines, e a API interna consumida pelas telas.
- **Infraestrutura**: manifests de Kubernetes para os dois serviços, e um ambiente local com Keycloak e Postgres.
- **Times dos sistemas**: passam a ter um passo de registro no pipeline. O formato desse registro é a primeira parte do contrato com o Hub.
