# Proposal

## Why

Dentro de um sistema, a pessoa perde o Hub de vista: para voltar à tela inicial, trocar de sistema ou sair, precisa digitar o endereço ou usar o botão de voltar. Cada sistema poderia desenhar a própria barra, mas os sistemas são escritos por times e agentes diferentes, cada um do seu jeito, e nada garante que todos ofereçam o mesmo caminho. O Hub já passa por todas as páginas dos sistemas no gateway, então pode levar o próprio menu até elas sem depender de cada sistema.

## What Changes

Esta é a etapa 4 de 5.

- **Menu injetado pelo gateway**: nas páginas HTML que um sistema entrega para navegação, o gateway insere uma linha que carrega o menu do Hub. O sistema não precisa fazer nada para o menu aparecer.
- **Ícone flutuante que abre por cima**: o menu fica fechado como um ícone pequeno num canto da tela, que a pessoa pode arrastar para onde não atrapalhe; a posição fica lembrada para ela em todos os sistemas. Ao abrir, um painel aparece por cima do conteúdo com a pessoa, o caminho de volta ao Hub, os outros sistemas que ela pode usar e o botão de sair. O sistema não reserva espaço na tela.
- **Isolado do sistema**: o menu não herda o visual do sistema nem altera o dele, funciona em aplicações de página única e aparece uma vez só por página.
- **Injeção robusta**: o gateway trata respostas comprimidas e em streaming, não injeta em fragmentos HTML pedidos por código nem em respostas que não são HTML.
- **Contrato e kit**: o `AGENTS.md` ganha as regras que o menu exige (CSP que permite `'self'`, nada reservado ao Hub na página); a suíte de conformidade verifica a CSP; o emulador local injeta o mesmo menu, para quem desenvolve ver o sistema como ele aparecerá no Hub.

Fora desta etapa: notificações e o contador no ícone (etapa 5).

## Capabilities

### New Capabilities

- `hub-menu`: o menu do Hub dentro dos sistemas: quando e como o gateway o injeta, o que ele mostra e como se comporta na página do sistema.

### Modified Capabilities

- `contract-kit`: o emulador passa a injetar o menu, a suíte de conformidade passa a verificar se a CSP do sistema permite o menu, e o `AGENTS.md` ganha as regras do menu.

## Impact

- **Gateway**: reescrita das respostas HTML de navegação das rotas de sistema (com descompressão e streaming); novo recurso estático `/_hub/menu.js`.
- **Menu**: script e estilo próprios, sem dependências, servidos pelo gateway e pelo emulador; usa as APIs já existentes `/api/me` e `/api/launcher` e a saída `/_hub/auth/logout`.
- **Kit do contrato**: `internal/devhub` (injeção e APIs mínimas para o menu), `internal/conformance` (verificação de CSP), `templates/hub-system/AGENTS.md`.
- **Exemplo**: nenhuma mudança obrigatória; os testes do caminho completo passam a conferir o menu na página do cadastro-pets.
