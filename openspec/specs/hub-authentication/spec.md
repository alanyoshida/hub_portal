# hub-authentication Specification

## Purpose

Permite que as pessoas entrem no Hub com a conta corporativa através do Keycloak, mantém a sessão delas e entrega a identidade de forma verificável aos serviços que ficam atrás do gateway.

## Requirements

### Requirement: Login pelo Keycloak
O gateway MUST autenticar as pessoas pelo Keycloak usando o Authorization Code Flow do OIDC. O Hub MUST NOT ter tela própria de usuário e senha.

#### Scenario: Acesso a uma tela sem sessão
- **WHEN** uma pessoa sem sessão abre uma tela do Hub
- **THEN** ela é redirecionada para a tela de login do Keycloak

#### Scenario: Login concluído
- **WHEN** a pessoa conclui o login no Keycloak
- **THEN** o Hub cria uma sessão e a leva ao endereço que ela tentou abrir originalmente

#### Scenario: Retorno de login inválido
- **WHEN** o retorno do Keycloak chega com o parâmetro de estado ausente, repetido ou diferente do emitido
- **THEN** o Hub recusa o retorno, não cria sessão e mostra uma mensagem de erro com opção de tentar de novo

### Requirement: Chamadas de API sem sessão
O gateway MUST responder com status 401, sem redirecionar, quando uma chamada de API do Hub chegar sem sessão válida. A API de registro de sistemas é a exceção: o gateway a encaminha sem exigir sessão e sem identidade de pessoa, e a autenticação fica a cargo da chave de registro.

#### Scenario: Chamada de API sem sessão
- **WHEN** a aplicação web faz uma chamada de API e a sessão não existe ou já terminou
- **THEN** a resposta tem status 401 e a aplicação leva a pessoa ao login

#### Scenario: Pipeline chama a API de registro
- **WHEN** um pipeline chama a API de registro sem sessão
- **THEN** o gateway encaminha a chamada ao serviço de administração sem token de identidade

### Requirement: Sessão por cookie opaco
O Hub MUST manter a sessão no servidor e entregar ao navegador apenas um identificador opaco, em cookie inacessível a scripts, restrito a conexões seguras e não enviado em requisições originadas de outros sites. Os tokens do Keycloak MUST NOT chegar ao navegador.

#### Scenario: Conteúdo do cookie
- **WHEN** uma pessoa faz login
- **THEN** o cookie recebido contém só um identificador sem significado, e nenhum token do Keycloak é exposto ao navegador

#### Scenario: Identificador desconhecido
- **WHEN** chega uma requisição com um identificador de sessão que não existe no servidor
- **THEN** ela é tratada como requisição sem sessão

### Requirement: Duração da sessão segue o Keycloak
A sessão do Hub MUST durar enquanto a sessão da pessoa no Keycloak for válida. O Hub MUST renovar o token do Keycloak de forma transparente e MUST encerrar a sessão quando a renovação for recusada.

#### Scenario: Renovação transparente
- **WHEN** o token do Keycloak expira e a sessão no Keycloak ainda é válida
- **THEN** o Hub renova o token sem que a pessoa perceba e a requisição é atendida

#### Scenario: Sessão encerrada no Keycloak
- **WHEN** o Keycloak recusa a renovação porque a sessão expirou ou foi encerrada
- **THEN** o Hub encerra a sessão e a próxima requisição da pessoa é tratada como sem sessão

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

### Requirement: Identidade assinada para serviços atrás do gateway
O gateway MUST anexar a cada requisição encaminhada um token assinado e de curta duração com o identificador da pessoa, o nome, os grupos e o serviço de destino. O gateway MUST publicar as chaves públicas para validação desse token.

#### Scenario: Requisição encaminhada
- **WHEN** o gateway encaminha a requisição de uma pessoa logada a um serviço interno
- **THEN** a requisição leva um token cuja assinatura é validável com as chaves públicas do gateway e que identifica a pessoa, seus grupos e o serviço de destino

#### Scenario: Token de identidade forjado pelo navegador
- **WHEN** uma requisição vinda do navegador já traz um cabeçalho de token de identidade
- **THEN** o gateway descarta esse cabeçalho e anexa o token emitido por ele

### Requirement: Serviços internos só aceitam identidade assinada
O serviço de administração MUST recusar qualquer requisição que não traga um token de identidade válido, emitido pelo gateway e destinado a ele. As únicas exceções são a checagem de saúde e a API de registro de sistemas, que é autenticada por chave de registro.

#### Scenario: Checagem de saúde
- **WHEN** a plataforma consulta a checagem de saúde do serviço de administração sem token
- **THEN** a resposta indica que o serviço está saudável e não expõe nenhum dado

#### Scenario: Requisição sem token
- **WHEN** uma requisição chega ao serviço de administração sem token de identidade
- **THEN** ela é recusada com status 401

#### Scenario: Token expirado, adulterado ou de outro destino
- **WHEN** o token está expirado, tem assinatura inválida ou foi emitido para outro serviço
- **THEN** a requisição é recusada com status 401
