# Notificações

O Hub é o canal único para avisar as pessoas. Admins enviam pela tela do Hub; sistemas enviam pela API interna do Hub. Cada pessoa vê as notificações na tela do Hub e no menu do Hub dentro de qualquer sistema, em tempo real, e as urgentes aparecem sozinhas até ela confirmar que viu.

## Quem vê cada notificação

| Remetente | Público | Quem vê |
|-----------|---------|---------|
| Admin | `all` | Todas as pessoas que entram no Hub |
| Admin | `groups` | Quem é de algum dos grupos indicados |
| Sistema | `users` | Quem tem acesso ao sistema |
| Sistema | `people` | As pessoas indicadas, se tiverem acesso ao sistema |

As regras valem na hora da leitura: quem entra num grupo passa a ver o que foi enviado ao grupo, e quem perde o acesso a um sistema deixa de ver o que ele enviou. O Hub mostra as notificações dos últimos 90 dias.

## Enviar de um sistema

`POST $HUB_AUTHZ_URL/_hub/notifications`, no endereço interno do Hub, com a credencial de execução do sistema em `Authorization: Bearer <credencial>`, a mesma usada para gravar relações (veja `docs/authz-api.md`).

<!-- exemplo pedido=enviar -->
```json
{
  "title": "Vacina do Rex registrada",
  "body": "A clínica Centro registrou a vacina anual do Rex.",
  "link": "/pets/1",
  "urgent": false,
  "audience": "people",
  "subjects": ["sub-carla"]
}
```

<!-- exemplo resposta=enviar -->
```json
{"id": 1}
```

- `title`: obrigatório, até 120 caracteres.
- `body`: opcional, até 2000 caracteres, texto simples.
- `link`: opcional, um caminho no endereço do próprio sistema, começando por `/` e fora de `/_hub/`, como `/pets/1`. O Hub leva a pessoa a esse caminho no endereço do sistema, como `https://cadastro-pets.sistemas.empresa/pets/1`.
- `urgent`: aparece sozinha na tela da pessoa até ela confirmar. Use só para o que precisa de atenção imediata.
- `audience`: `people` (com `subjects`, de 1 a 100 valores do `sub` do token das pessoas) ou `users` (todos os usuários do sistema).

O remetente que a pessoa vê é o nome do sistema no Hub.

| Status | Código | Quando |
|--------|--------|--------|
| `201` | | Notificação gravada; a resposta traz o `id` |
| `400` | `dados_invalidos` | Campo inválido; `campos` diz qual e por quê |
| `400` | `corpo_invalido` | JSON malformado ou com campos desconhecidos |
| `401` | `credencial_invalida` | Credencial ausente, desconhecida ou revogada |
| `409` | `sistema_indisponivel` | O sistema não está aprovado |

Notificações enviadas pelos sistemas são dados do sistema e não entram na auditoria do Hub. As enviadas por admins entram.

## O que a pessoa usa

As telas do Hub usam estas rotas, no endereço do Hub e com a sessão da pessoa:

- `GET /api/notifications`: as notificações dela (até 50, das mais novas para as mais antigas) e a contagem de não lidas.
- `POST /api/notifications/{id}/read` e `POST /api/notifications/read-all`: marcar como lida.
- `GET /api/notifications/stream`: Server-Sent Events com o evento `state` (`unread`, `recent` com as 20 mais novas e `urgent` com as urgentes não lidas), enviado ao abrir e a cada mudança que a pessoa pode ver. O fluxo se encerra a cada 10 minutos e o navegador reconecta sozinho.

Cada notificação traz `link`, como foi enviado, e `url`, o endereço completo: no endereço do sistema para as dos sistemas, no endereço do Hub para as dos admins.

Dentro de um sistema, o menu do Hub usa as rotas de `/_hub/menu/` no endereço do próprio sistema (veja `docs/hub-menu.md`). Ali aparecem só as notificações dos admins e as daquele sistema; das outras o menu recebe apenas a contagem de não lidas. Uma urgente de admin aparece no Hub e em qualquer sistema; a de um sistema, no Hub e dentro dele.

## No desenvolvimento

O Hub local (`hub-dev-gateway`) aceita as notificações na mesma rota e com as mesmas regras, guarda em memória e mostra no menu da pessoa escolhida.
