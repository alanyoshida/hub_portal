# contract-kit Specification

## Purpose

Entrega aos times, e aos agentes de LLM que escrevem os sistemas, tudo o que é preciso para cumprir o contrato com o Hub em qualquer stack: instruções, um ambiente local que se comporta como o Hub e uma verificação automática que roda no pipeline.

## Requirements

### Requirement: Emulador entrega a identidade
O emulador local do gateway MUST encaminhar as requisições ao sistema em desenvolvimento com um token de identidade assinado, no mesmo formato do Hub, para a pessoa, os grupos e as permissões escolhidos na configuração, e MUST publicar as chaves públicas no mesmo caminho do Hub.

#### Scenario: Pessoa simulada
- **WHEN** a configuração escolhe a pessoa Carla com o grupo veterinarios e a permissão `pets_ler`
- **THEN** o sistema recebe um token válido com esses dados e audiência igual à rota configurada

#### Scenario: Troca de pessoa
- **WHEN** quem desenvolve escolhe outra pessoa da configuração
- **THEN** as requisições seguintes chegam com a identidade dessa pessoa, sem reiniciar o emulador

### Requirement: Emulador serve o sistema na raiz
O emulador MUST servir o sistema na raiz de uma origem só dele e repassar o caminho como foi pedido, sem prefixo, como o gateway faz. Na mesma origem, o emulador MUST reservar para si apenas o caminho `/_hub/`.

#### Scenario: Link interno
- **WHEN** a página do sistema aponta para `/pets/7`
- **THEN** o emulador entrega essa requisição ao sistema com o mesmo caminho

#### Scenario: Caminho reservado
- **WHEN** quem desenvolve abre `/_hub/dev` no endereço do emulador
- **THEN** quem responde é o emulador, com a escolha da pessoa simulada, e o sistema não recebe a requisição

### Requirement: Emulador imita a API de autorização
O emulador MUST oferecer a mesma API de autorização do Hub, aplicada ao modelo de permissões do repositório do sistema e a relações iniciais declaradas na configuração.

#### Scenario: Regra por registro em desenvolvimento
- **WHEN** o sistema grava e checa relações pelo emulador
- **THEN** os resultados seguem o modelo do repositório, como seguiriam no Hub

### Requirement: Suíte de conformidade
A suíte de conformidade MUST testar um sistema em execução, só por HTTP, e falhar quando o sistema: atende sem token; atende com token de outra audiência, expirado ou assinado por outra chave; atende uma ação sem a permissão que o roteiro do sistema exige; não responde na raiz.

#### Scenario: Sistema que esqueceu de validar o token
- **WHEN** a suíte roda contra um sistema que responde 200 sem token
- **THEN** a suíte falha e aponta a verificação e o caminho

#### Scenario: Sistema conforme
- **WHEN** a suíte roda contra o sistema de exemplo
- **THEN** todas as verificações passam

### Requirement: Roteiro de conformidade declarado pelo sistema
Cada sistema MUST declarar, num arquivo do seu repositório, os caminhos que a suíte deve exercitar e a permissão que cada um exige. A suíte MUST usar esse arquivo para escolher as verificações de permissão e MUST recusar um roteiro com caminho que não começa por `/` ou que começa por `/_hub/`.

#### Scenario: Rota protegida
- **WHEN** o roteiro diz que `DELETE /api/pets/1` exige `pets_excluir`
- **THEN** a suíte espera recusa sem essa permissão e aceitação com ela

#### Scenario: Roteiro com o prefixo antigo ou caminho reservado
- **WHEN** o roteiro declara `/_hub/menu.js` como caminho a verificar
- **THEN** a suíte recusa o roteiro antes de rodar, apontando o caminho

### Requirement: Repositório template
O Hub MUST oferecer um repositório template, independente de stack, com o `AGENTS.md`, os arquivos do contrato (dados de registro, modelo de permissões com testes, roteiro de conformidade), o ambiente local com o emulador e o passo de pipeline que testa o modelo, roda a conformidade, registra o sistema e publica o modelo. O template MUST estar publicado como repositório template próprio, sincronizado com a versão do Hub, e MUST funcionar sem o código do Hub: com as ferramentas instaladas ou com as imagens publicadas.

#### Scenario: Novo sistema a partir do template
- **WHEN** um time cria um repositório a partir do template e preenche os arquivos do contrato
- **THEN** consegue rodar o sistema atrás do emulador e o passo de pipeline sem escrever nada específico do Hub

#### Scenario: Sem as ferramentas instaladas
- **WHEN** quem desenvolve não tem `hub-dev-gateway` nem `hub-conformance` no `PATH`
- **THEN** `make dev` e `make conformance` usam as imagens publicadas e funcionam igual

### Requirement: Instruções para agentes
O `AGENTS.md` do template MUST descrever, de forma independente de linguagem, como validar o token, como usar as permissões gerais, como aplicar regras por registro pela API do Hub, como enviar notificações pela API do Hub, que o sistema serve na raiz da própria origem e deixa `/_hub/` para o Hub, o que o menu injetado exige da página e como rodar o emulador e a conformidade antes de entregar.

#### Scenario: Agente segue as instruções
- **WHEN** um agente implementa um sistema seguindo o `AGENTS.md`
- **THEN** encontra no arquivo cada regra que a suíte de conformidade verifica

### Requirement: Emulador mostra o menu
O emulador local MUST injetar o mesmo menu do Hub nas páginas do sistema, nas mesmas condições do gateway, com a pessoa escolhida e o próprio sistema como sistema disponível.

#### Scenario: Sistema visto como no Hub
- **WHEN** quem desenvolve abre o sistema pelo emulador
- **THEN** a página traz o ícone do menu, que abre com o nome da pessoa escolhida

### Requirement: Conformidade com o menu
A suíte de conformidade MUST falhar quando a página inicial do sistema envia uma política de segurança de conteúdo (CSP) que impediria o menu: `script-src` ou `connect-src` (ou `default-src`, na falta deles) sem `'self'`.

#### Scenario: CSP sem 'self'
- **WHEN** a página inicial do sistema envia `Content-Security-Policy: script-src 'nonce-abc'`
- **THEN** a suíte falha e aponta que a CSP bloqueia o menu do Hub

#### Scenario: Sem CSP ou com 'self'
- **WHEN** a página não envia CSP, ou envia `default-src 'self'`
- **THEN** a verificação do menu passa

### Requirement: Emulador recebe notificações
O emulador local MUST aceitar as notificações que o sistema envia, pela mesma API e com as mesmas validações do Hub, e MUST mostrá-las no menu da pessoa escolhida, inclusive o aviso de urgente.

#### Scenario: Notificação em desenvolvimento
- **WHEN** o sistema em desenvolvimento envia uma notificação para a pessoa escolhida no emulador
- **THEN** o contador do menu aumenta e a notificação aparece no painel

### Requirement: Ferramentas publicadas
O Hub MUST publicar as imagens do emulador local e da suíte de conformidade num registry público, para amd64 e arm64, a cada mudança no `main` (etiqueta `main`) e a cada versão (etiqueta da versão), e MUST permitir instalar as duas ferramentas com `go install`.

#### Scenario: Nova versão do Hub
- **WHEN** o Hub recebe a tag `v1.2.0`
- **THEN** as imagens `hub-dev-gateway:v1.2.0` e `hub-conformance:v1.2.0` ficam disponíveis no registry público

### Requirement: Chave local estável
O emulador local e a suíte de conformidade MUST assinar os tokens com a mesma chave de desenvolvimento em toda execução, para que um sistema possa rodar a suíte várias vezes sem reiniciar. Essa chave MUST NOT ser usada pelo Hub.

#### Scenario: Conformidade duas vezes seguidas
- **WHEN** quem desenvolve roda a suíte duas vezes com o mesmo sistema no ar
- **THEN** os tokens da segunda execução são aceitos pelas chaves que o sistema guardou na primeira

### Requirement: Roteiro com valores e pessoas
O roteiro de conformidade MUST permitir guardar campos de uma resposta para usá-los no caminho, no corpo e nos cabeçalhos das verificações seguintes, e rodar uma verificação como outra pessoa do Hub local, de modo que uma regra por registro possa ser verificada esperando 403. A suíte MUST falhar a verificação da raiz quando a página inicial não responde com sucesso a um token válido.

#### Scenario: Registro criado e depois recusado a outra clínica
- **WHEN** o roteiro cria um pet guardando o `id` e depois tenta editá-lo como alguém de outra clínica esperando 403
- **THEN** a suíte usa o id criado e confere a recusa

#### Scenario: Página inicial que recusa
- **WHEN** a página inicial responde 401 a um token válido
- **THEN** as verificações "responde na raiz" e "permite o menu do Hub" falham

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
