# Spec Delta

## MODIFIED Requirements

### Requirement: Envio por sistema
O Hub MUST permitir que um sistema envie notificações pela API interna, autenticado pela sua credencial de execução, para pessoas específicas (até 100, pelo `sub` do token) ou para todos os seus usuários. O link, quando houver, MUST ser um caminho no endereço do próprio sistema, começando por `/`, e o Hub MUST levar a pessoa a esse caminho no endereço do sistema. Credencial ausente, desconhecida ou revogada MUST receber 401; sistema não aprovado MUST receber 409; dados inválidos MUST receber 400.

#### Scenario: Pedido aprovado
- **WHEN** o cadastro-pets envia para carla "Vacina do Rex registrada" com link `/pets/1`
- **THEN** a notificação fica disponível para carla, identificada como enviada pelo Cadastro de Pets, e o link leva a `https://cadastro-pets.sistemas.empresa/pets/1`

#### Scenario: Link fora da rota do sistema
- **WHEN** o cadastro-pets envia uma notificação com link `https://agenda.sistemas.empresa/` ou `//outro.site/`
- **THEN** o envio é recusado com status 400

### Requirement: Lista e leitura
O Hub MUST oferecer à pessoa as notificações visíveis dos últimos 90 dias, das mais novas para as mais antigas, com remetente, momento, se é urgente, se já foi lida e o endereço completo do link, e a contagem das não lidas. A pessoa MUST poder marcar uma notificação ou todas como lidas; a leitura vale em todos os lugares onde ela vê notificações.

#### Scenario: Marcar como lida
- **WHEN** carla abre uma notificação não lida
- **THEN** ela passa a constar como lida e a contagem de não lidas diminui no Hub e no menu dos sistemas

#### Scenario: Notificação antiga com o prefixo da rota
- **WHEN** existe uma notificação de sistema enviada antes da mudança, com link `/cadastro-pets/pets/1`
- **THEN** o link leva a `/pets/1` no endereço do cadastro-pets

### Requirement: Urgentes aparecem sozinhas
Uma notificação urgente não lida MUST aparecer sozinha na tela da pessoa até que ela confirme que viu; confirmar MUST marcá-la como lida. Ela aparece no Hub e dentro dos sistemas em que pode ser mostrada: as dos admins em qualquer sistema, as de um sistema só dentro dele.

#### Scenario: Aviso urgente durante o uso
- **WHEN** carla está usando o cadastro-pets e chega uma notificação urgente para ela, enviada por um admin ou pelo cadastro-pets
- **THEN** o aviso aparece na tela com o título, o texto e o botão para confirmar, sem ela abrir o menu

#### Scenario: Urgente enviada com a pessoa fora
- **WHEN** a notificação urgente chegou quando carla não estava no Hub
- **THEN** o aviso aparece na primeira página do Hub, ou do sistema em que pode ser mostrado, que ela abrir

#### Scenario: Urgente de outro sistema
- **WHEN** carla está no cadastro-pets e a agenda envia uma notificação urgente para ela
- **THEN** o aviso não aparece no cadastro-pets, o contador do menu aumenta, e o aviso aparece quando ela abre o Hub ou a agenda
