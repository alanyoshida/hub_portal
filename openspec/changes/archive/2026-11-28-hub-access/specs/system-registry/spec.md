# Spec Delta

## ADDED Requirements

### Requirement: Chave para sistema existente
O Hub MUST permitir que um admin emita uma chave de registro já ligada a um sistema existente que não esteja recusado. Essa chave MUST valer apenas para atualizar esse sistema e publicar o modelo dele, como uma chave ligada no primeiro registro. Chaves anteriores do sistema MUST continuar como estão até serem revogadas.

#### Scenario: Substituição de chave revogada
- **WHEN** a chave do cadastro-pets foi revogada e um admin emite uma nova chave para o cadastro-pets
- **THEN** o pipeline volta a atualizar o cadastro-pets com a nova chave

#### Scenario: Sistema recusado
- **WHEN** um admin tenta emitir uma chave para um sistema recusado
- **THEN** a operação é recusada com status 409

#### Scenario: Valor exibido uma vez
- **WHEN** um admin emite uma chave para um sistema existente
- **THEN** o valor aparece só na resposta da emissão, como em qualquer chave
