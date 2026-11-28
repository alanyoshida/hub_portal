# Spec Delta

## MODIFIED Requirements

### Requirement: Registro de toda mudança administrativa
O Hub MUST gravar um registro de auditoria para cada mudança administrativa: emissão e revogação de chave (inclusive chave para sistema existente), registro e atualização de sistema, publicação de nova versão do modelo de permissões, aprovação, recusa, desativação, reativação, troca de grupo dono, edição de dados de apresentação, criação, renomeação e exclusão de role, mudança das permissões de uma role, concessão e retirada de role, e reconstrução do espelho de autorização.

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

## ADDED Requirements

### Requirement: Registro de entradas e recusas
O Hub MUST registrar a primeira entrada de uma pessoa em cada sistema dentro de uma sessão e a primeira recusa de acesso de uma pessoa a cada sistema dentro de uma sessão, com pessoa, sistema e momento. Requisições seguintes da mesma sessão ao mesmo sistema MUST NOT gerar novos registros.

#### Scenario: Entrada
- **WHEN** uma pessoa com acesso abre o cadastro-pets pela primeira vez na sessão e depois navega por várias páginas
- **THEN** existe um único registro de entrada dessa pessoa no cadastro-pets para essa sessão

#### Scenario: Recusa
- **WHEN** uma pessoa sem acesso tenta abrir o cadastro-pets três vezes na mesma sessão
- **THEN** existe um único registro de recusa

#### Scenario: Nova sessão
- **WHEN** a pessoa sai, entra de novo e volta ao cadastro-pets
- **THEN** um novo registro de entrada é gravado
