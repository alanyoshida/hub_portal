# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Área Meus sistemas
O Hub MUST oferecer a cada dono uma área que lista os sistemas aprovados e desativados de que é dono, com acesso à edição da apresentação e à gestão de acesso de cada um. A área MUST NOT ser exibida a quem não é dono de nenhum sistema.

#### Scenario: Dono abre a área
- **WHEN** um dono de dois sistemas abre Meus sistemas
- **THEN** vê os dois, cada um com o estado e os atalhos para apresentação e acesso

#### Scenario: Pessoa que não é dona
- **WHEN** uma pessoa que não é dona de nenhum sistema usa o Hub
- **THEN** a opção Meus sistemas não aparece
