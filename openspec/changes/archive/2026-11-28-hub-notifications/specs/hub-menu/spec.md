# Spec Delta

## MODIFIED Requirements

### Requirement: Painel do menu
Ao acionar o ícone, um painel MUST abrir por cima do conteúdo, sem mover a página do sistema, com: o nome da pessoa, as notificações recentes dela (com as não lidas destacadas e a opção de marcar todas como lidas), um link para a tela inicial do Hub, os sistemas que ela pode usar (com o atual indicado) e a opção de sair do Hub. O painel MUST fechar pelo ícone, pela tecla Esc e por um clique fora dele.

#### Scenario: Trocar de sistema
- **WHEN** a pessoa abre o menu dentro do cadastro-pets e escolhe a Agenda
- **THEN** o navegador vai para `/agenda/`

#### Scenario: Sair
- **WHEN** a pessoa escolhe sair no menu
- **THEN** a sessão do Hub termina como na saída pela tela inicial

#### Scenario: Ler notificação no menu
- **WHEN** a pessoa abre o menu e escolhe uma notificação com link
- **THEN** a notificação é marcada como lida e o navegador vai para o link

## ADDED Requirements

### Requirement: Contador no ícone
O ícone do menu MUST mostrar a quantidade de notificações não lidas da pessoa, atualizada em tempo real, e MUST NOT mostrar contador quando não houver nenhuma. O nome acessível do ícone MUST incluir a quantidade.

#### Scenario: Chega uma notificação
- **WHEN** chega uma notificação para a pessoa com o menu fechado
- **THEN** o contador do ícone aumenta

### Requirement: Urgente dentro do sistema
Dentro de um sistema, uma notificação urgente não lida MUST aparecer sozinha junto ao ícone do menu, com título, texto, link e o botão para confirmar, sem cobrir a página inteira e sem tirar o foco do que a pessoa está fazendo; o aviso MUST ser anunciado a leitores de tela.

#### Scenario: Confirmar urgente
- **WHEN** a pessoa confirma o aviso urgente
- **THEN** o aviso some, a notificação fica lida e o contador diminui
