# audit-log Specification

## Purpose

Mantém um histórico confiável de quem fez qual mudança administrativa no Hub e quando, para que qualquer alteração em sistemas, donos e chaves possa ser rastreada depois.

## Requirements

### Requirement: Registro de toda mudança administrativa
O Hub MUST gravar um registro de auditoria para cada mudança administrativa: emissão e revogação de chave, registro e atualização de sistema, aprovação, recusa, desativação, reativação, troca de grupo dono e edição de dados de apresentação.

#### Scenario: Aprovação de sistema
- **WHEN** um admin aprova um sistema
- **THEN** passa a existir um registro de auditoria dessa aprovação

#### Scenario: Atualização enviada por pipeline
- **WHEN** um pipeline atualiza os dados de um sistema
- **THEN** passa a existir um registro de auditoria cujo autor é a chave de registro usada, identificada pelo nome

### Requirement: Conteúdo do registro
Cada registro de auditoria MUST informar o autor, a ação, o item afetado, o momento e os valores antes e depois da mudança.

#### Scenario: Troca de grupo dono
- **WHEN** um admin troca o grupo dono de um sistema
- **THEN** o registro mostra quem fez a troca, em qual sistema, quando, o grupo anterior e o novo

### Requirement: Segredos fora da auditoria
Os registros de auditoria MUST NOT conter valores de chaves de registro, tokens ou outros segredos.

#### Scenario: Emissão de chave
- **WHEN** um admin emite uma chave de registro
- **THEN** o registro de auditoria traz o nome da chave e não o seu valor

### Requirement: Mudança e registro acontecem juntos
O Hub MUST garantir que uma mudança administrativa só tenha efeito se o seu registro de auditoria for gravado.

#### Scenario: Falha ao gravar o registro
- **WHEN** a gravação do registro de auditoria falha durante uma mudança
- **THEN** a mudança não tem efeito e quem a pediu recebe um erro

### Requirement: Operações recusadas não geram registro de mudança
O Hub MUST NOT gravar registro de mudança para operações recusadas por validação ou por falta de permissão.

#### Scenario: Aprovação recusada por falta de grupo dono
- **WHEN** uma aprovação é recusada porque não indica o grupo dono
- **THEN** nenhum registro de aprovação é gravado

### Requirement: Registros imutáveis
O Hub MUST NOT oferecer meio de alterar ou apagar registros de auditoria.

#### Scenario: Tentativa de alterar um registro
- **WHEN** qualquer pessoa, inclusive um admin, procura alterar ou apagar um registro pelo Hub
- **THEN** não existe tela nem API que permita isso

### Requirement: Consulta da auditoria pelo admin
O Hub MUST permitir que um admin consulte os registros de auditoria em ordem do mais recente para o mais antigo, com filtros por sistema, por autor e por período.

#### Scenario: Histórico de um sistema
- **WHEN** um admin filtra a auditoria por um sistema
- **THEN** vê todas as mudanças daquele sistema, da mais recente para a mais antiga

#### Scenario: Consulta por quem não é admin
- **WHEN** uma pessoa que não é admin tenta consultar a auditoria
- **THEN** a consulta é recusada com status 403
