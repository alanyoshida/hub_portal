# Proposal

## Why

Com a etapa 2, um sistema atrás do Hub recebe quem é a pessoa e o que ela pode fazer no sistema como um todo. Dois problemas continuam abertos. Primeiro, regras que dependem do registro ("só a clínica dona do pet pode editá-lo") ficam a cargo de cada time, cada um do seu jeito. Segundo, o contrato que um sistema precisa cumprir está espalhado em documentos, e os sistemas serão escritos por agentes de LLM em stacks diferentes: sem instruções prontas, um ambiente local que imite o Hub e uma verificação automática, ninguém sabe se um sistema novo cumpre o contrato até ele dar errado em produção.

## What Changes

Esta é a etapa 3 de 5.

- **Regras por registro no modelo**: o modelo de permissões de um sistema passa a aceitar tipos próprios (como `clinic` e `pet`) com relações entre eles, além das permissões gerais. Os nomes reservados ao Hub continuam reservados.
- **API de autorização para sistemas**: o Hub passa a oferecer aos sistemas, dentro do cluster, checagem, listagem de objetos e gravação de relações no espaço do próprio sistema no OpenFGA. Checagens usam o token da pessoa que o sistema recebeu; gravações usam uma credencial de execução do sistema. O sistema nunca recebe credencial do OpenFGA e nunca alcança o espaço de outro sistema.
- **Credenciais de execução**: admins e donos emitem e revogam, para cada sistema, uma credencial que o sistema usa em tempo de execução para gravar relações. O valor aparece uma vez.
- **Emulador local do gateway**: uma ferramenta que roda na máquina de quem desenvolve, na frente do sistema, entrega o token assinado com uma pessoa, grupos e permissões escolhidos, publica as chaves públicas e imita a API de autorização com um OpenFGA local.
- **Suíte de conformidade**: uma ferramenta que testa um sistema por fora, via HTTP, contra o contrato (recusa sem token, com token de outro sistema ou forjado; recusa sem a permissão exigida; serve sob o prefixo da rota), usada no pipeline de cada sistema.
- **Repositório template**: um modelo de repositório, independente de stack, com `AGENTS.md` (instruções para agentes de LLM e para pessoas), arquivos do contrato (registro, modelo de permissões com testes, roteiro de conformidade), ambiente local com o emulador e o passo de pipeline que registra o sistema, publica o modelo e roda a conformidade. O conteúdo fica versionado em `templates/hub-system/` neste repositório, com um script que o exporta para um repositório próprio.
- **Exemplo com regra por clínica**: o cadastro-pets passa a ter clínicas, liga cada pet à sua clínica pela API do Hub e só deixa editar e excluir pets da própria clínica.

Fora desta etapa: menu do Hub injetado nos sistemas (etapa 4) e notificações (etapa 5). Publicar o template como repositório no GitHub é um passo manual, fora do código.

## Capabilities

### New Capabilities

- `system-authz-api`: API de autorização que o Hub oferece aos sistemas (checagem, listagem e gravação de relações), o isolamento por sistema e as credenciais de execução.
- `contract-kit`: emulador local do gateway, suíte de conformidade e repositório template com o `AGENTS.md`.

### Modified Capabilities

- `permission-model`: o módulo do sistema passa a aceitar tipos e relações para regras por registro.
- `audit-log`: emissão e revogação de credenciais de execução passam a ser registradas.
- `access-grants`: a reconstrução do espelho deixa intactas as relações gravadas pelos sistemas.

## Impact

- **Gateway**: novas rotas internas `/_hub/authz/...` para os sistemas, que validam o token da pessoa ou a credencial do sistema e falam com o OpenFGA.
- **Admin**: tabela e telas de credenciais de execução; validação do modelo ampliada.
- **Novos binários e imagens**: `hub-dev-gateway` (emulador) e `hub-conformance` (suíte), construídos a partir deste repositório.
- **Novo diretório** `templates/hub-system/` e o script de exportação.
- **Exemplo**: modelo, código, manifests e testes do cadastro-pets mudam para a regra por clínica; ele passa a receber a credencial de execução por Secret.
- **Documentação**: `docs/permission-model.md` ganha regras por registro; novo `docs/authz-api.md`.
