# Spec Delta

## MODIFIED Requirements

### Requirement: Logout
O Hub MUST oferecer uma ação de sair que encerra a sessão no Hub, as sessões dos sistemas que vieram dela e a sessão da pessoa no Keycloak. A ação MUST estar disponível na tela do Hub e no menu dentro de qualquer sistema.

#### Scenario: Pessoa sai do Hub
- **WHEN** a pessoa aciona a opção de sair
- **THEN** a sessão do Hub deixa de existir, a sessão no Keycloak é encerrada e abrir o Hub de novo exige novo login

#### Scenario: Cookie antigo após sair
- **WHEN** uma requisição chega com o cookie de uma sessão que já foi encerrada
- **THEN** ela é tratada como requisição sem sessão

#### Scenario: Saída pelo menu de um sistema
- **WHEN** carla sai pelo menu dentro do cadastro-pets
- **THEN** a sessão do Hub e as sessões de todos os sistemas dela terminam, a sessão no Keycloak é encerrada e ela termina na tela de saída do Hub
