# Spec Delta

## MODIFIED Requirements

### Requirement: Conteúdo do card
Cada card MUST exibir o nome, a descrição e a imagem do sistema, e MUST levar ao endereço do sistema quando acionado.

#### Scenario: Card completo
- **WHEN** um sistema tem nome, descrição e imagem
- **THEN** o card exibe os três e aponta para o endereço do sistema, como `https://cadastro-pets.sistemas.empresa/`

#### Scenario: Sistema sem imagem
- **WHEN** um sistema não tem imagem cadastrada
- **THEN** o card exibe uma imagem padrão no lugar
