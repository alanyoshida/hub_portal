# Spec Delta

## MODIFIED Requirements

### Requirement: Registro de toda mudança administrativa
O Hub MUST gravar um registro de auditoria para cada mudança administrativa: emissão e revogação de chave (inclusive chave para sistema existente), emissão e revogação de credencial de execução, registro e atualização de sistema, publicação de nova versão do modelo de permissões, aprovação, recusa, desativação, reativação, troca de grupo dono, edição de dados de apresentação, criação, renomeação e exclusão de role, mudança das permissões de uma role, concessão e retirada de role, reconstrução do espelho de autorização e envio de notificação por admin.

#### Scenario: Aprovação de sistema
- **WHEN** um admin aprova um sistema
- **THEN** passa a existir um registro de auditoria dessa aprovação

#### Scenario: Atualização enviada por pipeline
- **WHEN** um pipeline atualiza os dados de um sistema
- **THEN** passa a existir um registro de auditoria cujo autor é a chave de registro usada, identificada pelo nome

#### Scenario: Concessão de role
- **WHEN** um dono concede uma role a um grupo
- **THEN** passa a existir um registro com o dono como autor, o sistema, a role e o grupo

#### Scenario: Nova versão do modelo
- **WHEN** um pipeline publica uma nova versão do modelo que retira uma permissão de roles
- **THEN** o registro traz as permissões antes e depois e as roles afetadas

#### Scenario: Credencial de execução emitida
- **WHEN** um dono emite uma credencial de execução
- **THEN** passa a existir um registro com o dono, o sistema e o nome da credencial, sem o valor

#### Scenario: Notificação enviada por admin
- **WHEN** um admin envia uma notificação para o grupo veterinarios
- **THEN** passa a existir um registro com o admin, o título, o público e se é urgente

## ADDED Requirements

### Requirement: Notificações dos sistemas fora da auditoria
As notificações que um sistema envia pela API são dados do próprio sistema e MUST NOT gerar registros na auditoria do Hub.

#### Scenario: Sistema avisa uma pessoa
- **WHEN** o cadastro-pets envia uma notificação para carla
- **THEN** nenhum registro é criado na auditoria do Hub
