# Proposal

## Why

Na etapa 1 o Hub autentica as pessoas e cataloga os sistemas, mas ainda não leva ninguém a um sistema nem decide o que cada pessoa pode fazer lá dentro: os cards apontam para uma página de espera. A etapa 2 liga o Hub aos sistemas e coloca a autorização no centro, como combinado na arquitetura (OpenFGA com um espaço por sistema, roles por sistema concedidas a grupos, gateway que barra na entrada).

## What Changes

Esta é a etapa 2 de 5.

- **Modelo de permissões publicado pelo sistema**: o pipeline de cada sistema envia, com a chave de registro, o modelo de permissões escrito como código. O Hub valida o modelo, guarda a versão e o publica no espaço do sistema no OpenFGA. As permissões que o admin pode conceder passam a vir desse modelo.
- **Roles e concessões**: admins e donos criam roles em cada sistema, escolhem as permissões de cada role e concedem roles a grupos do diretório. O Hub mantém esses dados no próprio banco e os espelha no OpenFGA.
- **Proxy para os sistemas**: o gateway passa a encaminhar `/<rota>/...` para o endereço interno do sistema aprovado. Antes de encaminhar, ele barra quem não tem nenhuma role no sistema e anexa ao token de identidade as permissões gerais da pessoa naquele sistema.
- **Auditoria de acesso**: entradas em sistemas e tentativas recusadas passam a ser registradas, sem registrar cada requisição.
- **Tela inicial por acesso**: o card de um sistema aparece para quem tem pelo menos uma role nele. **BREAKING** em relação à etapa 1: admins e donos deixam de ver cards só por serem admins ou donos.
- **Donos gerenciam acesso**: o dono de um sistema passa a gerenciar roles e concessões dos próprios sistemas, numa área "Meus sistemas".
- **Chave para sistema existente**: o admin pode emitir uma chave já ligada a um sistema, para substituir uma chave revogada ou vazada.
- **Sistema de exemplo**: um cadastro de pets mínimo em Go, com o modelo de permissões como código, publicado pelo mesmo caminho de um sistema real, para provar proxy, token e permissões de ponta a ponta.

Fora desta etapa:

- Regras de acesso por registro (ex: "só vê os pets da própria clínica") e acesso direto dos sistemas ao OpenFGA: etapa 3, junto com o kit do contrato.
- Menu do Hub injetado nos sistemas (etapa 4) e notificações (etapa 5).

## Capabilities

### New Capabilities

- `permission-model`: publicação, validação e versionamento do modelo de permissões de cada sistema, e as permissões que ele declara.
- `access-grants`: roles por sistema, permissões de cada role, concessão de roles a grupos e espelhamento no OpenFGA.
- `system-proxy`: encaminhamento das requisições pelo gateway para os sistemas, barragem na entrada e entrega da identidade com as permissões gerais.

### Modified Capabilities

- `system-launcher`: a visibilidade dos cards passa a depender de ter role no sistema, em vez do perfil de admin ou dono.
- `hub-profiles`: o dono de sistema passa a gerenciar roles e concessões dos sistemas de que é dono.
- `system-registry`: o admin passa a poder emitir uma chave ligada a um sistema existente.
- `audit-log`: novas mudanças administrativas passam a ser registradas (roles, concessões, modelo publicado, chave para sistema existente), além das entradas em sistemas e das recusas.

## Impact

- **Nova dependência**: OpenFGA, no ambiente local (Docker Compose) e no cluster de desenvolvimento, usando o mesmo Postgres em um banco próprio.
- **Gateway**: passa a ler o catálogo de sistemas aprovados, consultar o OpenFGA a cada entrada (com cache curto) e gravar registros de auditoria de acesso.
- **Admin**: novas tabelas (modelos, roles, permissões das roles, concessões), novas APIs de gestão e a API de publicação do modelo para pipelines.
- **Aplicação web**: tela de acesso do sistema (roles, permissões e concessões), área "Meus sistemas" para donos e emissão de chave para sistema existente. A página de espera dos cards deixa de existir.
- **Sistemas**: passam a receber o token com a audiência igual à própria rota e um claim de permissões. O documento do token ganha essa parte.
- **Novo diretório** `examples/cadastro-pets` com o sistema de exemplo, seu Dockerfile e manifests para o cluster local.
