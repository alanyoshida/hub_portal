# hub-profiles Specification

## Purpose

Define o que cada pessoa pode fazer dentro do Hub a partir dos grupos que ela tem no diretório corporativo, sem cadastro de usuários no próprio Hub.

## Requirements

### Requirement: Perfil de usuário
O Hub MUST tratar como usuário toda pessoa autenticada pelo Keycloak, independentemente dos grupos que ela tenha.

#### Scenario: Pessoa sem nenhum grupo conhecido
- **WHEN** uma pessoa sem grupo de admin e sem grupo dono de sistema faz login
- **THEN** ela entra no Hub como usuário e vê a tela inicial

### Requirement: Perfil de admin por grupo configurado
O Hub MUST tratar como admin a pessoa que pertence ao grupo cujo nome está definido na configuração do Hub. O nome padrão desse grupo MUST ser `hub-admins`.

#### Scenario: Pessoa no grupo de admin
- **WHEN** uma pessoa que pertence ao grupo configurado faz login
- **THEN** ela tem acesso às telas e operações de administração

#### Scenario: Nome do grupo alterado na configuração
- **WHEN** o Hub é configurado com outro nome de grupo de admin
- **THEN** só quem pertence a esse outro grupo é tratado como admin

### Requirement: Perfil de dono de sistema
O Hub MUST tratar como dono de um sistema a pessoa que pertence ao grupo indicado como dono daquele sistema. O perfil de dono MUST valer apenas para os sistemas cujo grupo dono a pessoa integra.

#### Scenario: Dono de um sistema
- **WHEN** uma pessoa pertence ao grupo dono do sistema A e não ao do sistema B
- **THEN** ela é dona do sistema A e não tem nenhum poder sobre o sistema B

### Requirement: Perfis acompanham os grupos atuais
O Hub MUST derivar os perfis dos grupos atuais da pessoa, sem guardar perfis atribuídos. Uma mudança de grupo no diretório MUST refletir no Hub na renovação seguinte da sessão, sem ação de um admin.

#### Scenario: Pessoa removida do grupo de admin
- **WHEN** uma pessoa é removida do grupo de admin no diretório e a sessão dela é renovada
- **THEN** as operações de administração passam a ser recusadas para ela

#### Scenario: Não existe promoção dentro do Hub
- **WHEN** um admin procura no Hub uma forma de tornar outra pessoa admin ou dona
- **THEN** não existe tal operação; a mudança é feita alterando os grupos no diretório

### Requirement: Operações de administração restritas a admins
O Hub MUST recusar com status 403 toda operação de administração pedida por quem não é admin, tanto nas telas quanto nas APIs.

#### Scenario: Usuário comum chama uma operação de administração
- **WHEN** uma pessoa sem perfil de admin tenta aprovar um sistema, emitir uma chave de registro ou consultar a auditoria
- **THEN** a operação é recusada com status 403 e nada é alterado

#### Scenario: Telas de administração para quem não é admin
- **WHEN** uma pessoa sem perfil de admin usa o Hub
- **THEN** as opções de administração não são exibidas

### Requirement: Poderes do dono de sistema
O Hub MUST permitir ao dono editar os dados de apresentação e gerenciar as roles, as permissões das roles e as concessões dos sistemas de que é dono. O Hub MUST recusar ao dono que não é admin as demais operações de administração, inclusive sobre os próprios sistemas.

#### Scenario: Dono edita a descrição do próprio sistema
- **WHEN** um dono altera a descrição de um sistema de que é dono
- **THEN** a alteração é aceita

#### Scenario: Dono concede uma role no próprio sistema
- **WHEN** um dono concede uma role do seu sistema a um grupo
- **THEN** a concessão é aceita

#### Scenario: Dono tenta aprovar ou desativar
- **WHEN** um dono que não é admin tenta aprovar, recusar, desativar ou trocar o grupo dono de um sistema
- **THEN** a operação é recusada com status 403

#### Scenario: Dono tenta editar sistema alheio
- **WHEN** um dono tenta editar os dados ou o acesso de um sistema cujo grupo dono ele não integra
- **THEN** a operação é recusada com status 403

### Requirement: Pessoa consulta a própria identidade
O Hub MUST informar à pessoa logada o seu nome e os perfis que ela tem no momento.

#### Scenario: Consulta da própria identidade
- **WHEN** a aplicação web consulta os dados da pessoa logada
- **THEN** recebe o nome, a indicação de admin ou não, e a lista dos sistemas de que ela é dona

### Requirement: Área Meus sistemas
O Hub MUST oferecer a cada dono uma área que lista os sistemas aprovados e desativados de que é dono, com acesso à edição da apresentação e à gestão de acesso de cada um. A área MUST NOT ser exibida a quem não é dono de nenhum sistema.

#### Scenario: Dono abre a área
- **WHEN** um dono de dois sistemas abre Meus sistemas
- **THEN** vê os dois, cada um com o estado e os atalhos para apresentação e acesso

#### Scenario: Pessoa que não é dona
- **WHEN** uma pessoa que não é dona de nenhum sistema usa o Hub
- **THEN** a opção Meus sistemas não aparece
