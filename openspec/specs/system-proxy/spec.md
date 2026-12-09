# system-proxy Specification

## Purpose

Leva as pessoas do Hub aos sistemas: o gateway encaminha as requisições pela rota de cada sistema aprovado, barra quem não tem acesso e entrega ao sistema a identidade com as permissões gerais.

## Requirements

### Requirement: Encaminhamento pelo endereço do sistema
O gateway MUST encaminhar toda requisição feita ao endereço de um sistema aprovado, fora do caminho reservado `/_hub/`, para o endereço interno desse sistema, mantendo o caminho, a query string, o método e o corpo, sem acrescentar prefixo.

#### Scenario: Página do sistema
- **WHEN** uma pessoa com acesso abre `https://cadastro-pets.sistemas.empresa/pets?pagina=2`
- **THEN** o sistema recebe exatamente `/pets?pagina=2` e a resposta dele chega ao navegador

#### Scenario: Rota de sistema que não está aprovado
- **WHEN** alguém abre o endereço de um sistema pendente, recusado ou desativado
- **THEN** o gateway não encaminha a requisição ao sistema e o Hub mostra que a página não existe

### Requirement: Sessão exigida nas rotas de sistema
Requisições ao endereço de um sistema sem sessão válida desse sistema MUST seguir as mesmas regras das telas do Hub: páginas passam pela entrada no Hub (e pelo login, se preciso) e voltam ao endereço original; chamadas que não são de navegação recebem 401.

#### Scenario: Link direto sem sessão
- **WHEN** uma pessoa sem sessão abre um link direto para `https://cadastro-pets.sistemas.empresa/pets/7`
- **THEN** ela passa pelo login e volta a `/pets/7` no cadastro-pets

#### Scenario: Chamada de API sem sessão
- **WHEN** o frontend do sistema faz uma chamada com sessão expirada
- **THEN** recebe 401, sem redirecionamento

### Requirement: Barragem na entrada
O gateway MUST recusar com status 403, sem encaminhar, toda requisição de uma pessoa sem acesso ao sistema. Uma navegação recusada MUST mostrar uma página do Hub explicando que a pessoa não tem acesso e a quem pedir, com os links apontando para o Hub.

#### Scenario: Pessoa sem role
- **WHEN** uma pessoa sem nenhuma role no cadastro-pets abre o endereço dele
- **THEN** recebe uma página do Hub com status 403 e o sistema não recebe a requisição

#### Scenario: Acesso retirado
- **WHEN** a concessão que dava acesso a uma pessoa é retirada enquanto ela usa o sistema
- **THEN** em poucos segundos as requisições dela passam a ser recusadas, e a página de recusa leva de volta ao Hub

### Requirement: Identidade com as permissões do sistema
O gateway MUST anexar a cada requisição encaminhada a um sistema o token de identidade com audiência igual à rota do sistema e um claim `permissions` com a lista das permissões gerais da pessoa naquele sistema.

#### Scenario: Permissões no token
- **WHEN** uma pessoa cujo grupo tem a role Operador, com `pets_ler` e `pets_criar`, acessa o cadastro-pets
- **THEN** o sistema recebe um token com audiência `cadastro-pets` e `permissions` igual a `["pets_criar", "pets_ler"]`

#### Scenario: Token não serve em outro sistema
- **WHEN** um sistema repassa o token recebido para outro sistema
- **THEN** o outro sistema o recusa, porque a audiência é diferente

### Requirement: Mudanças de acesso valem em segundos
Mudanças de roles, permissões e concessões MUST passar a valer nas requisições aos sistemas em no máximo 10 segundos.

#### Scenario: Permissão concedida
- **WHEN** um dono dá uma nova permissão a uma role
- **THEN** em até 10 segundos as requisições das pessoas com essa role já levam a nova permissão no token

### Requirement: O que não é repassado ao sistema
O gateway MUST remover das requisições encaminhadas os cookies do Hub, o cookie da sessão do sistema e qualquer cabeçalho de identidade vindo do navegador.

#### Scenario: Cookie de sessão
- **WHEN** o navegador envia o cookie da sessão do sistema para o endereço do cadastro-pets
- **THEN** o sistema não recebe esse cookie, mas recebe os cookies que ele mesmo definiu

### Requirement: Sistema indisponível
Quando o sistema não responde, o gateway MUST responder com status 502 e uma página do Hub informando que o sistema está indisponível.

#### Scenario: Pod fora do ar
- **WHEN** o endereço interno de um sistema aprovado não aceita conexões
- **THEN** a pessoa vê a página de sistema indisponível com status 502

### Requirement: Conexões de longa duração
O gateway MUST encaminhar conexões WebSocket e respostas em streaming sem acumular a resposta inteira antes de repassá-la.

#### Scenario: WebSocket
- **WHEN** o frontend de um sistema abre um WebSocket no endereço do próprio sistema
- **THEN** a conexão é estabelecida com o sistema através do gateway

### Requirement: Endereços antigos levam ao endereço do sistema
Uma navegação ao Hub em `/<rota>/...`, para a rota de um sistema aprovado, MUST levar ao mesmo caminho, sem o prefixo, no endereço do sistema. Chamadas que não são de navegação a esses caminhos MUST receber 404.

#### Scenario: Favorito antigo
- **WHEN** carla abre `https://hub.empresa/cadastro-pets/pets/7?aba=vacinas`
- **THEN** o navegador vai para `https://cadastro-pets.sistemas.empresa/pets/7?aba=vacinas`

#### Scenario: Chamada antiga de API
- **WHEN** um código faz `POST https://hub.empresa/cadastro-pets/api/pets`
- **THEN** recebe 404 e nada chega ao sistema
