# system-isolation Specification

## Purpose
Mantém o Hub e cada sistema em origens separadas no navegador, para que o código de um sistema não use a sessão do Hub nem leia o que pertence ao Hub ou a outros sistemas, e define a única ponte entre eles: a entrada pela sessão do Hub.

## Requirements

### Requirement: Origem própria por sistema
Cada sistema aprovado MUST ser servido num endereço próprio, formado pela rota e pelo domínio de sistemas configurado no Hub, diferente da origem do Hub e da origem de qualquer outro sistema. O Hub MUST NOT servir telas nem API do Hub nos endereços dos sistemas, além do caminho reservado `/_hub/`.

#### Scenario: Endereço do sistema
- **WHEN** o domínio de sistemas é `sistemas.empresa` e o cadastro-pets é aprovado
- **THEN** o sistema passa a ser aberto em `https://cadastro-pets.sistemas.empresa/`

#### Scenario: API do Hub no endereço de um sistema
- **WHEN** um código na página do cadastro-pets chama `/api/admin/systems` no endereço do cadastro-pets
- **THEN** a chamada chega ao próprio cadastro-pets, como qualquer outro caminho dele, e não ao Hub

#### Scenario: Host desconhecido
- **WHEN** chega ao gateway uma requisição para um nome no domínio de sistemas que não é de nenhum sistema aprovado
- **THEN** a resposta é uma página do Hub dizendo que o endereço não existe, com status 404

### Requirement: Entrada no sistema pela sessão do Hub
Uma navegação ao endereço de um sistema sem sessão desse sistema MUST passar pelo Hub, que exige a sessão do Hub (levando ao login se preciso), confere o acesso e devolve a pessoa ao mesmo caminho no sistema. A passagem MUST usar um código de uso único, válido por no máximo 60 segundos, ligado ao navegador que iniciou a entrada, e MUST NOT expor a sessão do Hub na origem do sistema.

#### Scenario: Primeira entrada com sessão no Hub
- **WHEN** carla, com sessão no Hub e acesso ao cadastro-pets, abre `https://cadastro-pets.sistemas.empresa/pets/7`
- **THEN** ela passa pelo Hub sem ver nenhuma tela e chega a `/pets/7` no cadastro-pets, com uma sessão desse sistema

#### Scenario: Primeira entrada sem sessão no Hub
- **WHEN** carla, sem sessão, abre o endereço do cadastro-pets
- **THEN** ela passa pelo login do Keycloak e chega ao caminho que tinha aberto no cadastro-pets

#### Scenario: Pessoa sem acesso
- **WHEN** uma pessoa sem role no cadastro-pets abre o endereço dele
- **THEN** ela vê, na origem do Hub, a página de que não tem acesso, com status 403, e nenhuma sessão do cadastro-pets é criada

#### Scenario: Código reaproveitado
- **WHEN** o código de entrada já usado, vencido ou de outro navegador é apresentado ao sistema
- **THEN** nenhuma sessão é criada e a pessoa recomeça a entrada pelo Hub

#### Scenario: Chamada sem sessão do sistema
- **WHEN** o código da página faz uma chamada ao sistema sem sessão do sistema
- **THEN** recebe 401, sem redirecionamento

### Requirement: Sessão do sistema presa à sessão do Hub
A sessão de um sistema MUST valer só na origem desse sistema, em cookie inacessível a scripts e restrito a conexões seguras, e MUST deixar de valer quando a sessão do Hub de onde veio termina. A sessão do Hub MUST NOT ser aceita na origem de um sistema, e a sessão de um sistema MUST NOT ser aceita no Hub nem em outro sistema.

#### Scenario: Saída do Hub
- **WHEN** carla sai do Hub com o cadastro-pets aberto em outra aba
- **THEN** a próxima requisição do cadastro-pets é tratada como sem sessão

#### Scenario: Cookie de um sistema levado a outro
- **WHEN** o identificador da sessão do cadastro-pets é enviado ao endereço da agenda
- **THEN** a agenda o trata como requisição sem sessão

### Requirement: O que a origem de um sistema alcança do Hub
Na origem de um sistema, o Hub MUST atender só o que o menu precisa: o script do menu, o nome da pessoa, os sistemas que ela pode usar, as notificações dela enviadas pelos admins e por aquele sistema, a contagem das não lidas, a leitura dessas notificações e a saída. Qualquer outro caminho sob `/_hub/` MUST responder 404.

#### Scenario: Notificação de outro sistema
- **WHEN** a agenda enviou uma notificação para carla e ela abre o menu dentro do cadastro-pets
- **THEN** o conteúdo dessa notificação não é entregue na origem do cadastro-pets; só a contagem das não lidas a inclui

#### Scenario: Caminho do Hub fora da lista
- **WHEN** um código na página do cadastro-pets chama `/_hub/auth/callback` ou `/_hub/admin` no endereço do cadastro-pets
- **THEN** a resposta é 404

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
