# Spec Delta

## MODIFIED Requirements

### Requirement: Reconstrução do espelho
O Hub MUST permitir que um admin reconstrua o espelho de um sistema no serviço de autorização a partir dos dados do Hub, que são a fonte da verdade para roles, permissões e concessões. A reconstrução MUST NOT mexer nas relações que o sistema gravou pela API de autorização.

#### Scenario: Espelho divergente
- **WHEN** o espelho de um sistema perdeu dados e um admin pede a reconstrução
- **THEN** o espelho passa a conter exatamente as roles, permissões e concessões registradas no Hub

#### Scenario: Relações do sistema preservadas
- **WHEN** o cadastro-pets gravou que `pet:7` pertence a `clinic:centro` e um admin reconstrói o espelho
- **THEN** essa relação continua valendo depois da reconstrução
