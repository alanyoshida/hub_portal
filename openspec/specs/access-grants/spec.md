# access-grants Specification

## Purpose

Define quem pode fazer o quê em cada sistema: roles criadas por sistema, as permissões de cada role e a concessão de roles a grupos do diretório, mantidas pelo Hub e espelhadas no serviço de autorização.

## Requirements

### Requirement: Roles por sistema
O Hub MUST permitir que admins e donos de um sistema criem, renomeiem e excluam roles daquele sistema. Cada role MUST pertencer a um único sistema e ter nome único dentro dele.

#### Scenario: Criação de role
- **WHEN** o dono do cadastro-pets cria a role Operador
- **THEN** Operador passa a existir no cadastro-pets, sem permissões e sem concessões

#### Scenario: Nome repetido
- **WHEN** alguém tenta criar no mesmo sistema uma segunda role chamada Operador
- **THEN** a operação é recusada com status 409

#### Scenario: Exclusão de role
- **WHEN** uma role com concessões é excluída
- **THEN** a role, suas permissões e suas concessões deixam de existir e as pessoas que dependiam dela perdem esse acesso

### Requirement: Permissões de uma role
O Hub MUST permitir definir quais permissões, entre as declaradas pela versão atual do modelo do sistema, cada role tem. O Hub MUST recusar permissões que o modelo não declara.

#### Scenario: Permissões válidas
- **WHEN** o dono define que Operador tem `pets_ler` e `pets_criar`
- **THEN** a role passa a ter exatamente essas duas permissões

#### Scenario: Permissão inexistente
- **WHEN** alguém tenta dar à role uma permissão que o modelo do sistema não declara
- **THEN** a operação é recusada com status 400 e a role não muda

### Requirement: Concessão de role a grupo
O Hub MUST permitir conceder uma role a um grupo do diretório e retirar essa concessão. Concessões MUST ser feitas apenas a grupos, nunca a pessoas.

#### Scenario: Concessão
- **WHEN** o dono concede Operador ao grupo veterinarios
- **THEN** todos os integrantes de veterinarios passam a ter as permissões de Operador no cadastro-pets

#### Scenario: Retirada
- **WHEN** a concessão de Operador a veterinarios é retirada
- **THEN** os integrantes de veterinarios perdem as permissões que vinham só dessa concessão

### Requirement: Acesso ao sistema vem de ter alguma role
Uma pessoa MUST ter acesso a um sistema quando pelo menos um dos seus grupos recebeu alguma role daquele sistema, mesmo que a role não tenha permissões.

#### Scenario: Role sem permissões
- **WHEN** veterinarios recebeu a role Visitante, que não tem permissões
- **THEN** os integrantes de veterinarios entram no sistema, mas recebem a lista de permissões vazia

### Requirement: Espelhamento no serviço de autorização
O Hub MUST refletir cada mudança de roles, permissões e concessões no serviço de autorização antes de confirmá-la. Se o reflexo falhar, a mudança MUST NOT ter efeito.

#### Scenario: Serviço de autorização indisponível
- **WHEN** um dono concede uma role e o serviço de autorização não responde
- **THEN** a operação falha com erro, a concessão não é gravada e nenhum registro de auditoria é criado

### Requirement: Reconstrução do espelho
O Hub MUST permitir que um admin reconstrua o espelho de um sistema no serviço de autorização a partir dos dados do Hub, que são a fonte da verdade para roles, permissões e concessões. A reconstrução MUST NOT mexer nas relações que o sistema gravou pela API de autorização.

#### Scenario: Espelho divergente
- **WHEN** o espelho de um sistema perdeu dados e um admin pede a reconstrução
- **THEN** o espelho passa a conter exatamente as roles, permissões e concessões registradas no Hub

#### Scenario: Relações do sistema preservadas
- **WHEN** o cadastro-pets gravou que `pet:7` pertence a `clinic:centro` e um admin reconstrói o espelho
- **THEN** essa relação continua valendo depois da reconstrução

### Requirement: Gestão restrita a admins e donos
As operações de roles, permissões e concessões de um sistema MUST ser aceitas apenas de admins e de integrantes do grupo dono daquele sistema. As demais pessoas MUST receber 403.

#### Scenario: Dono de outro sistema
- **WHEN** o dono do cadastro-pets tenta criar uma role na agenda
- **THEN** a operação é recusada com status 403

### Requirement: Consulta do acesso de um sistema
O Hub MUST permitir que admins e donos consultem as roles de um sistema, com as permissões e os grupos concedidos de cada uma.

#### Scenario: Visão do dono
- **WHEN** o dono abre o acesso do cadastro-pets
- **THEN** vê cada role com suas permissões e os grupos que a receberam
