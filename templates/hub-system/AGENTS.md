# AGENTS.md: como este sistema funciona atrás do Hub

Este repositório é um sistema que roda atrás do **Hub**, o portal de identidade e acesso da empresa. As pessoas entram no Hub, que faz o login, decide quem pode entrar no sistema e encaminha as requisições para ele. Cada sistema tem um endereço próprio, formado pela rota, como `https://meu-sistema.sistemas.empresa/`. Este arquivo é o contrato que o sistema precisa cumprir, escrito para agentes de LLM e para pessoas. Vale para qualquer linguagem e framework.

Antes de entregar qualquer mudança, rode o sistema atrás do Hub local e passe na suíte de conformidade (seção [Antes de entregar](#antes-de-entregar)).

## Arquivos do contrato

Tudo o que é específico do Hub fica em `hub/`. O código da aplicação fica onde a stack escolhida pedir.

| Arquivo | O que é |
|---------|---------|
| `hub/registration.json` | Nome, descrição, rota e endereço interno do sistema no cluster |
| `hub/authz/model.fga` | Modelo de permissões: permissões gerais e, se houver, tipos para regras por registro |
| `hub/authz/model.fga.yaml` | Testes do modelo, rodados com `make model-test` |
| `hub/authz/hub.fga`, `hub/authz/fga.mod` | Cópia do módulo base do Hub, só para os testes. Não edite |
| `hub/hub-dev.yaml` | Configuração do Hub local: pessoas simuladas, grupos, permissões e relações iniciais |
| `hub/conformance.yaml` | Roteiro de conformidade: as rotas do sistema e a permissão que cada uma exige |
| `hub/pipeline.sh` | Passo de pipeline: testa o modelo, roda a conformidade, registra o sistema e publica o modelo. Não edite |
| `.github/workflows/hub.yml` | CI do contrato: roda o `hub/pipeline.sh` a cada push e pull request e registra o sistema na `main`. Não edite; os testes do sistema vão em outro workflow |

Troque `meu-sistema` pela rota do sistema em todos eles.

## Configuração que o sistema lê

| Variável | Conteúdo |
|----------|----------|
| `HUB_ROUTE` | A rota do sistema, igual à de `hub/registration.json`: a audiência do token e o primeiro nome do endereço do sistema. Não é prefixo de caminho |
| `HUB_JWKS_URL` | Endereço das chaves públicas que validam o token |
| `HUB_AUTHZ_URL` | Endereço da API de autorização do Hub |
| `HUB_RUNTIME_CREDENTIAL` | Credencial de execução, para gravar relações e enviar notificações. Só se o sistema usa um dos dois. É segredo: venha de um Secret, nunca do código |

## Regra 1: toda requisição traz um token, e o sistema o valida

O Hub envia cada requisição com o cabeçalho `X-Hub-Identity`, um JWT. O sistema confia **só** nesse token, nunca em cabeçalhos soltos, cookies ou parâmetros com nome, e-mail ou grupos.

Valide o token em toda requisição ao sistema, com uma biblioteca JWT da sua linguagem:

1. Algoritmo `ES256`, e só ele.
2. Assinatura conferida com a chave de `HUB_JWKS_URL` indicada pelo `kid` do cabeçalho do JWT. Guarde as chaves em cache por até 5 minutos e, quando aparecer um `kid` desconhecido, busque de novo, no máximo uma vez a cada 10 segundos.
3. `iss` igual a `hub`.
4. `aud` contém `HUB_ROUTE`. O Hub manda `aud` como texto ou como lista; aceite os dois. Um token emitido para outro sistema, ou para o admin do Hub (`hub-admin`), **não** serve aqui.
5. `exp` no futuro e `nbf` no passado (o token vale 60 segundos; aceite até 5 segundos de diferença de relógio).
6. `sub` presente e não vazio.

Se o token faltar ou falhar em qualquer item, responda **401** e não faça mais nada (a suíte aceita 401 ou 403, mas 401 é o status certo). A suíte verifica:

- **recusa sem token**
- **recusa token de outro sistema**
- **recusa token do admin do Hub**
- **recusa token expirado**
- **recusa token de outra chave**

O formato completo do token está em [docs/identity-token.md](https://github.com/alanyoshida/hub_portal/blob/main/docs/identity-token.md). Do token, use `sub` como identificador estável da pessoa, `name` para exibição, `groups` (grupos do diretório) e `permissions` (permissões gerais neste sistema).

## Regra 2: permissões gerais vêm no token

Cada permissão declarada em `extend type system` no `hub/authz/model.fga` é uma permissão geral ("pode editar itens"). Admins e donos do sistema montam roles com elas no Hub e concedem a grupos. O token traz, no claim `permissions`, as permissões da pessoa neste sistema; uma lista vazia quer dizer que ela entra, mas não pode nenhuma ação protegida.

Antes de cada ação protegida, confira a permissão no token. Sem ela, responda **403**. Confira a permissão **antes** de validar o corpo ou de procurar o registro: a suíte manda requisições sem a permissão e espera 403, mesmo com dados que não existem. Não consulte o Hub para isso. Declare cada rota protegida em `hub/conformance.yaml`, com a permissão que ela exige. A suíte verifica, em cada rota declarada:

- **recusa sem <permissao>**: 403 com um token sem a permissão
- **atende com <permissao>**: o status esperado com ela

Nomes de permissão: letras minúsculas, números e sublinhado, começando por letra, como `itens_editar`. O que o modelo aceita está em [docs/permission-model.md](https://github.com/alanyoshida/hub_portal/blob/main/docs/permission-model.md).

## Regra 3: regras por registro vão para a API de autorização do Hub

Quando a regra depende do registro ("só a equipe dona do item pode editá-lo"), declare tipos próprios no modelo e use a API de autorização do Hub. Não guarde essas regras em tabelas próprias de permissão nem fale com o OpenFGA direto: o sistema não tem credencial dele.

No modelo, tipos próprios usam `type <nome>`; atribuições diretas aceitam `user`, `group#member` e tipos do próprio sistema; relações derivadas (`or`, `and`, `but not`, `x from y`) são livres. `role`, `system`, curingas e condições não são aceitos. Teste cada regra em `hub/authz/model.fga.yaml`.

A API tem três chamadas JSON (detalhes em [docs/authz-api.md](https://github.com/alanyoshida/hub_portal/blob/main/docs/authz-api.md)):

| Chamada | Autenticação | Para quê |
|---------|--------------|----------|
| `POST $HUB_AUTHZ_URL/_hub/authz/check` | o token recebido, repassado em `X-Hub-Identity` | A pessoa tem a relação com o registro? Até 50 por chamada |
| `POST $HUB_AUTHZ_URL/_hub/authz/list-objects` | o token recebido | Quais registros de um tipo a pessoa tem com a relação? |
| `POST $HUB_AUTHZ_URL/_hub/authz/write` | `Authorization: Bearer $HUB_RUNTIME_CREDENTIAL` | Gravar e apagar relações, até 100 por chamada |

```json
POST /_hub/authz/check
{"checks": [{"relation": "editor", "object": {"type": "item", "id": "1"}}]}
→ {"results": [{"allowed": true}]}

POST /_hub/authz/write
{"writes": [{"object": {"type": "item", "id": "1"}, "relation": "equipe", "subject": {"type": "equipe", "id": "azul"}}]}
→ {"written": 1, "deleted": 0}
```

- Chame a API durante o atendimento da requisição que trouxe o token; ele vale 60 segundos.
- Para ações sensíveis logo depois de uma mudança, como excluir, peça `"fresh": true` na checagem.
- Grave a relação quando criar o registro e apague quando excluí-lo.
- **Ids únicos e estáveis.** As relações ficam no Hub mesmo quando o sistema reinicia. Use ids que nunca se repetem (UUID, ou a chave do seu banco); um contador em memória que recomeça herda relações de registros antigos.
- **Relações fixas** (como os membros de cada equipe) são gravadas pelo próprio sistema, de forma idempotente, ao iniciar e de novo periodicamente (a cada minuto, por exemplo): o Hub local começa vazio a cada execução e o sistema se recupera sozinho. Declare as mesmas relações em `relations` do `hub/hub-dev.yaml`, para o Hub local e a suíte já começarem com elas.
- **Ao iniciar**, tente de novo até o Hub responder; o `/healthz` só responde 2xx depois da primeira gravação das relações fixas.
- **Grupos nas relações** usam o nome exatamente como vem no claim `groups` do token: sem a barra inicial e, para subgrupos, com o caminho (`org/veterinarios`).
- Sem resposta da API (erro de rede, 5xx), **negue** a ação com **503**. Recusa por regra de registro é **403**.

## Avisar as pessoas: notificações do Hub

Para avisar alguém (um pedido aprovado, um prazo, uma falha que precisa de ação), não crie um canal próprio: envie uma notificação pelo Hub. Ela aparece na tela do Hub e no menu do Hub dentro de todos os sistemas, em tempo real.

```json
POST $HUB_AUTHZ_URL/_hub/notifications
Authorization: Bearer $HUB_RUNTIME_CREDENTIAL
{"title": "Item 7 aprovado", "body": "Texto opcional.", "link": "/itens/7", "urgent": false, "audience": "people", "subjects": ["<sub da pessoa>"]}
→ 201 {"id": 1}
```

- `audience`: `people` (com `subjects`, de 1 a 100 valores do `sub` do token) ou `users` (todos os usuários do sistema). Só vê quem tem acesso ao sistema.
- `title` até 120 caracteres; `body` até 2000, texto simples; `link` é um caminho do próprio sistema, como `/itens/7`, nunca sob `/_hub/`; o Hub leva a pessoa a ele no endereço do sistema.
- `urgent: true` faz a notificação aparecer sozinha na tela da pessoa até ela confirmar. Use só para o que precisa de atenção imediata.
- Um aviso que falha não deve desfazer a ação que o motivou: registre no log e siga.

Detalhes em [docs/notifications.md](https://github.com/alanyoshida/hub_portal/blob/main/docs/notifications.md). O Hub local aceita e mostra as notificações do sistema em desenvolvimento.

## Regra 4: o sistema serve na raiz da própria origem

O Hub serve o sistema num endereço só dele, como `https://meu-sistema.sistemas.empresa/`, e repassa o caminho como a pessoa pediu, sem prefixo. O sistema precisa:

- responder às suas páginas e APIs na raiz (por exemplo `/` e `/api/itens`), sem base path;
- deixar `/_hub/` para o Hub: o Hub atende esse caminho em todos os endereços, e nada sob ele chega ao sistema;
- não guardar endereços absolutos do Hub nem de outros sistemas: o menu do Hub já leva a eles.

A suíte verifica:

- **responde na raiz**: a página inicial do sistema (`/`) responde com um token válido

Um endpoint de saúde sem token, como `/healthz`, é bem-vindo para o Kubernetes e para a suíte saber quando o sistema está pronto (`ready` em `hub/conformance.yaml`). Ele não deve expor dados.

## Regra 5: deixe o menu do Hub aparecer

O Hub acrescenta a cada página do sistema uma linha que carrega o menu do Hub: um ícone pequeno que flutua sobre a página e abre um painel com a volta ao Hub, os outros sistemas e a saída. O sistema não escreve nada para isso, mas a página precisa deixar o menu funcionar:

- Se enviar `Content-Security-Policy`, permita `'self'` em `script-src` e `connect-src` (ou em `default-src`, se não declarar os dois). O menu é um script da mesma origem e busca `/_hub/menu/...` na mesma origem.
- Não remova, esconda nem estilize o elemento `<hub-menu>`, e não use esse nome de elemento.
- Não reserve espaço para o menu: ele fica por cima, e a pessoa o arrasta para onde não atrapalhe.
- Não sirva nada sob `/_hub/`: é do Hub.
- **Origem própria**: o sistema não compartilha a origem com o Hub nem com outros sistemas, mas o menu do Hub roda na página dele, com o nome da pessoa, os sistemas dela e as notificações que cabem ali. Não sirva scripts de terceiros. O Hub recusa, antes de chegar ao sistema, as escritas que o navegador indica virem de outra origem (outro site ou outro sistema do Hub); recusar também no sistema (`Sec-Fetch-Site` diferente de `same-origin` e `none`) é uma defesa a mais, bem-vinda. Por isso o sistema não recebe pelo navegador formulários enviados de outros sites.

A suíte verifica, na página inicial:

- **permite o menu do Hub**: a CSP, se houver, não bloqueia o menu

Detalhes em [docs/hub-menu.md](https://github.com/alanyoshida/hub_portal/blob/main/docs/hub-menu.md).

## Antes de entregar

As ferramentas do Hub (`hub-dev-gateway` e `hub-conformance`) são usadas do `PATH` quando instaladas (`go install github.com/alanyoshida/hub_portal/cmd/hub-dev-gateway@main` e `.../cmd/hub-conformance@main`); sem elas, o `Makefile` usa as imagens publicadas em `ghcr.io/alanyoshida/`, o que exige Docker. `make model-test` sempre usa Docker.

1. Testes do modelo: `make model-test`.
2. Rode o sistema na porta de `upstream` do `hub/hub-dev.yaml` (padrão 8080), com:

   ```bash
   HUB_ROUTE=meu-sistema
   HUB_JWKS_URL=http://localhost:18402/_hub/.well-known/jwks.json
   HUB_AUTHZ_URL=http://localhost:18402
   HUB_RUNTIME_CREDENTIAL=hubrt_local
   ```

3. Desenvolvimento: `make dev` sobe o Hub local; abra `http://localhost:18400/` e troque de pessoa em `http://localhost:18400/_hub/dev`. O Hub local serve o sistema na raiz, como o Hub faz no endereço do sistema, e reserva `/_hub/` para si. O Hub local também mostra o menu do Hub na página, como ele aparecerá de verdade: confira que nada do sistema fica escondido sem saída. Scripts escolhem a pessoa com o cabeçalho `X-Hub-Dev-Pessoa: <id>`.
4. Conformidade: pare o `make dev` (as duas usam a porta 18402) e rode `make conformance` com o sistema no ar. Todas as verificações precisam passar. Ao criar uma rota nova, declare-a em `hub/conformance.yaml` antes. O roteiro pode guardar um valor de uma resposta para as verificações seguintes (`save`, por exemplo o id de um registro criado) e rodar uma verificação como outra pessoa (`person`), o que permite testar uma regra por registro esperando 403. O formato dos dois arquivos está em [docs/contract-files.md](https://github.com/alanyoshida/hub_portal/blob/main/docs/contract-files.md).

O Hub local e a suíte assinam com a mesma chave de desenvolvimento em toda execução, então o sistema não precisa reiniciar entre elas; o espaço de autorização, porém, começa só com as relações de `hub/hub-dev.yaml`.

A CI (`.github/workflows/hub.yml`) roda o mesmo a cada push: testa o modelo, constrói a imagem pelo `Dockerfile` da raiz e roda a conformidade contra ela (`./hub/pipeline.sh conformance-image`, que também roda na máquina, com Docker). Por isso o repositório precisa de um `Dockerfile` na raiz cuja imagem sirva o sistema na porta de `upstream` do `hub/hub-dev.yaml`, lendo as quatro variáveis acima. Sem ele, a CI avisa que a conformidade não rodou.

Não marque a tarefa como pronta com alguma verificação falhando.

## O que nunca fazer

- Aceitar requisição sem token válido, ou confiar em identidade vinda de outro lugar.
- Aceitar token com `aud` diferente de `HUB_ROUTE`.
- Guardar o token ou usá-lo depois que a requisição terminou.
- Colocar a credencial de execução no código, em logs ou no frontend.
- Declarar `user`, `group`, `role` ou a relação `access` no modelo: são do Hub.
- Editar `hub/pipeline.sh`, `hub/authz/hub.fga` ou `hub/authz/fga.mod`.
