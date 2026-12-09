# Spec Delta

## ADDED Requirements

### Requirement: CI do template
O repositório template MUST trazer uma CI que, em todo push e pull request, testa o modelo de permissões e roda a conformidade contra o sistema construído pelo `Dockerfile` da raiz, e que, num push na branch principal, registra o sistema e publica o modelo quando o repositório tem o endereço do Hub e a chave de registro. A CI MUST NOT falhar por falta da chave ou do `Dockerfile`; nesses casos, avisa o que não rodou.

#### Scenario: CI de um sistema
- **WHEN** alguém faz push num repositório criado do template, com um `Dockerfile` que serve o sistema na porta do `upstream`
- **THEN** a CI testa o modelo, sobe o sistema pela imagem e falha se alguma verificação da conformidade falhar, mostrando a saída do sistema

#### Scenario: Repositório ainda sem Hub
- **WHEN** a CI roda na branch principal sem o endereço do Hub ou sem a chave de registro
- **THEN** ela avisa que o registro não foi feito e não falha

#### Scenario: Repositório recém-criado
- **WHEN** o repositório ainda não tem `Dockerfile` na raiz
- **THEN** a CI testa o modelo, avisa que a conformidade não rodou e não falha
