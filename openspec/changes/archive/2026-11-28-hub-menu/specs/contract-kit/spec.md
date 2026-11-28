# Spec Delta

## ADDED Requirements

### Requirement: Emulador mostra o menu
O emulador local MUST injetar o mesmo menu do Hub nas páginas do sistema, nas mesmas condições do gateway, com a pessoa escolhida e o próprio sistema como sistema disponível.

#### Scenario: Sistema visto como no Hub
- **WHEN** quem desenvolve abre o sistema pelo emulador
- **THEN** a página traz o ícone do menu, que abre com o nome da pessoa escolhida

### Requirement: Conformidade com o menu
A suíte de conformidade MUST falhar quando a página inicial do sistema envia uma política de segurança de conteúdo (CSP) que impediria o menu: `script-src` ou `connect-src` (ou `default-src`, na falta deles) sem `'self'`.

#### Scenario: CSP sem 'self'
- **WHEN** a página inicial do sistema envia `Content-Security-Policy: script-src 'nonce-abc'`
- **THEN** a suíte falha e aponta que a CSP bloqueia o menu do Hub

#### Scenario: Sem CSP ou com 'self'
- **WHEN** a página não envia CSP, ou envia `default-src 'self'`
- **THEN** a verificação do menu passa

## MODIFIED Requirements

### Requirement: Instruções para agentes
O `AGENTS.md` do template MUST descrever, de forma independente de linguagem, como validar o token, como usar as permissões gerais, como aplicar regras por registro pela API do Hub, a exigência do prefixo da rota, o que o menu injetado exige da página e como rodar o emulador e a conformidade antes de entregar.

#### Scenario: Agente segue as instruções
- **WHEN** um agente implementa um sistema seguindo o `AGENTS.md`
- **THEN** encontra no arquivo cada regra que a suíte de conformidade verifica
