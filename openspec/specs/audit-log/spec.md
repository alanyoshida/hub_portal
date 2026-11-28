# audit-log Specification

## Purpose

Mantém um histórico confiável de quem fez qual mudança administrativa no Hub e quando, para que qualquer alteração em sistemas, donos e chaves possa ser rastreada depois.

## Requirements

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

### Requirement: Relações gravadas pelos sistemas
As relações que um sistema grava pela API de autorização são dados do próprio sistema e MUST NOT gerar registros na auditoria do Hub.

#### Scenario: Cadastro de pet
- **WHEN** o cadastro-pets grava que um pet pertence a uma clínica
- **THEN** nenhum registro é criado na auditoria do Hub

### Requirement: Notificações dos sistemas fora da auditoria
As notificações que um sistema envia pela API são dados do próprio sistema e MUST NOT gerar registros na auditoria do Hub.

#### Scenario: Sistema avisa uma pessoa
- **WHEN** o cadastro-pets envia uma notificação para carla
- **THEN** nenhum registro é criado na auditoria do Hub
