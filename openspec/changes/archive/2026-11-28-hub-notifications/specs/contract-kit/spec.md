# Spec Delta

## ADDED Requirements

### Requirement: Emulador recebe notificações
O emulador local MUST aceitar as notificações que o sistema envia, pela mesma API e com as mesmas validações do Hub, e MUST mostrá-las no menu da pessoa escolhida, inclusive o aviso de urgente.

#### Scenario: Notificação em desenvolvimento
- **WHEN** o sistema em desenvolvimento envia uma notificação para a pessoa escolhida no emulador
- **THEN** o contador do menu aumenta e a notificação aparece no painel

## MODIFIED Requirements

### Requirement: Instruções para agentes
O `AGENTS.md` do template MUST descrever, de forma independente de linguagem, como validar o token, como usar as permissões gerais, como aplicar regras por registro pela API do Hub, como enviar notificações pela API do Hub, a exigência do prefixo da rota, o que o menu injetado exige da página e como rodar o emulador e a conformidade antes de entregar.

#### Scenario: Agente segue as instruções
- **WHEN** um agente implementa um sistema seguindo o `AGENTS.md`
- **THEN** encontra no arquivo cada regra que a suíte de conformidade verifica
