# Spec Delta

## MODIFIED Requirements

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
