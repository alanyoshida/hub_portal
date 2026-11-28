# permission-model Specification

## Purpose

Define como cada sistema declara, como código, as permissões que existem nele, e como o Hub valida, guarda e publica esse modelo para que as permissões possam ser concedidas.

## Requirements

### Requirement: Publicação do modelo pelo pipeline
O Hub MUST oferecer uma API pela qual o pipeline, autenticado com a chave de registro ligada ao sistema, publica o modelo de permissões do sistema escrito como um módulo da linguagem de modelagem do OpenFGA.

#### Scenario: Primeira publicação
- **WHEN** o pipeline de um sistema registrado publica um modelo válido
- **THEN** o Hub guarda o modelo como versão 1 e responde com a lista de permissões que ele declara

#### Scenario: Publicação sem chave ligada a sistema
- **WHEN** a publicação chega com uma chave que ainda não tem sistema ligado, ou sem chave válida
- **THEN** ela é recusada (403 para chave sem sistema, 401 para chave ausente, desconhecida ou revogada) e nada é guardado

### Requirement: Formato do modelo nesta etapa
O módulo do sistema MUST estender o tipo `system` com as permissões gerais e MAY declarar tipos próprios para regras por registro. Cada permissão geral (relação do tipo `system`) MUST ser atribuível somente a `role#assignee`. Os tipos próprios MAY ter relações diretas a `user`, `group#member` e aos tipos do próprio sistema, e relações derivadas entre elas, mas MUST NOT referir `role` nem `system`. Nomes de permissões e de tipos próprios MUST usar letras minúsculas, números e sublinhado, começando por letra. O Hub MUST recusar com status 400 qualquer outro conteúdo, indicando o problema.

#### Scenario: Modelo com tipo extra
- **WHEN** o módulo declara `type clinic` com `define member: [user, group#member]` e `type pet` com `define clinic: [clinic]` e `define editor: member from clinic`
- **THEN** a publicação é aceita e as permissões gerais continuam sendo só as relações de `system`

#### Scenario: Tipo próprio referindo role
- **WHEN** uma relação de um tipo próprio aceita `role#assignee` ou se apoia em `system`
- **THEN** a publicação é recusada com status 400 indicando a relação

#### Scenario: Relação com outro tipo de atribuição
- **WHEN** uma relação do tipo `system` aceita `user` diretamente ou é derivada de outra relação
- **THEN** a publicação é recusada com status 400 indicando a relação

#### Scenario: Módulo que não compila
- **WHEN** o texto enviado tem erro de sintaxe
- **THEN** a publicação é recusada com status 400 e a resposta traz a linha do erro

### Requirement: Nomes reservados ao Hub
O módulo do sistema MUST NOT declarar os tipos `user`, `group` e `role` nem a relação `access`, que o Hub usa no modelo base.

#### Scenario: Sistema declara a relação reservada
- **WHEN** o módulo declara a relação `access` no tipo `system`
- **THEN** a publicação é recusada com status 400

### Requirement: Versões do modelo
O Hub MUST guardar cada modelo publicado como uma nova versão do sistema e usar sempre a mais recente. Republicar exatamente o mesmo texto MUST NOT criar versão nova.

#### Scenario: Nova versão
- **WHEN** o pipeline publica um modelo diferente do atual
- **THEN** o Hub cria a versão seguinte e passa a usá-la

#### Scenario: Republicação idêntica
- **WHEN** o pipeline publica o mesmo texto da versão atual
- **THEN** a resposta confirma a versão atual, sem criar outra e sem registro de auditoria

### Requirement: Permissão removida do modelo
Quando uma nova versão deixa de declarar uma permissão, o Hub MUST retirar essa permissão de todas as roles do sistema e MUST informar na resposta da publicação quais roles foram afetadas.

#### Scenario: Permissão retirada
- **WHEN** a nova versão não declara mais `pets_excluir`, que a role Operador tinha
- **THEN** Operador deixa de ter `pets_excluir`, e a resposta da publicação lista Operador como afetada

### Requirement: Consulta das permissões do sistema
O Hub MUST permitir que admins e donos do sistema consultem as permissões declaradas pela versão atual do modelo, a versão e a data da publicação.

#### Scenario: Sistema ainda sem modelo
- **WHEN** um admin consulta as permissões de um sistema que nunca publicou modelo
- **THEN** recebe uma lista vazia e a indicação de que o modelo ainda não foi publicado
