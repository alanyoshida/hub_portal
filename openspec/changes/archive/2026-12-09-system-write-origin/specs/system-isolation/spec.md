# Spec Delta

## MODIFIED Requirements

### Requirement: Escritas no Hub só da própria origem
O Hub MUST recusar com status 403, sem executar, toda requisição que muda dados ou encerra a sessão e que o navegador indica ter vindo de outra origem, inclusive da origem de um sistema. O mesmo vale para toda escrita na origem de um sistema, sob `/_hub/` ou nos caminhos do próprio sistema, que MUST vir da própria origem desse sistema; o gateway MUST recusá-la antes de conferir a sessão e sem encaminhá-la ao sistema. A API de registro, chamada por pipelines no endereço do Hub, fica fora dessa regra.

#### Scenario: Formulário de outro site
- **WHEN** uma página de outra origem envia um formulário que aprova um sistema no Hub, com o navegador de uma admin logada
- **THEN** o Hub responde 403 e nada é aprovado

#### Scenario: Saída forçada por outro sistema
- **WHEN** uma página da agenda faz o navegador de carla enviar a saída para o endereço do cadastro-pets
- **THEN** a saída é recusada com 403 e a sessão continua

#### Scenario: Escrita forjada por outro sistema
- **WHEN** uma página da agenda faz o navegador de carla enviar `POST /api/pets` ao endereço do cadastro-pets, com `Sec-Fetch-Site: same-site`
- **THEN** o gateway responde 403 e o cadastro-pets não recebe a requisição

#### Scenario: Escrita da própria página do sistema
- **WHEN** a página do cadastro-pets envia `POST /api/pets` ao próprio endereço, com `Sec-Fetch-Site: same-origin`
- **THEN** o gateway encaminha a requisição ao sistema

#### Scenario: Pipeline registra o sistema
- **WHEN** um pipeline chama a API de registro sem cabeçalhos de navegador
- **THEN** a chamada é atendida como hoje
