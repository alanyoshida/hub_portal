# notifications Specification

## Purpose

Dá ao Hub e aos sistemas um canal único para avisar as pessoas: admins e sistemas enviam notificações, e cada pessoa as recebe em tempo real no Hub e no menu de qualquer sistema, com as urgentes aparecendo sozinhas.

## Requirements

### Requirement: Envio pelo admin
O Hub MUST permitir que admins enviem notificações com título (até 120 caracteres), texto (até 2000 caracteres), link opcional para um endereço do próprio Hub (começando por `/`) e marca de urgente, para todas as pessoas ou para um ou mais grupos do diretório. Pessoas que não são admins MUST receber 403. Dados inválidos MUST receber 400 com o campo indicado.

#### Scenario: Aviso de manutenção para todos
- **WHEN** um admin envia "Manutenção sábado às 22h" para todos
- **THEN** a notificação fica disponível para todas as pessoas que entram no Hub

#### Scenario: Link para outro site
- **WHEN** um admin informa o link `https://exemplo.com`
- **THEN** o envio é recusado com status 400 indicando o link

### Requirement: Envio por sistema
O Hub MUST permitir que um sistema envie notificações pela API interna, autenticado pela sua credencial de execução, para pessoas específicas (até 100, pelo `sub` do token) ou para todos os seus usuários. O link, quando houver, MUST ficar sob a rota do próprio sistema. Credencial ausente, desconhecida ou revogada MUST receber 401; sistema não aprovado MUST receber 409; dados inválidos MUST receber 400.

#### Scenario: Pedido aprovado
- **WHEN** o cadastro-pets envia para carla "Vacina do Rex registrada" com link `/cadastro-pets/pets/1`
- **THEN** a notificação fica disponível para carla, identificada como enviada pelo Cadastro de Pets

#### Scenario: Link fora da rota do sistema
- **WHEN** o cadastro-pets envia uma notificação com link `/agenda/`
- **THEN** o envio é recusado com status 400

### Requirement: Quem vê cada notificação
Uma pessoa MUST ver uma notificação do admin quando ela é para todos ou para um grupo da pessoa. Uma pessoa MUST ver uma notificação de sistema somente quando está no público dela e tem, no momento da leitura, acesso ao sistema que a enviou. Ninguém MUST ver notificações de outras pessoas.

#### Scenario: Grupo de fora
- **WHEN** um admin envia para o grupo veterinarios e bruno não é desse grupo
- **THEN** bruno não vê a notificação

#### Scenario: Acesso retirado
- **WHEN** o cadastro-pets enviou para todos os seus usuários e depois carla perde o acesso ao sistema
- **THEN** carla deixa de ver essa notificação

### Requirement: Lista e leitura
O Hub MUST oferecer à pessoa as notificações visíveis dos últimos 90 dias, das mais novas para as mais antigas, com remetente, momento, se é urgente e se já foi lida, e a contagem das não lidas. A pessoa MUST poder marcar uma notificação ou todas como lidas; a leitura vale em todos os lugares onde ela vê notificações.

#### Scenario: Marcar como lida
- **WHEN** carla abre uma notificação não lida
- **THEN** ela passa a constar como lida e a contagem de não lidas diminui no Hub e no menu dos sistemas

### Requirement: Tempo real
Uma notificação nova MUST chegar às telas abertas das pessoas que podem vê-la em poucos segundos, sem recarregar a página, qualquer que seja a réplica do Hub que atende cada pessoa. Uma conexão perdida MUST ser refeita sozinha.

#### Scenario: Página aberta
- **WHEN** carla está com o cadastro-pets aberto e um admin envia uma notificação para todos
- **THEN** o contador no ícone do menu de carla aumenta sem que ela recarregue a página

### Requirement: Urgentes aparecem sozinhas
Uma notificação urgente não lida MUST aparecer sozinha na tela da pessoa, no Hub ou dentro de qualquer sistema, até que ela confirme que viu; confirmar MUST marcá-la como lida.

#### Scenario: Aviso urgente durante o uso
- **WHEN** carla está usando o cadastro-pets e chega uma notificação urgente para ela
- **THEN** o aviso aparece na tela com o título, o texto e o botão para confirmar, sem ela abrir o menu

#### Scenario: Urgente enviada com a pessoa fora
- **WHEN** a notificação urgente chegou quando carla não estava no Hub
- **THEN** o aviso aparece na primeira página do Hub ou de sistema que ela abrir

### Requirement: Notificações na tela do Hub
A barra superior do Hub MUST mostrar a contagem de não lidas com um link para a página de notificações, onde a pessoa lê, segue os links e marca como lidas. Admins MUST ter uma tela para enviar notificações e ver as enviadas.

#### Scenario: Página de notificações
- **WHEN** carla abre a página de notificações do Hub
- **THEN** vê as notificações dela com remetente e momento, e pode marcar todas como lidas
