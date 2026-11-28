# Spec Delta

## MODIFIED Requirements

### Requirement: Repositório template
O Hub MUST oferecer um repositório template, independente de stack, com o `AGENTS.md`, os arquivos do contrato (dados de registro, modelo de permissões com testes, roteiro de conformidade), o ambiente local com o emulador e o passo de pipeline que testa o modelo, roda a conformidade, registra o sistema e publica o modelo. O template MUST estar publicado como repositório template próprio, sincronizado com a versão do Hub, e MUST funcionar sem o código do Hub: com as ferramentas instaladas ou com as imagens publicadas.

#### Scenario: Novo sistema a partir do template
- **WHEN** um time cria um repositório a partir do template e preenche os arquivos do contrato
- **THEN** consegue rodar o sistema atrás do emulador e o passo de pipeline sem escrever nada específico do Hub

#### Scenario: Sem as ferramentas instaladas
- **WHEN** quem desenvolve não tem `hub-dev-gateway` nem `hub-conformance` no `PATH`
- **THEN** `make dev` e `make conformance` usam as imagens publicadas e funcionam igual

## ADDED Requirements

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
O roteiro de conformidade MUST permitir guardar campos de uma resposta para usá-los no caminho, no corpo e nos cabeçalhos das verificações seguintes, e rodar uma verificação como outra pessoa do Hub local, de modo que uma regra por registro possa ser verificada esperando 403. A suíte MUST falhar a verificação da rota quando a página inicial não responde com sucesso a um token válido.

#### Scenario: Registro criado e depois recusado a outra clínica
- **WHEN** o roteiro cria um pet guardando o `id` e depois tenta editá-lo como alguém de outra clínica esperando 403
- **THEN** a suíte usa o id criado e confere a recusa

#### Scenario: Página inicial que recusa
- **WHEN** a página inicial responde 401 a um token válido
- **THEN** as verificações "responde sob /<rota>/" e "permite o menu do Hub" falham
