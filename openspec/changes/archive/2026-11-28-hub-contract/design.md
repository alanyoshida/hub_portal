# Design

## Context

Ver proposal.md para a motivação. O estado atual que molda a solução:

- Cada sistema aprovado tem um store próprio no OpenFGA. O modelo é o `hub.fga` (tipos `user`, `group`, `role`, `system` com `access`) mais o módulo do sistema, que hoje só pode fazer `extend type system` com relações `[role#assignee]` (`internal/authz/model.go`, `Compile`).
- O gateway já fala com o OpenFGA (`internal/authz/client.go`), mantém um catálogo dos sistemas aprovados com o store de cada um (cache de 5s) e emite o token de identidade ES256 com `sub`, `name`, `groups` e `permissions`, audiência igual à rota, validade de 60s.
- Grupos não ficam gravados no OpenFGA: entram como tuplas contextuais (`user:X member group:Y`), limitadas a 100 por chamada.
- A reconstrução do espelho (`internal/admin/authzsync.go`) apaga todo tuple que o Hub não conhece. Com relações gravadas pelos sistemas, isso apagaria dados deles.
- O exemplo cadastro-pets lê a configuração de `PETS_*` e valida o token com `identity.NewVerifier`.

## Goals / Non-Goals

**Goals:**

- Um único caminho para regras por registro, igual para todo sistema, sem credencial do OpenFGA fora do Hub.
- Um sistema novo, escrito por um agente em qualquer stack, consegue rodar localmente e passar na conformidade sem conhecer os detalhes internos do Hub.

**Non-Goals:**

- Checagens sem uma pessoa (jobs em segundo plano perguntando por outra pessoa). A checagem sempre usa o token que o sistema recebeu.
- Condições (ABAC) e curingas (`user:*`) nos modelos.
- Auditoria das relações gravadas pelos sistemas (são dados do sistema).
- Bibliotecas cliente por linguagem. O contrato é HTTP + JSON, documentado e exercitado pela conformidade.
- Publicar o template no GitHub.

## Decisions

### API de autorização num listener interno do gateway

A API fica no gateway, num segundo listener (`HUB_GATEWAY_INTERNAL_ADDR`, padrão `:18002`), exposto por um Service próprio (`hub-authz`) e fora do Ingress. Rotas:

- `POST /_hub/authz/check` — `{"checks":[{"relation","object"}], "fresh": bool}` → `{"results":[{"allowed": bool}]}`, no máximo 50 itens.
- `POST /_hub/authz/list-objects` — `{"relation","type","fresh"}` → `{"objects":[id...]}`.
- `POST /_hub/authz/write` — `{"writes":[tuple], "deletes":[tuple]}`, no máximo 100 no total.

Checagem e listagem leem o token em `X-Hub-Identity`; gravação lê `Authorization: Bearer <credencial>`. Objetos e sujeitos vão estruturados (`{"type":"pet","id":"7"}`, `{"type":"group","id":"veterinarios","relation":"member"}`), e o gateway aplica o mesmo escape de ids do `internal/authz/tuples.go`, desfazendo-o nos ids devolvidos pela listagem. Assim ids com espaço ou `:` funcionam sem o sistema saber do formato do OpenFGA.

Por que no gateway: ele já tem o verificador de token, o catálogo com o store de cada sistema e o cliente OpenFGA. Alternativa considerada: no admin. Seria preciso abrir o admin para todos os namespaces de sistemas, e hoje ele só aceita o gateway. Listener separado, e não o público, porque nada no navegador precisa dessa API, e a NetworkPolicy fica simples: o listener interno aceita qualquer namespace do cluster, o público continua como está.

### O sistema vem do token ou da credencial

Na checagem, o sistema é o da audiência do token (rota → catálogo). Na gravação, é o dono da credencial. A requisição não tem campo de sistema. O isolamento sai de graça: cada sistema tem seu store, e um tipo que só existe em outro sistema não existe no store de quem chama, então o OpenFGA recusa e o gateway devolve 400. O gateway também recusa antes, sem ir ao OpenFGA, qualquer objeto de tipo `user`, `group`, `role` ou `system` e qualquer sujeito `role` ou `system`.

### Grupos como tuplas contextuais, filtrados pelos grupos que o sistema usa

Os grupos do token entram como tuplas contextuais, como já acontece na barragem. Para não estourar o limite de 100, o gateway grava numa tabela `system_groups(system_id, group_name)` cada grupo que aparece como sujeito numa gravação pela API, e envia só os grupos da pessoa que estão nessa tabela. Remoções não limpam a tabela; um grupo a mais na lista não muda resultado. Alternativa considerada: mandar os primeiros 100 grupos. Daria resultado errado para quem tem muitos grupos.

### Leitura sem atraso pelo modo de consistência do OpenFGA

O gateway não guarda resultados da API. `fresh: true` vira `consistency: HIGHER_CONSISTENCY` na chamada ao OpenFGA, que pula o cache de checagens dele. O OpenFGA passa a rodar com o cache de checagens ligado (TTL de 5s) no compose e no kind, para que as chamadas comuns sejam baratas.

### Credenciais de execução no banco, conferidas a cada gravação

Tabela `runtime_credentials (id, system_id, name, hash, created_by, created_at, revoked_at, revoked_by)`, valor `hubrt_` + 32 bytes aleatórios em base64url, guardado como SHA-256, como as chaves de registro (`hubk_`). O gateway consulta a tabela a cada gravação, sem cache, para que a revogação valha na hora. Emissão e revogação ficam no admin: `GET/POST /api/systems/{id}/credentials` e `POST /api/systems/{id}/credentials/{cred}/revoke`, aceitas de admins e do grupo dono, com auditoria `emitir_credencial` e `revogar_credencial`. A tela fica na página do sistema que o dono já usa para acesso. Alternativa considerada: reaproveitar a chave de registro. Ela fica no pipeline e pode alterar o sistema; a credencial fica no pod e só grava relações. Separar limita o estrago de um vazamento.

### Validação do modelo ampliada

`Compile` passa a aceitar tipos além de `system`. Regras, conferidas na árvore do modelo transformado:

- `system` continua só com relações `[role#assignee]`, e `access` continua reservada.
- Tipos novos não podem se chamar `user`, `group`, `role` nem `system`, e seguem o mesmo formato de nome das permissões.
- Relações dos tipos novos podem ter tipos diretos `user`, `group#member` e tipos do próprio módulo (com ou sem `#relação`), e podem usar união, interseção, exclusão, `X from Y` e relações computadas.
- Nada de condições, curingas, `role` ou `system` em nenhum ponto dos tipos novos.

### Reconstrução do espelho só mexe no que é do Hub

`syncStore` passa a comparar e apagar apenas tuplas cujo objeto é `role:*` ou `system:*`. Tuplas de tipos do sistema ficam como estão. É o que a spec de access-grants passa a exigir.

### Um núcleo local compartilhado pelo emulador e pela conformidade

Um pacote `internal/devhub` reúne o que os dois binários precisam: chave ES256 efêmera e JWKS em `/_hub/.well-known/jwks.json`, emissão de token igual à do Hub, OpenFGA em memória embutido (pacote `github.com/openfga/openfga/pkg/server` com o datastore `memory`, na mesma versão v1.23.0 do cluster), carregamento do modelo do repositório com o mesmo `Compile` do Hub e o mesmo handler da API de autorização usado pelo gateway. Assim o comportamento local e o do Hub saem do mesmo código. Alternativa considerada: exigir um OpenFGA em contêiner. Funciona, mas cada time precisaria de Docker e de mais um serviço só para rodar o sistema.

**`hub-dev-gateway`** lê `hub-dev.yaml` (rota, endereço do sistema, pessoas com nome, grupos e permissões, relações iniciais, caminho do `fga.mod`) e escuta em `:18400` (público, com o proxy sob `/<rota>/`) e `:18402` (API de autorização). A pessoa ativa vem do cookie `hub_dev_pessoa`, trocado numa página em `/_hub/dev`, ou do cabeçalho `X-Hub-Dev-Pessoa` para scripts. Credencial de execução local: um valor fixo da configuração.

**`hub-conformance`** lê `conformance.yaml` (rota, endereço do sistema, lista de verificações com método, caminho, corpo, permissão exigida e status esperado) e o mesmo `hub-dev.yaml` para modelo e relações iniciais. Sobe o núcleo local (JWKS e API de autorização), espera o sistema responder e roda as verificações, imprimindo cada uma com a rota e o motivo da falha; sai com código 1 se alguma falhar. O sistema em teste é iniciado apontando o JWKS e a API de autorização para a suíte.

### Variáveis do contrato com nome único

Todo sistema lê `HUB_ROUTE`, `HUB_JWKS_URL`, `HUB_AUTHZ_URL` e `HUB_RUNTIME_CREDENTIAL`. O emulador, a conformidade e os manifests do cluster usam esses nomes. O cadastro-pets troca `PETS_JWKS_URL` e `PETS_ROUTE` por eles.

### Template versionado neste repositório

`templates/hub-system/` contém `AGENTS.md`, `hub/registration.json`, `hub/authz/{fga.mod, model.fga, model.fga.yaml}`, `hub/hub-dev.yaml`, `hub/conformance.yaml`, `hub/pipeline.sh` (testa o modelo com o CLI do OpenFGA, roda a conformidade, registra o sistema e publica o modelo) e um `Makefile` com `dev` e `conformance`. O template não traz código de aplicação: o agente escolhe a stack. `scripts/export-template.sh <destino>` copia o diretório para fora e inicia um repositório git. O teste do template roda o próprio cadastro-pets com os arquivos do template preenchidos, para garantir que o template e o exemplo não divergem.

### Regra por clínica no exemplo

Módulo do cadastro-pets:

```
type clinic
  relations
    define member: [user, group#member]

type pet
  relations
    define clinic: [clinic]
    define editor: member from clinic
```

Na partida, o sistema grava as relações das clínicas de demonstração (grupos do realm de desenvolvimento como membros). Ao criar um pet, grava `pet:<id> clinic clinic:<clínica>`, escolhida entre as clínicas da pessoa (listagem). Editar e excluir exigem a permissão geral do token e `editor` do pet; a exclusão checa com `fresh: true`.

## Risks / Trade-offs

- [Embutir o servidor do OpenFGA puxa muitas dependências para o go.mod do Hub] → Se houver conflito de versões, o emulador e a conformidade vão para um módulo Go próprio em `tools/` com `replace` para este repositório; o resto do design não muda.
- [Um modelo novo pode remover um tipo que ainda tem tuplas no store] → O OpenFGA ignora essas tuplas nas checagens; a documentação diz que limpar os dados do próprio tipo é responsabilidade do sistema.
- [A checagem depende de o token de 60s ainda valer quando o sistema chama a API] → Sistemas chamam a API durante o atendimento da requisição; a documentação diz isso e a conformidade não cobre jobs.
- [Uma credencial vazada permite gravar relações do sistema] → Só alcança o store daquele sistema e nunca roles nem acesso; revogação imediata.
- [Consulta ao banco a cada gravação] → Gravações são raras perto de checagens; o índice no hash torna a consulta trivial.

## Migration Plan

1. Migração `00011_runtime_credentials` (tabelas `runtime_credentials` e `system_groups`). Reverter é apagar as duas tabelas.
2. Implantar admin e gateway novos; o listener interno e o Service `hub-authz` entram junto, com a NetworkPolicy nova.
3. Modelos já publicados continuam válidos (a validação só ficou mais aberta).
4. O cadastro-pets é atualizado por último, com a credencial em Secret, emitida pelo admin no cluster de desenvolvimento.
