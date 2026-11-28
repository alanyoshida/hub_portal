# Spec Delta

## MODIFIED Requirements

### Requirement: Visibilidade dos cards por perfil
O Hub MUST exibir a uma pessoa os cards dos sistemas aprovados em que ela tem acesso, isto é, em que algum dos seus grupos recebeu alguma role. Ser admin ou dono de um sistema MUST NOT, por si só, fazer o card aparecer. Uma pessoa sem acesso a nenhum sistema MUST NOT ver nenhum card.

#### Scenario: Admin
- **WHEN** um admin sem nenhuma role abre a tela inicial
- **THEN** não vê cards; ele gerencia os sistemas pelas telas de administração

#### Scenario: Dono
- **WHEN** uma pessoa dona do sistema A, sem role em A, abre a tela inicial
- **THEN** não vê o card de A; ela gerencia A pela área Meus sistemas

#### Scenario: Pessoa com role
- **WHEN** uma pessoa cujo grupo recebeu uma role no sistema B abre a tela inicial
- **THEN** vê o card de B, desde que B esteja aprovado

#### Scenario: Consulta direta à lista de sistemas
- **WHEN** uma pessoa sem acesso a nenhum sistema consulta a API que alimenta a tela inicial
- **THEN** recebe uma lista vazia, sem nomes nem rotas de sistemas
