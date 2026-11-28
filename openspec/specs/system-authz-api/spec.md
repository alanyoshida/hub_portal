# system-authz-api Specification

## Purpose

Dá aos sistemas atrás do Hub um jeito único de aplicar regras de acesso por registro: checar, listar e gravar relações no próprio espaço de autorização, sem nunca receber credenciais do motor de autorização nem alcançar o espaço de outro sistema.

## Requirements

### Requirement: Checagem com o token da pessoa
O Hub MUST oferecer aos sistemas uma checagem que recebe o token de identidade que o sistema recebeu do gateway e uma lista de pares relação e objeto, e responde, para cada par, se a pessoa tem a relação com o objeto. O sistema consultado MUST ser o da audiência do token.

#### Scenario: Pessoa da clínica dona
- **WHEN** o cadastro-pets pergunta, com o token de carla, se ela é `editor` de `pet:7`, e o pet 7 é da clínica de carla
- **THEN** a resposta é verdadeira

#### Scenario: Token inválido
- **WHEN** a checagem chega sem token, com token expirado, adulterado ou emitido para o admin do Hub
- **THEN** ela é recusada com status 401

### Requirement: Grupos da pessoa entram na checagem
As checagens MUST considerar os grupos da pessoa presentes no token, de modo que relações concedidas a um grupo valham para seus integrantes.

#### Scenario: Clínica concedida a um grupo
- **WHEN** a clínica Centro tem como membros o grupo veterinarios e carla é de veterinarios
- **THEN** carla é membro da clínica Centro nas checagens

### Requirement: Leitura sem atraso
O sistema MUST poder pedir que uma checagem ignore resultados guardados em cache e leia o estado mais recente, para ações sensíveis.

#### Scenario: Exclusão logo após mudança
- **WHEN** o sistema checa a exclusão de um pet pedindo leitura sem atraso logo depois de mudar a clínica dele
- **THEN** a resposta reflete a mudança

### Requirement: Listagem de objetos
O Hub MUST oferecer aos sistemas, com o token da pessoa, a lista dos objetos de um tipo do sistema com os quais a pessoa tem uma relação.

#### Scenario: Pets que a pessoa pode editar
- **WHEN** o cadastro-pets lista os `pet` com relação `editor` para carla
- **THEN** recebe os pets das clínicas de carla e nenhum outro

### Requirement: Gravação de relações com credencial de execução
O Hub MUST oferecer aos sistemas a gravação e a remoção de relações, autenticadas pela credencial de execução do sistema. Uma credencial ausente, desconhecida ou revogada MUST receber 401.

#### Scenario: Pet ligado à clínica
- **WHEN** o cadastro-pets grava, com a sua credencial, que `pet:7` pertence a `clinic:centro`
- **THEN** a relação passa a valer nas checagens seguintes

#### Scenario: Credencial revogada
- **WHEN** o sistema grava com uma credencial revogada
- **THEN** a gravação é recusada com status 401 e nada muda

### Requirement: Só os tipos do próprio sistema
Checagens, listagens e gravações MUST envolver apenas objetos de tipos declarados pelo próprio sistema. Nas gravações, o sujeito MUST ser uma pessoa, os integrantes de um grupo ou um objeto de tipo do próprio sistema. O Hub MUST recusar com status 400 chamadas sobre `user`, `group`, `role` ou `system`, e qualquer gravação que conceda roles ou acesso ao sistema.

#### Scenario: Sistema tenta se dar acesso
- **WHEN** um sistema tenta gravar uma relação sobre `role` ou `system`
- **THEN** a gravação é recusada com status 400 e nada muda

#### Scenario: Checagem de permissão geral
- **WHEN** um sistema checa pela API uma relação de `system`
- **THEN** a checagem é recusada com status 400, porque as permissões gerais já vêm no token

### Requirement: Isolamento entre sistemas
O sistema afetado por uma chamada MUST ser determinado só pela audiência do token ou pela credencial, nunca por um campo da requisição. Um sistema MUST NOT ler nem gravar no espaço de outro.

#### Scenario: Credencial de um sistema, objeto de outro
- **WHEN** o sistema A tenta gravar um objeto cujo tipo só o sistema B declara
- **THEN** a gravação é recusada com status 400, porque o tipo não pertence a A

### Requirement: Sistema sem espaço de autorização
Chamadas de um sistema que não está aprovado ou desativado, ou que ainda não tem espaço de autorização, MUST receber status 409.

#### Scenario: Sistema pendente
- **WHEN** um sistema ainda pendente grava relações com uma credencial válida
- **THEN** a gravação é recusada com status 409

### Requirement: Credenciais de execução
O Hub MUST permitir que admins e o grupo dono de um sistema emitam e revoguem credenciais de execução daquele sistema. O valor MUST aparecer só na resposta da emissão e MUST NOT ser recuperável depois. Uma credencial revogada MUST deixar de ser aceita imediatamente.

#### Scenario: Dono emite a credencial
- **WHEN** o dono do cadastro-pets emite uma credencial de execução
- **THEN** o valor aparece uma vez e a credencial passa a constar na lista, sem o valor

#### Scenario: Pessoa sem poder sobre o sistema
- **WHEN** uma pessoa que não é admin nem dona tenta emitir ou revogar uma credencial
- **THEN** a operação é recusada com status 403
