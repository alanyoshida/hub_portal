# continuous-integration Specification

## Purpose

A CI do Hub verifica, a cada mudança, o mesmo que quem desenvolve verifica na própria máquina: análise estática, aplicação web, testes de integração e de ponta a ponta com os serviços reais, o exemplo com o template e o Hub implantado num cluster Kubernetes.

## Requirements

### Requirement: Quando a CI roda
A CI MUST rodar a cada envio ao `main`, a cada pull request para o `main` e sob demanda. Uma execução de pull request MUST ser cancelada quando um envio mais novo chega ao mesmo pull request.

#### Scenario: Pull request
- **WHEN** alguém abre ou atualiza um pull request para o `main`
- **THEN** todas as verificações da CI rodam sobre o código do pull request

#### Scenario: Envio novo no mesmo pull request
- **WHEN** um pull request recebe um envio enquanto a execução anterior ainda roda
- **THEN** a execução anterior é cancelada e só a nova continua

### Requirement: Verificações estáticas
A CI MUST falhar quando o código Go não estiver formatado com `gofmt`, quando `go vet` acusar problemas (inclusive no código dos testes de ponta a ponta), quando um workflow não passar no `actionlint` ou quando as specs do OpenSpec não forem válidas. As mesmas verificações MUST poder rodar localmente com um comando.

#### Scenario: Arquivo sem formatar
- **WHEN** uma mudança traz um arquivo Go que `gofmt` reformataria
- **THEN** a CI falha nomeando o arquivo

#### Scenario: Na máquina local
- **WHEN** quem desenvolve roda `make lint`
- **THEN** as mesmas verificações estáticas da CI rodam localmente

### Requirement: Aplicação web
A CI MUST instalar as dependências da aplicação web pelo lockfile e compilá-la, falhando em erro de tipo ou de build.

#### Scenario: Erro de tipo
- **WHEN** uma mudança introduz um erro de TypeScript na aplicação web
- **THEN** a CI falha

### Requirement: Testes com os serviços reais
A CI MUST subir o ambiente local (Postgres, Keycloak e OpenFGA) e rodar todos os testes Go e os testes de ponta a ponta contra ele, com o login no Keycloak como uma pessoa faria. Em falha, MUST mostrar os logs do gateway, do admin e dos serviços.

#### Scenario: Teste de integração quebrado
- **WHEN** uma mudança quebra um teste que usa o Postgres ou o OpenFGA
- **THEN** a CI falha

#### Scenario: Falha de ponta a ponta
- **WHEN** um teste de ponta a ponta falha
- **THEN** a execução mostra os logs do gateway, do admin e dos contêineres do ambiente local

### Requirement: Exemplo e template
A CI MUST rodar os testes do sistema de exemplo, os testes do modelo de permissões dele e o teste do template preenchido com o exemplo, com o Hub local e a suíte de conformidade.

#### Scenario: Template quebrado
- **WHEN** uma mudança faz o template deixar de funcionar com o exemplo
- **THEN** a CI falha

### Requirement: Hub no Kubernetes
A CI MUST implantar o Hub e o sistema de exemplo num cluster kind com os mesmos manifests e scripts do desenvolvimento local e rodar a verificação do cluster: isolamento de rede do admin e do exemplo, sessão entre réplicas do gateway, API de autorização alcançável, exemplo de ponta a ponta, revogação de credencial e notificações. Em falha, MUST mostrar o estado e os logs dos pods.

#### Scenario: Manifest quebrado
- **WHEN** uma mudança impede o Hub de subir no cluster ou quebra a NetworkPolicy
- **THEN** a CI falha e mostra o estado e os logs dos pods

#### Scenario: Subida sem port-forward
- **WHEN** um script sobe o cluster com `scripts/kind-up.sh --no-forward`
- **THEN** o script termina com o Hub implantado, sem ficar preso no port-forward
