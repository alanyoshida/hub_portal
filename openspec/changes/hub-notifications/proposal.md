# Proposal

## Why

O Hub e os sistemas não têm como avisar as pessoas de nada: uma manutenção marcada, um pedido aprovado dentro de um sistema, uma mudança de procedimento. Cada sistema teria de inventar o próprio canal, e o aviso só seria visto por quem estivesse naquela tela. Com o menu presente em todos os sistemas desde a etapa 4, o Hub pode ser o canal único: quem envia escreve num lugar só, e a pessoa vê o aviso onde estiver.

## What Changes

Esta é a etapa 5 de 5.

- **Notificações do admin**: admins enviam notificações pela tela do Hub para todos ou para grupos do diretório, com título, texto, link opcional e a marca de urgente. O envio fica na auditoria.
- **Notificações dos sistemas**: um sistema envia, pela API interna do Hub e com a sua credencial de execução, notificações para pessoas específicas ou para todos os seus usuários. Só quem tem acesso ao sistema as vê.
- **Onde aparecem**: o ícone do menu nos sistemas ganha um contador de não lidas, e o painel, a lista de notificações; a tela inicial do Hub ganha o mesmo contador e uma página de notificações. A pessoa abre, segue o link e marca como lida.
- **Em tempo real**: o contador e a lista se atualizam na hora, sem recarregar a página, em qualquer réplica do Hub.
- **Urgentes aparecem sozinhas**: uma notificação urgente aparece na tela da pessoa, dentro de qualquer sistema ou no Hub, até ela confirmar que viu.
- **Kit do contrato**: o Hub local aceita e mostra as notificações enviadas pelo sistema em desenvolvimento, e o `AGENTS.md` explica como enviar.

Fora desta etapa: e-mail ou outros canais fora do navegador, preferências de quem recebe, e notificações para pessoas que nunca entraram no Hub.

## Capabilities

### New Capabilities

- `notifications`: envio de notificações por admins e por sistemas, quem pode ver cada uma, leitura, tempo real e urgência, e a página de notificações do Hub.

### Modified Capabilities

- `hub-menu`: o ícone mostra o contador de não lidas, o painel lista as notificações e as urgentes aparecem sozinhas.
- `audit-log`: o envio de notificação por admin passa a ser registrado.
- `contract-kit`: o emulador local aceita e mostra notificações do sistema, e as instruções para agentes explicam o envio.

## Impact

- **Banco**: tabelas de notificações e de leituras.
- **Admin**: API de notificações para a pessoa (lista, leitura, fluxo em tempo real por Server-Sent Events) e para o envio pelo admin; telas de envio e de notificações; aviso de urgente na SPA.
- **Gateway**: rota de envio na API interna para sistemas, com a credencial de execução.
- **Menu**: contador, lista e aviso urgente em `internal/hubmenu/menu.js`.
- **Kit**: `internal/devhub` (envio e leitura em memória), `templates/hub-system/AGENTS.md`, `docs/notifications.md`.
