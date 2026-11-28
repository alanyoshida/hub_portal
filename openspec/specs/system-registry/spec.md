# system-registry Specification

## Purpose

Mantém o catálogo dos sistemas gerenciados pelo Hub: como um pipeline registra um sistema, como o admin o aprova e indica o dono, e por quais estados o sistema passa ao longo da vida.

## Requirements

### Requirement: Emissão de chave de registro
O Hub MUST permitir que um admin emita chaves de registro identificadas por um nome. O valor da chave MUST ser exibido uma única vez, no momento da emissão, e MUST NOT ser recuperável depois.

#### Scenario: Admin emite uma chave
- **WHEN** um admin emite uma chave com o nome de um time
- **THEN** o valor da chave é exibido nessa resposta e a chave passa a constar na lista de chaves, sem o valor

#### Scenario: Consulta posterior da chave
- **WHEN** um admin consulta uma chave já emitida
- **THEN** vê o nome, a data de emissão, o sistema ligado a ela e se está revogada, mas não o valor

### Requirement: Revogação de chave de registro
O Hub MUST permitir que um admin revogue uma chave de registro. Uma chave revogada MUST deixar de ser aceita imediatamente. A revogação MUST NOT alterar o estado do sistema ligado à chave.

#### Scenario: Uso de chave revogada
- **WHEN** um pipeline usa uma chave revogada
- **THEN** a chamada é recusada com status 401

#### Scenario: Sistema continua após revogação
- **WHEN** a chave ligada a um sistema aprovado é revogada
- **THEN** o sistema continua aprovado e visível

### Requirement: Registro de sistema pelo pipeline
O Hub MUST oferecer uma API pela qual um pipeline, autenticado com uma chave de registro, registra um sistema informando nome, descrição, rota, endereço interno e, opcionalmente, imagem. Um sistema registrado pela primeira vez MUST ficar no estado pendente.

#### Scenario: Primeiro registro
- **WHEN** um pipeline com chave válida e ainda sem sistema ligado envia um registro com dados válidos
- **THEN** o sistema é criado no estado pendente e a chave fica ligada a ele

#### Scenario: Registro sem chave ou com chave desconhecida
- **WHEN** a chamada de registro chega sem chave ou com chave inexistente
- **THEN** ela é recusada com status 401 e nenhum sistema é criado

#### Scenario: Dados obrigatórios ausentes
- **WHEN** o registro não traz nome, rota ou endereço interno
- **THEN** ele é recusado com status 400 e a resposta indica cada campo com problema

### Requirement: Chave ligada a um único sistema
Após o primeiro registro bem-sucedido, a chave MUST servir apenas para atualizar o sistema ao qual ficou ligada. A rota identifica o sistema e MUST NOT mudar por meio do pipeline.

#### Scenario: Chave usada para outro sistema
- **WHEN** um pipeline usa uma chave já ligada ao sistema A para registrar um sistema com outra rota
- **THEN** a chamada é recusada com status 403 e nada é alterado

### Requirement: Formato e unicidade da rota
A rota de um sistema MUST ter um único segmento, formado por letras minúsculas, números e hífens. A rota MUST ser única entre os sistemas que não foram recusados e MUST NOT coincidir com rotas reservadas ao próprio Hub.

#### Scenario: Rota com formato inválido
- **WHEN** um registro informa uma rota com mais de um segmento, letras maiúsculas ou outros caracteres
- **THEN** ele é recusado com status 400

#### Scenario: Rota já em uso
- **WHEN** um registro informa a rota de outro sistema pendente, aprovado ou desativado
- **THEN** ele é recusado com status 409

#### Scenario: Rota reservada
- **WHEN** um registro informa uma rota reservada ao Hub
- **THEN** ele é recusado com status 400

### Requirement: Endereço interno restrito ao cluster
O endereço interno de um sistema MUST ser um nome de serviço do cluster. O Hub MUST recusar endereços externos, endereços IP e endereços que apontem para o próprio Hub.

#### Scenario: Endereço de serviço do cluster
- **WHEN** um registro informa um nome de serviço do cluster com porta
- **THEN** o endereço é aceito

#### Scenario: Endereço externo
- **WHEN** um registro informa um domínio público ou um endereço IP
- **THEN** ele é recusado com status 400

### Requirement: Imagem do sistema
O Hub MUST aceitar a imagem de um sistema apenas em formatos de imagem comuns e dentro de um limite de tamanho, e MUST guardá-la para exibição no card.

#### Scenario: Imagem válida
- **WHEN** um registro traz uma imagem em formato aceito e dentro do limite
- **THEN** a imagem é guardada e passa a ser a imagem do sistema

#### Scenario: Arquivo grande demais ou que não é imagem
- **WHEN** um registro traz um arquivo acima do limite ou em formato não aceito
- **THEN** ele é recusado com status 400 e os dados atuais do sistema não mudam

### Requirement: Aprovação com indicação do grupo dono
O Hub MUST permitir que um admin aprove um sistema pendente. A aprovação MUST exigir a indicação do grupo dono do sistema.

#### Scenario: Aprovação
- **WHEN** um admin aprova um sistema pendente indicando um grupo dono
- **THEN** o sistema passa ao estado aprovado com esse grupo como dono

#### Scenario: Aprovação sem grupo dono
- **WHEN** um admin tenta aprovar sem indicar um grupo dono
- **THEN** a aprovação é recusada e o sistema continua pendente

### Requirement: Recusa de sistema pendente
O Hub MUST permitir que um admin recuse um sistema pendente, com um motivo. A recusa MUST liberar a rota e desfazer o vínculo da chave, para que o time possa corrigir e registrar de novo.

#### Scenario: Recusa
- **WHEN** um admin recusa um sistema pendente informando o motivo
- **THEN** o sistema passa ao estado recusado, a rota fica livre e a chave volta a não ter sistema ligado

#### Scenario: Novo registro após recusa
- **WHEN** o pipeline envia um novo registro com a mesma chave depois da recusa
- **THEN** um novo sistema é criado no estado pendente

### Requirement: Atualização de sistema já registrado
O Hub MUST aplicar imediatamente as atualizações enviadas pelo pipeline com a chave ligada ao sistema, sem nova aprovação. A atualização MUST NOT alterar o estado do sistema nem o grupo dono.

#### Scenario: Atualização de sistema aprovado
- **WHEN** o pipeline envia nova descrição ou novo endereço interno para um sistema aprovado
- **THEN** os dados são atualizados e o sistema continua aprovado

#### Scenario: Atualização de sistema pendente
- **WHEN** o pipeline envia novos dados para um sistema ainda pendente
- **THEN** os dados são atualizados e o sistema continua pendente

#### Scenario: Atualização sem mudanças
- **WHEN** o pipeline reenvia exatamente os dados atuais do sistema
- **THEN** a resposta confirma o sistema sem alterá-lo e sem gerar registro de auditoria

### Requirement: Desativação e reativação
O Hub MUST permitir que um admin desative um sistema aprovado e reative um sistema desativado. Um sistema desativado MUST manter a rota reservada e os demais dados.

#### Scenario: Desativação
- **WHEN** um admin desativa um sistema aprovado
- **THEN** o sistema passa ao estado desativado e deixa de aparecer nos cards

#### Scenario: Reativação
- **WHEN** um admin reativa um sistema desativado
- **THEN** o sistema volta ao estado aprovado com os mesmos dados e o mesmo grupo dono

### Requirement: Troca do grupo dono
O Hub MUST permitir que um admin troque o grupo dono de um sistema aprovado ou desativado.

#### Scenario: Troca de grupo dono
- **WHEN** um admin indica outro grupo como dono de um sistema
- **THEN** os integrantes do novo grupo passam a ser donos e os do grupo anterior deixam de ser

### Requirement: Edição dos dados de apresentação
O Hub MUST permitir que admins e donos editem pela tela o nome, a descrição e a imagem de um sistema. A rota e o endereço interno MUST NOT ser editáveis por donos.

#### Scenario: Dono altera a imagem
- **WHEN** um dono envia uma nova imagem válida para um sistema de que é dono
- **THEN** o card passa a exibir a nova imagem

#### Scenario: Dono tenta alterar a rota
- **WHEN** um dono tenta alterar a rota ou o endereço interno do seu sistema
- **THEN** a alteração é recusada com status 403

### Requirement: Consulta do catálogo pelo admin
O Hub MUST permitir que um admin liste todos os sistemas com o estado de cada um e filtre por estado.

#### Scenario: Lista de pendentes
- **WHEN** um admin filtra os sistemas pelo estado pendente
- **THEN** vê todos os sistemas que aguardam aprovação, com nome, rota, endereço interno e data do registro

### Requirement: Chave para sistema existente
O Hub MUST permitir que um admin emita uma chave de registro já ligada a um sistema existente que não esteja recusado. Essa chave MUST valer apenas para atualizar esse sistema e publicar o modelo dele, como uma chave ligada no primeiro registro. Chaves anteriores do sistema MUST continuar como estão até serem revogadas.

#### Scenario: Substituição de chave revogada
- **WHEN** a chave do cadastro-pets foi revogada e um admin emite uma nova chave para o cadastro-pets
- **THEN** o pipeline volta a atualizar o cadastro-pets com a nova chave

#### Scenario: Sistema recusado
- **WHEN** um admin tenta emitir uma chave para um sistema recusado
- **THEN** a operação é recusada com status 409

#### Scenario: Valor exibido uma vez
- **WHEN** um admin emite uma chave para um sistema existente
- **THEN** o valor aparece só na resposta da emissão, como em qualquer chave
