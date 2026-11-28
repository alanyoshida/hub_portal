# system-proxy Specification

## Purpose

Leva as pessoas do Hub aos sistemas: o gateway encaminha as requisições pela rota de cada sistema aprovado, barra quem não tem acesso e entrega ao sistema a identidade com as permissões gerais.

## Requirements

### Requirement: Encaminhamento pela rota
O gateway MUST encaminhar toda requisição cujo primeiro segmento do caminho é a rota de um sistema aprovado para o endereço interno desse sistema, mantendo o caminho completo, a query string, o método e o corpo.

#### Scenario: Página do sistema
- **WHEN** uma pessoa com acesso abre `/cadastro-pets/pets?pagina=2`
- **THEN** o sistema recebe exatamente `/cadastro-pets/pets?pagina=2` e a resposta dele chega ao navegador

#### Scenario: Rota de sistema que não está aprovado
- **WHEN** alguém abre a rota de um sistema pendente, recusado ou desativado
- **THEN** o gateway não encaminha a requisição ao sistema e o Hub mostra que a página não existe

### Requirement: Sessão exigida nas rotas de sistema
Requisições para rotas de sistema sem sessão válida MUST seguir as mesmas regras das telas do Hub: páginas levam ao login e voltam ao endereço original; chamadas que não são de navegação recebem 401.

#### Scenario: Link direto sem sessão
- **WHEN** uma pessoa sem sessão abre um link direto para `/cadastro-pets/pets/7`
- **THEN** ela passa pelo login e volta a `/cadastro-pets/pets/7`

#### Scenario: Chamada de API sem sessão
- **WHEN** o frontend do sistema faz uma chamada com sessão expirada
- **THEN** recebe 401, sem redirecionamento

### Requirement: Barragem na entrada
O gateway MUST recusar com status 403, sem encaminhar, toda requisição de uma pessoa sem acesso ao sistema. Uma navegação recusada MUST mostrar uma página do Hub explicando que a pessoa não tem acesso e a quem pedir.

#### Scenario: Pessoa sem role
- **WHEN** uma pessoa sem nenhuma role no cadastro-pets abre `/cadastro-pets/`
- **THEN** recebe uma página do Hub com status 403 e o sistema não recebe a requisição

#### Scenario: Acesso retirado
- **WHEN** a concessão que dava acesso a uma pessoa é retirada enquanto ela usa o sistema
- **THEN** em poucos segundos as requisições dela passam a ser recusadas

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
O gateway MUST remover das requisições encaminhadas os cookies do Hub e qualquer cabeçalho de identidade vindo do navegador.

#### Scenario: Cookie de sessão
- **WHEN** o navegador envia o cookie de sessão do Hub para uma rota de sistema
- **THEN** o sistema não recebe esse cookie

### Requirement: Sistema indisponível
Quando o sistema não responde, o gateway MUST responder com status 502 e uma página do Hub informando que o sistema está indisponível.

#### Scenario: Pod fora do ar
- **WHEN** o endereço interno de um sistema aprovado não aceita conexões
- **THEN** a pessoa vê a página de sistema indisponível com status 502

### Requirement: Conexões de longa duração
O gateway MUST encaminhar conexões WebSocket e respostas em streaming sem acumular a resposta inteira antes de repassá-la.

#### Scenario: WebSocket
- **WHEN** o frontend de um sistema abre um WebSocket na própria rota
- **THEN** a conexão é estabelecida com o sistema através do gateway
