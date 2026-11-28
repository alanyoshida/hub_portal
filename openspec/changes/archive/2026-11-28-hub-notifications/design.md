# Design

## Context

Ver proposal.md para a motivação. O que molda a solução:

- O admin atende as APIs da pessoa (`/api/me`, `/api/launcher`) com a identidade que o gateway assina, e já sabe quais sistemas uma pessoa usa (`visibleSystems`, pelas concessões de roles a grupos).
- O gateway tem duas réplicas e uma API interna para sistemas, autenticada pela credencial de execução (`authzBackend.SystemByCredential`).
- O menu (`internal/hubmenu/menu.js`) roda na mesma origem do Hub e já chama `/api/me` e `/api/launcher`; a CSP exigida dos sistemas permite `'self'` em `connect-src`, o que cobre `EventSource`.
- O emulador local (`internal/devhub`) imita o gateway e as APIs que o menu usa.
- O `ReverseProxy` do Go repassa `text/event-stream` sem acumular.

## Goals / Non-Goals

**Goals:**

- Um único modelo de notificação, com as mesmas regras de validação e de visibilidade no Hub e no emulador.
- Tempo real sem serviço novo: o Postgres que o Hub já usa leva o aviso entre réplicas.

**Non-Goals:**

- E-mail, push do sistema operacional ou outros canais fora do navegador.
- Preferências, silenciar remetentes, editar ou apagar notificações enviadas.
- Limite de envio por sistema. A credencial pode ser revogada se um sistema abusar.
- Guardar para sempre: o Hub mostra os últimos 90 dias; a limpeza física fica para depois.

## Decisions

### Um pacote `internal/notify` para modelo, regras e entrega

`notify` define a notificação, a validação (título até 120, texto até 2000, link do Hub começando por `/` e nunca `//`; de sistema, sob `/<rota>/`; até 100 pessoas), a interface `Store` e os handlers HTTP da pessoa (lista, leitura, leitura de todas, fluxo) e do envio por sistema. Há duas implementações de `Store`: Postgres, usada pelo admin e pelo gateway, e em memória, usada pelo emulador. Alternativa considerada: código separado no admin e no emulador. O emulador divergiria do Hub, que é justamente o que o kit existe para evitar.

### Dados

```
notifications (id bigserial, created_at, sender_kind 'admin'|'system', sender_id, sender_name,
               system_id uuid null, title, body, link, urgent,
               audience 'all'|'groups'|'people'|'users', groups text[], subjects text[])
notification_reads (notification_id, subject, read_at, PRIMARY KEY (notification_id, subject))
```

Os valores seguem o inglês das demais APIs do Hub. O público fica guardado como regra, não como lista de destinatários: `groups` é comparado com os grupos da pessoa na hora da leitura, e notificações de sistema exigem que a pessoa tenha acesso ao sistema na hora da leitura. Assim uma pessoa que entra num grupo depois vê o aviso, e quem perde o acesso deixa de ver o que o sistema mandou. Alternativa considerada: gravar uma linha por destinatário no envio. Ficaria caro para "todos" e não refletiria mudanças de grupo e de acesso.

A consulta de visibilidade recebe o `Viewer` (sub, grupos e ids dos sistemas que a pessoa usa, calculados pelo `visibleSystems`):

```
created_at > now() - 90 days AND (
  (sender_kind = 'admin'  AND (audience = 'all' OR groups && $grupos)) OR
  (sender_kind = 'system' AND system_id = ANY($sistemas) AND (audience = 'users' OR $sub = ANY(subjects))))
```

### Onde cada parte roda

- **Admin**: APIs da pessoa (`GET /api/notifications`, `POST /api/notifications/{id}/read`, `POST /api/notifications/read-all`, `GET /api/notifications/stream`) e do admin (`POST /api/admin/notifications`, `GET /api/admin/notifications`). O envio do admin grava a notificação e a auditoria `enviar_notificacao` na mesma transação.
- **Gateway**: `POST /_hub/notifications` no endereço interno, com a credencial de execução. Reaproveita a conferência de credencial da API de autorização; o remetente é o nome do sistema. Não gera auditoria.

### Tempo real com LISTEN/NOTIFY e Server-Sent Events

Toda gravação (notificação nova, leitura) faz `pg_notify('hub_notificacoes', <json>)` na mesma transação: `{"type":"new","id":N}` ou `{"type":"read","sub":"..."}`. Cada processo do admin mantém uma conexão dedicada em `LISTEN` e repassa os avisos a um distribuidor em memória. Cada fluxo aberto (`/api/notifications/stream`) é de uma pessoa: ao receber `new`, confere se ela vê aquela notificação; ao receber `read`, só reage se for dela. Em ambos os casos, manda de novo o estado.

O fluxo usa Server-Sent Events com um único evento, `state`: `{"unread": n, "recent": [até 20], "urgent": [não lidas]}`. Mandar o estado inteiro, pequeno, deixa os clientes simples e corrige sozinho qualquer evento perdido. Há um comentário a cada 25s para manter a conexão viva, `X-Accel-Buffering: no` para o Ingress não acumular, e o servidor encerra o fluxo após 10 minutos; o `EventSource` reconecta sozinho, e a reconexão passa de novo pela sessão no gateway. Alternativa considerada: WebSocket. Seria preciso um protocolo de mensagens para algo que só desce do servidor.

O fluxo passa pelo gateway como qualquer `/api/` do Hub, com a sessão conferida na abertura.

### Menu e SPA

- **Menu**: abre o `EventSource` ao montar. O contador é um quadrado pequeno em carbono com o número em papel, preso ao canto do ícone; o nome acessível vira "Menu do Hub, 3 notificações não lidas". O painel ganha a seção "Notificações" acima dos sistemas, com as recentes (não lidas em negrito, com "nova" ao lado do momento), "Marcar todas como lidas" e o link para a página do Hub. Escolher uma notificação marca como lida e segue o link.
- **Urgente no sistema**: um cartão junto ao ícone, do lado com mais espaço, com o carimbo "Urgente" em vermelho de carimbo (a regra da tinta: estado), título, texto, link e "Entendi". Vive numa região `role="alert"`, sem roubar o foco. Só uma urgente por vez, a mais antiga não lida.
- **SPA do Hub**: item "Notificações" na barra superior com o mesmo contador, página `/notificacoes` com a lista e "Marcar todas como lidas", faixa de urgente no topo do conteúdo com "Entendi", e a tela de admin `/admin/notificacoes` para enviar e ver as enviadas.

### Emulador

`devhub` usa o `Store` em memória e os mesmos handlers: `POST /_hub/notifications` no endereço da API de autorização (com a credencial local) e as APIs da pessoa no endereço público, para a pessoa escolhida. Todos os sistemas do emulador são "o próprio sistema", que a pessoa sempre usa.

### Exemplo

O cadastro-pets avisa quem cadastra um pet, com link para a lista. A chamada fica em `hubauthz.go`, junto das outras chamadas ao Hub, como referência para os times.

## Risks / Trade-offs

- [Muitas abas abertas mantêm muitas conexões no admin] → Uma goroutine leve por fluxo e um distribuidor em memória; o fluxo se encerra a cada 10 minutos. Se o admin tiver mais réplicas, cada uma atende os próprios fluxos.
- [Consulta de visibilidade a cada aviso para cada fluxo] → Só para avisos `new`; a consulta filtra por id e usa os índices. Com muitos fluxos e muitos avisos, um cache curto do `Viewer` por fluxo evita recalcular `visibleSystems`.
- [Conexão de LISTEN cai] → O admin reconecta com espera crescente e, ao voltar, manda o estado a todos os fluxos, cobrindo o que se perdeu.
- [Um sistema manda notificação para quem não usa o sistema] → Ela nunca aparece: a visibilidade exige acesso ao sistema na leitura.
- [Proxies que acumulam respostas] → `X-Accel-Buffering: no` e o comentário periódico; o `ReverseProxy` do gateway já repassa `text/event-stream` sem acumular.
