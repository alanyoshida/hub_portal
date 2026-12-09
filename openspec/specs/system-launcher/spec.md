# system-launcher Specification

## Purpose

Apresenta a cada pessoa, logo após o login, os sistemas que ela pode ver, em forma de cards, servindo de porta de entrada única para os sistemas gerenciados pelo Hub.

## Requirements

### Requirement: Tela inicial com cards
O Hub MUST exibir como tela inicial, após o login, um card para cada sistema que a pessoa pode ver.

#### Scenario: Pessoa com sistemas visíveis
- **WHEN** uma pessoa que pode ver dois sistemas abre o Hub
- **THEN** a tela inicial exibe dois cards, um para cada sistema

### Requirement: Conteúdo do card
Cada card MUST exibir o nome, a descrição e a imagem do sistema, e MUST levar ao endereço do sistema quando acionado.

#### Scenario: Card completo
- **WHEN** um sistema tem nome, descrição e imagem
- **THEN** o card exibe os três e aponta para o endereço do sistema, como `https://cadastro-pets.sistemas.empresa/`

#### Scenario: Sistema sem imagem
- **WHEN** um sistema não tem imagem cadastrada
- **THEN** o card exibe uma imagem padrão no lugar

### Requirement: Somente sistemas aprovados aparecem
O Hub MUST exibir cards apenas de sistemas no estado aprovado. Sistemas pendentes, recusados ou desativados MUST NOT aparecer na tela inicial de ninguém.

#### Scenario: Sistema pendente
- **WHEN** um sistema está pendente de aprovação
- **THEN** nenhum card dele aparece na tela inicial, nem para admins nem para o time que o registrou

#### Scenario: Sistema desativado
- **WHEN** um admin desativa um sistema que aparecia na tela inicial
- **THEN** o card deixa de aparecer para todos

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

### Requirement: Tela inicial sem sistemas
O Hub MUST exibir uma mensagem explicativa quando a pessoa não pode ver nenhum sistema, em vez de uma tela em branco.

#### Scenario: Usuário sem sistemas
- **WHEN** uma pessoa que não pode ver nenhum sistema abre a tela inicial
- **THEN** vê uma mensagem informando que ainda não há sistemas disponíveis para ela
