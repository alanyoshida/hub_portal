# Spec Delta

## RENAMED Requirements

- FROM: `### Requirement: Emulador mantém o prefixo`
- TO: `### Requirement: Emulador serve o sistema na raiz`

## MODIFIED Requirements

### Requirement: Emulador serve o sistema na raiz
O emulador MUST servir o sistema na raiz de uma origem só dele e repassar o caminho como foi pedido, sem prefixo, como o gateway faz. Na mesma origem, o emulador MUST reservar para si apenas o caminho `/_hub/`.

#### Scenario: Link interno
- **WHEN** a página do sistema aponta para `/pets/7`
- **THEN** o emulador entrega essa requisição ao sistema com o mesmo caminho

#### Scenario: Caminho reservado
- **WHEN** quem desenvolve abre `/_hub/dev` no endereço do emulador
- **THEN** quem responde é o emulador, com a escolha da pessoa simulada, e o sistema não recebe a requisição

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

### Requirement: Instruções para agentes
O `AGENTS.md` do template MUST descrever, de forma independente de linguagem, como validar o token, como usar as permissões gerais, como aplicar regras por registro pela API do Hub, como enviar notificações pela API do Hub, que o sistema serve na raiz da própria origem e deixa `/_hub/` para o Hub, o que o menu injetado exige da página e como rodar o emulador e a conformidade antes de entregar.

#### Scenario: Agente segue as instruções
- **WHEN** um agente implementa um sistema seguindo o `AGENTS.md`
- **THEN** encontra no arquivo cada regra que a suíte de conformidade verifica

### Requirement: Roteiro com valores e pessoas
O roteiro de conformidade MUST permitir guardar campos de uma resposta para usá-los no caminho, no corpo e nos cabeçalhos das verificações seguintes, e rodar uma verificação como outra pessoa do Hub local, de modo que uma regra por registro possa ser verificada esperando 403. A suíte MUST falhar a verificação da raiz quando a página inicial não responde com sucesso a um token válido.

#### Scenario: Registro criado e depois recusado a outra clínica
- **WHEN** o roteiro cria um pet guardando o `id` e depois tenta editá-lo como alguém de outra clínica esperando 403
- **THEN** a suíte usa o id criado e confere a recusa

#### Scenario: Página inicial que recusa
- **WHEN** a página inicial responde 401 a um token válido
- **THEN** as verificações "responde na raiz" e "permite o menu do Hub" falham
