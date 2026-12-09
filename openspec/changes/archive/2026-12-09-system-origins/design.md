# Design

## Context

Ver proposal.md para a motivação. O que molda a solução:

- O gateway escolhe o sistema pelo primeiro segmento do caminho (`dispatch` em `internal/gateway/gateway.go`, `catalog.lookup(firstSegment(path))`) e não olha o `Host`. O único endereço configurado é `HUB_PUBLIC_URL`, usado no OIDC e na saída.
- A sessão é um cookie opaco `hub_session` (host-only, `Path=/`, `Secure`, `HttpOnly`, `SameSite=Lax`), com a linha em `sessions` (`id_hash` = SHA-256 do valor). O retorno do login só aceita caminhos relativos (`safeReturnTo`).
- Não há proteção contra escrita cruzada além do `SameSite=Lax`: nem o gateway nem o admin olham `Origin` ou `Sec-Fetch-Site`.
- O menu (`internal/hubmenu/menu.js`) é todo relativo à origem: carrega `/_hub/menu.js`, chama `/api/me`, `/api/launcher`, `/api/notifications/...` e o fluxo SSE com o cookie do Hub, monta links `"/" + rota + "/"`, descobre o sistema atual por `location.pathname` e guarda a posição do ícone em `localStorage`.
- As telas e a API do Hub ficam no admin, alcançado pelo gateway com um token de identidade de audiência `hub-admin`; o admin recusa qualquer outra audiência.
- O token dos sistemas tem audiência igual à rota, e é disso que dependem a API de autorização (`SystemByRoute`), o exemplo, o emulador e a conformidade. Os objetos do OpenFGA são `system:<rota>`.
- A rota já é um rótulo DNS válido (`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`), então pode virar o primeiro nome do host sem mudar o registro.
- O Keycloak só conhece a origem do Hub, e o login continua só nela.

## Goals / Non-Goals

**Goals:**

- Nenhum caminho da origem de um sistema chega às telas ou à API do Hub, com uma única exceção: a lista fechada do menu, que o admin também restringe pela audiência do token.
- A sessão do Hub nunca é enviada à origem de um sistema; a sessão de um sistema não vale em outro lugar e morre com a sessão do Hub.
- Funcionar igual com o domínio de sistemas num site separado do Hub (recomendado) ou como subdomínio do domínio do Hub.
- O mesmo `menu.js` serve no gateway e no emulador.

**Non-Goals:**

- Isolar o que o próprio sistema faz com os dados que recebe. O token, os dados do menu e as notificações daquele sistema continuam disponíveis para ele.
- Login direto no sistema, sem passar pelo Hub, ou sistemas com Keycloak próprio.
- Domínio escolhido por sistema e certificados por sistema.
- Proteger as escritas dos próprios sistemas. Isso continua no contrato (`Sec-Fetch-Site`), agora sem risco de cruzar com o Hub.

## Decisions

### Endereço dos sistemas por um modelo com `{rota}`

Nova configuração `HUB_SYSTEMS_URL`, no gateway e no admin, com o marcador `{rota}` no primeiro rótulo do host: `https://{rota}.sistemas.empresa` em produção, `http://{rota}.localhost:18300` no kind e `http://{rota}.localhost:18000` no ambiente local. Na partida, o gateway confere que o marcador é o primeiro rótulo, que não há caminho e que o host resultante nunca coincide com o do Hub. O admin passa a ler também `HUB_PUBLIC_URL`, para devolver endereços completos.

Recomendação de implantação, escrita na documentação: o domínio de sistemas deve ser outro site (outro domínio registrável) que o do Hub, como os provedores fazem com conteúdo de usuários. Como subdomínio do domínio do Hub também funciona, porque nenhuma proteção depende de os sites serem diferentes: os cookies do Hub ganham o prefixo `__Host-` (não podem ser sobrescritos por um subdomínio) e as escritas exigem a mesma origem.

Alternativa considerada: um host fixo por sistema no registro. Mais flexível, mas abre a escolha de nomes arbitrários e certificados por sistema; o modelo cobre o caso comum com um curinga de DNS e TLS.

### O gateway escolhe pelo `Host`

`Handler()` olha o host da requisição (com a porta):

- host do Hub: o roteamento de hoje, com uma mudança: um primeiro segmento que é rota de sistema aprovado deixa de ser encaminhado. Navegação `GET` é redirecionada (302) para o mesmo caminho sem o prefixo, com a query, no endereço do sistema; o resto recebe 404.
- host que casa com o modelo e cuja rota é de um sistema aprovado: o tratamento da origem do sistema (abaixo).
- qualquer outro host: página 404 do Hub.

O host vem do Ingress, que o preserva. O gateway repassa ao sistema o próprio host do sistema (`Out.Host = In.Host`, como hoje), mais `X-Forwarded-*`, e o caminho como veio, sem prefixo.

Para que nenhuma rota esconda uma tela do Hub no redirecionamento de endereços antigos, as rotas reservadas passam a incluir as da aplicação web (`notificacoes`, `meus-sistemas`, `sistemas`).

### Entrada: código de uso único do Hub para a origem do sistema

```
navegador                 origem do sistema (gateway)         origem do Hub (gateway)
   | GET /pets/7  (sem sessão do sistema)  |                            |
   |-------------------------------------->| estado aleatório           |
   |<-- 303 + cookie __Host-hub_entrada ---| (hash guardado no cookie)  |
   | GET /_hub/entrar/cadastro-pets?estado=…&volta=/pets/7 ------------>|
   |                                       |   sessão do Hub? (login)    |
   |                                       |   acesso? (403 do Hub)      |
   |<---------------- 303 /_hub/sessao?codigo=… (no endereço do sistema)-|
   | GET /_hub/sessao?codigo=…  ---------->| consome o código,          |
   |                                       | confere o estado do cookie, |
   |<-- 303 /pets/7 + __Host-hub_sistema --| cria a sessão do sistema   |
```

- O código tem 256 bits, vale 60 segundos e é consumido numa única operação (`DELETE … RETURNING`) em `system_entry_codes`, que guarda o hash do código, a sessão do Hub, o sistema, o hash do estado e o caminho de volta. Funciona com várias réplicas porque está no Postgres.
- O estado num cookie da origem do sistema liga o código ao navegador que começou a entrada. Sem isso, alguém poderia levar o navegador de outra pessoa a entrar no sistema com a sessão de quem atacou (falsificação de login).
- O caminho de volta só aceita caminho relativo (mesma regra de `safeReturnTo`, e nada sob `/_hub/`); o destino do código é sempre montado a partir da rota, nunca da entrada.
- As respostas da entrada levam `Referrer-Policy: no-referrer` e `Cache-Control: no-store`.
- A recusa por falta de acesso acontece no Hub, que já audita a primeira recusa por sessão; a página 403 fica na origem do Hub.
- Uma chamada sem sessão (não navegação) recebe 401, como hoje.

Alternativas consideradas: um cookie com `Domain` do domínio de sistemas (uma sessão para todos os sistemas) desfaz o isolamento entre sistemas; um token assinado no lugar do código não seria de uso único sem estado no servidor; um `iframe` do Hub dentro do sistema dependeria de cookies de terceiros, que os navegadores bloqueiam.

### Sessão do sistema presa à sessão do Hub

Nova tabela `system_sessions (id_hash PK, session_id_hash → sessions ON DELETE CASCADE, system_id → systems, created_at)`. O cookie `__Host-hub_sistema` (`HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/`, sem `Domain`) leva só o identificador. Na origem de um sistema, o gateway lê esse cookie, junta com `sessions` e segue com a mesma estrutura de sessão de hoje, inclusive a renovação do token do Keycloak e o cache de decisão de acesso por sessão e sistema. Uma sessão de sistema de outro sistema é recusada pela coluna `system_id`. Apagar a sessão do Hub (saída, renovação recusada, limpeza) apaga em cascata as sessões dos sistemas.

### O que a origem de um sistema alcança: `/_hub/` numa lista fechada, com audiência própria

Na origem de um sistema, o gateway atende:

| Caminho | O que faz |
|---|---|
| `GET /_hub/menu.js` | o script do menu |
| `GET /_hub/sessao` | fim da entrada |
| `GET /_hub/menu/estado` | pessoa, sistemas com endereço, sistema atual, endereços do Hub e notificações filtradas |
| `GET /_hub/menu/fluxo` | o mesmo estado em SSE |
| `POST /_hub/menu/notificacoes/{id}/lida`, `POST /_hub/menu/notificacoes/lidas` | leitura, só das notificações mostradas |
| `POST /_hub/sair` | saída |

Qualquer outro caminho sob `/_hub/` recebe 404. As rotas do menu são encaminhadas ao admin em `/api/menu/{rota}/...`, com a rota tirada do host (nunca do pedido) e um token de identidade de audiência nova, `hub-menu`. O admin aceita `hub-menu` só em `/api/menu/...` e só aceita `hub-admin` no resto. Assim, mesmo um erro de mapeamento no gateway não abre outra API do Hub à origem de um sistema.

O estado do menu traz as notificações dos admins e do próprio sistema, a contagem total de não lidas e a de não lidas de outros sistemas, mais `hub_home` e `hub_notifications` (endereços completos), para o emulador poder apontar para as próprias páginas. O `menu.js` deixa de calcular endereços: usa o que vem no estado, descobre o sistema atual pelo campo `current`, e a saída vira um formulário para `/_hub/sair`.

Alternativa considerada: o menu chamar a API do Hub de outra origem com CORS. Exigiria o cookie do Hub em requisições de outro site (`SameSite=None`), justamente o que se quer evitar.

### Saída de dentro de um sistema

`POST /_hub/sair` na origem do sistema apaga a sessão do Hub (e, em cascata, as dos sistemas), limpa o cookie do sistema e redireciona ao `end_session_endpoint` do Keycloak com `id_token_hint` e `post_logout_redirect_uri` para o Hub, o mesmo código da saída do Hub.

### Escritas só da própria origem

Um filtro no gateway, para métodos que não são `GET`, `HEAD` nem `OPTIONS`, no host do Hub (exceto `/api/registration/`) e sob `/_hub/` na origem dos sistemas: com `Sec-Fetch-Site`, só `same-origin` passa; sem ele, um `Origin` presente precisa ser a própria origem; sem nenhum dos dois (cliente que não é navegador) passa. A recusa é 403 em JSON ou página do Hub. Os cookies do Hub passam a `__Host-hub_session` e `__Host-hub_login_state` (este com `Path=/`, exigência do prefixo).

O filtro não se aplica aos caminhos do próprio sistema: proteger as escritas dele continua no contrato.

### Links das notificações

Para remetente sistema, o link é um caminho na origem dele: começa por `/`, sem `//`, `/\`, esquema, host ou espaços, e nunca sob `/_hub/`. As APIs de notificação devolvem também `url`, o endereço completo: o do sistema mais o caminho, ou o do Hub mais o caminho para as dos admins. A tela do Hub e o menu usam `url`. Uma migração tira o prefixo `/<rota>` dos links já gravados por sistemas.

### Telas do Hub

`/api/launcher` devolve `url` de cada sistema; cards e listas mostram o host do sistema no lugar de `/<rota>`. As páginas de erro do gateway (403, 404, 502, 503 e a do login) usam links absolutos para o Hub.

### Kit do contrato

- Emulador: o sistema na raiz de `http://localhost:18400/`, sem prefixo; `/_hub/` reservado (`dev`, `menu.js`, `menu/*` com as mesmas formas do gateway sobre os dados em memória, `sair` para `/_hub/dev`, chaves públicas). A regra de rota do emulador passa a ser a do admin. Não há entrada pelo Hub no emulador: a pessoa simulada é escolhida em `/_hub/dev`, como hoje.
- Conformidade: caminhos do roteiro começam por `/` e não por `/_hub/`; a página inicial padrão é `/`; a verificação "responde sob /<rota>/" vira "responde na raiz". A verificação de CSP do menu não muda, porque o menu continua na mesma origem da página.
- Template e exemplo: servem na raiz; `HUB_ROUTE` fica só para a audiência do token. O `AGENTS.md` troca a regra do prefixo por "na raiz da própria origem, deixando `/_hub/` para o Hub".

### Testes de ponta a ponta com `*.localhost`

Navegadores resolvem `*.localhost` para o próprio computador; o resolvedor do Go não garante isso. O cliente dos testes ganha um `DialContext` que leva todo `*.localhost` para `127.0.0.1` na porta pedida, e o pote de cookies passa a tratar `*.localhost` como origem segura, como já faz com `localhost`. Os endereços dos sistemas vêm de `HUB_E2E_SYSTEMS_URL` (padrão: o mesmo modelo da configuração). O `kind-check.sh` continua com um só port-forward por réplica: o host vai no cabeçalho.

## Risks / Trade-offs

- [O código do sistema lê o que o menu recebe: nome da pessoa, sistemas dela, notificações dos admins e do próprio sistema, contagens] → É o mínimo para o menu existir dentro da página; as notificações de outros sistemas ficam de fora. Documentado em `docs/hub-menu.md` e na arquitetura.
- [O código do sistema pode encerrar a sessão da pessoa (`POST /_hub/sair` da própria origem) ou marcar como lidas as notificações que o menu mostra] → Incômodo, sem acesso a dados; aceito.
- [Domínio de sistemas como subdomínio do Hub deixa Hub e sistemas no mesmo site, e `SameSite` não os separa] → Cookies `__Host-` e o filtro de origem não dependem de site; a documentação recomenda outro site.
- [Uma ida e volta a mais na primeira entrada em cada sistema por sessão] → Dois redirecionamentos sem tela; depois disso a sessão do sistema dura o mesmo que a do Hub.
- [Produção passa a exigir DNS e certificado curinga para o domínio de sistemas] → Registrado na documentação de implantação e no Ingress de exemplo.
- [Sistemas existentes quebram ao perder o prefixo] → Hoje só há o exemplo e o template, que mudam juntos; o template publicado é sincronizado depois do merge, e os endereços antigos redirecionam.
- [Troca do nome dos cookies derruba as sessões abertas na implantação] → Uma vez; as pessoas entram de novo.

## Migration Plan

1. Migrações: `system_entry_codes`, `system_sessions` e a reescrita dos links de notificação de sistema (a volta recoloca o prefixo a partir da rota).
2. Configurar `HUB_SYSTEMS_URL` no gateway e no admin, `HUB_PUBLIC_URL` no admin, e o host curinga no Ingress, antes de subir as versões novas.
3. Subir gateway e admin juntos (o menu novo depende das rotas `/api/menu/...`).
4. Publicar as ferramentas novas (workflow `tools.yml`) e sincronizar o template publicado com `scripts/publish-template.sh`.

Volta: as versões anteriores de gateway e admin com a migração de links desfeita; os cookies novos são ignorados por elas e as pessoas entram de novo.
