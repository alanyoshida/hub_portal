# Design

## Context

A arquitetura geral do Hub está registrada na Parte A do design da etapa 1 (`openspec/changes/archive/2026-11-28-hub-foundation/design.md`) e não é repetida aqui. A motivação desta etapa está em `proposal.md`.

Estado atual, verificado no código:

- O gateway (`internal/gateway`) já faz login, guarda a sessão e encaminha tudo que não é dele ao admin com um token de identidade assinado (`internal/identity`), removendo cookies do Hub e cabeçalhos de identidade forjados.
- O admin (`internal/admin`) mantém sistemas, chaves e auditoria no Postgres, com a regra de visibilidade da tela inicial isolada em `visibleSystems`.
- A rota de um sistema é fixa depois do primeiro registro e o endereço interno é sempre um serviço do cluster fora do namespace do Hub.
- Não existe OpenFGA em lugar nenhum ainda.

Decisões já tomadas com você nesta rodada: regras por registro ficam para a etapa 3; o card aparece para quem tem alguma role; a chave para sistema existente entra agora; o sistema de exemplo é em Go.

## Goals / Non-Goals

**Goals:**

- Uma pessoa com role entra num sistema pelo Hub e o sistema recebe, num token só dele, quem ela é e o que pode fazer.
- O dono de um sistema concede acesso sem depender do admin.
- O OpenFGA passa a ser o motor de autorização do gateway, para que a etapa 3 só acrescente regras por registro sobre a mesma base.

**Non-Goals:**

- Sistemas consultando ou gravando no OpenFGA diretamente (etapa 3). Por isso a questão de credencial por store fica para lá.
- Regras por registro, tipos além de `system` no modelo, testes de modelo rodando dentro do Hub.
- Menu injetado e notificações.

## Decisions

### D1. O banco do Hub é a fonte da verdade; o OpenFGA é o espelho

Roles, permissões das roles e concessões ficam em tabelas do Hub. Cada mudança é escrita no OpenFGA dentro do fluxo da transação do Hub: a transação grava as tabelas, escreve as tuplas no OpenFGA e só então faz o commit. Se a escrita no OpenFGA falhar, a transação é desfeita. Se o commit falhar depois de a escrita no OpenFGA ter dado certo, o Hub desfaz as tuplas escritas.

Ainda pode haver divergência (processo morto entre os dois passos). Para isso existe a reconstrução do espelho: o admin dispara, e o Hub apaga as tuplas do store do sistema e as recria a partir das tabelas. O mesmo procedimento roda como subcomando `admin authz sync` para uso operacional.

Alternativa: OpenFGA como única fonte. Descartada porque o Hub precisa de nomes, descrições e listagens que o OpenFGA não guarda, e manter dois donos para as mesmas roles é a fonte de bug que a exploração apontou.

### D2. Um store por sistema, criado na aprovação

Cada sistema aprovado ganha um store no OpenFGA, cujo id fica na tabela `systems`. O store é criado na aprovação (ou na primeira publicação de modelo de um sistema já aprovado, para os sistemas que vieram da etapa 1). Desativar não apaga o store; recusar não cria.

### D3. Modelo = módulo base do Hub + módulo do sistema

O Hub mantém um módulo base, embutido no binário:

```
module hub
type user
type group
  relations
    define member: [user]
type role
  relations
    define assignee: [group#member]
```

e acrescenta ao tipo `system` do sistema a relação reservada `access: [role#assignee]`. O módulo do sistema declara o tipo `system` com uma relação por permissão, cada uma `[role#assignee]`. O Hub junta os dois com o transformador de módulos da biblioteca de linguagem do OpenFGA (`github.com/openfga/language`), valida as restrições desta etapa sobre a estrutura resultante e grava o modelo no store.

Tuplas escritas pelo Hub:

- `role:<id>#assignee` → relação `<permissão>` em `system:<rota>` para cada permissão da role;
- `role:<id>#assignee` → `access` em `system:<rota>` para toda role existente;
- `group:<nome>#member` → `assignee` em `role:<id>` para cada concessão.

A pertinência a grupos nunca é gravada: ela chega a cada consulta como tuplas contextuais, a partir dos grupos do token.

### D4. Publicação do modelo pela API de registro

`PUT /api/registration/system/permissions`, com a mesma chave do registro, corpo `{"module": "<texto do módulo>"}`. A chave precisa estar ligada a um sistema (403 caso contrário). O Hub guarda o texto e a lista de permissões extraída numa tabela de versões; se o sistema já tem store, escreve o modelo nele; e, se a nova versão retira permissões, remove essas permissões das roles (tabelas e tuplas) na mesma operação e lista as roles afetadas na resposta.

Alternativa: o pipeline escrever direto no OpenFGA. Descartada porque espalharia credenciais do OpenFGA pelos pipelines, que é justamente o problema adiado para a etapa 3.

### D5. Barragem e permissões no gateway

O gateway mantém o catálogo de sistemas aprovados (rota → endereço interno, store) lido do banco, com cache de 5 segundos. Para uma requisição a `/<rota>/...` de um sistema aprovado:

1. Exige sessão (mesmas regras das telas).
2. Monta as tuplas contextuais com os grupos da pessoa que aparecem em concessões daquele sistema, no máximo 100. Grupos sem concessão no sistema não mudam o resultado e ficam de fora.
3. Faz uma única chamada `BatchCheck` ao store do sistema: `access` mais cada permissão declarada.
4. Sem `access`: 403 com página do Hub. Com `access`: encaminha com o token de identidade de audiência igual à rota e o claim `permissions`.

O resultado fica em cache por sessão e sistema por 5 segundos, abaixo do limite de 10 da spec.

Alternativa: ler roles e concessões direto do banco no gateway. Descartada porque deixaria o OpenFGA sem uso real até a etapa 3 e esconderia problemas de modelagem até lá.

### D6. Tela inicial lê do banco

A regra de visibilidade (`visibleSystems`) passa a ser: sistema aprovado em que algum grupo da pessoa recebeu alguma role. Ela lê as tabelas do Hub, não o OpenFGA, para não fazer uma chamada por sistema a cada abertura da tela inicial. As duas leituras seguem a mesma regra, e o espelho é mantido por D1.

### D7. Auditoria de acesso deduplicada pela sessão

A sessão ganha duas colunas com os ids dos sistemas já registrados como entrada e como recusa. O gateway grava o registro de auditoria e marca o sistema na sessão na mesma transação; requisições seguintes não gravam nada. Autor: a pessoa. Ações: `entrar` e `acesso_recusado`.

### D8. Encaminhamento

O mesmo `ReverseProxy` usado para o admin, com destino por sistema, `FlushInterval: -1` para streaming e suporte nativo a WebSocket da biblioteca padrão. O `Host` original é mantido; `X-Forwarded-*` são definidos. Falha de conexão gera a página de sistema indisponível (502).

### D9. Telas

- **Acesso do sistema** (`/sistemas/:id/acesso`), para admins e donos: permissões do modelo atual (com versão e data), roles com suas permissões em caixas de seleção, grupos concedidos a cada role com adição e retirada, e para admins o botão de reconstruir o espelho.
- **Meus sistemas** (`/meus-sistemas`), item de navegação só para donos.
- **Chaves de registro**: a emissão ganha a escolha opcional de um sistema existente.
- A página de espera das rotas some: rota de sistema não aprovado cai na página de não encontrado.

### D10. Sistema de exemplo

`examples/cadastro-pets`: servidor Go com uma página HTML e uma API JSON em memória, que valida o token com o pacote `internal/identity`, mostra quem é a pessoa e quais permissões recebeu, e exige `pets_criar` e `pets_excluir` nas respectivas operações. Traz `authz/model.fga` com `pets_ler`, `pets_criar` e `pets_excluir`, testes do modelo para a CLI do OpenFGA, um script de pipeline que registra o sistema e publica o modelo, Dockerfile e manifests no namespace `pets` com uma NetworkPolicy que só aceita o gateway.

### D11. OpenFGA nos ambientes

Local: serviço no Docker Compose, banco `openfga` no mesmo Postgres, migração do OpenFGA antes de subir. Cluster de desenvolvimento: Deployment no `hub-deps`, com init container de migração. O Hub fala com ele pela API HTTP com um cliente próprio e enxuto (`internal/authz`), que cobre só as chamadas usadas: stores, modelos, escrita e leitura de tuplas e checagem em lote. O SDK Go oficial foi avaliado e descartado nesta etapa por trazer várias camadas para esse pouco uso. Endereço em `HUB_OPENFGA_URL` (gateway e admin) e, se configurado, `HUB_OPENFGA_TOKEN` (chave pré-compartilhada).

## Risks / Trade-offs

- [Divergência entre o banco do Hub e o OpenFGA] → Escrita no OpenFGA antes do commit, compensação se o commit falhar, e reconstrução do espelho por tela e por subcomando.
- [OpenFGA fora do ar bloqueia a entrada em todos os sistemas] → Comportamento seguro por escolha (ninguém entra sem verificação); o cache de 5 segundos absorve falhas muito curtas; a página de erro diz que o problema é do Hub, não da pessoa.
- [Pessoa com mais de 100 grupos que têm concessão no mesmo sistema] → Improvável; a consulta usa os 100 primeiros em ordem e registra um aviso no log.
- [Mudança de comportamento: admins e donos deixam de ver cards] → Declarada como BREAKING na proposta; a área Meus sistemas e as telas de admin cobrem a gestão.
- [Sistema de exemplo reaproveita `internal/identity`, o que um sistema de outra stack não poderá fazer] → Aceito nesta etapa; o kit do contrato da etapa 3 documenta a validação sem depender do código do Hub.
- [Latência extra em cada requisição a sistema] → Uma chamada `BatchCheck` por pessoa e sistema a cada 5 segundos, dentro do cluster.

## Migration Plan

1. Migrações novas: store e modelo nos sistemas, versões de modelo, roles, permissões das roles, concessões, colunas de deduplicação na sessão.
2. Subir o OpenFGA nos ambientes antes de publicar a nova versão do Hub.
3. Sistemas aprovados na etapa 1 não têm store nem modelo: continuam aprovados, mas ninguém entra neles até o pipeline publicar o modelo e um dono conceder roles. A tela de acesso mostra "modelo ainda não publicado".
4. Volta atrás: a versão anterior do Hub ignora as tabelas novas; o OpenFGA pode ficar no ar sem uso.

## Open Questions

- Credencial por store para os sistemas consultarem o OpenFGA diretamente: fica para a etapa 3, quando o acesso direto entrar.
- Retenção dos registros de entrada e recusa: definir quando o volume real for conhecido.
