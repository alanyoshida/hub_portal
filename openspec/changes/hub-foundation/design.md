# Design

## Context

O repositório está vazio: não há código nem specs. Este documento cumpre dois papéis. A primeira parte das decisões registra a arquitetura do Hub inteiro, combinada durante a exploração, e serve de referência para as cinco etapas. A segunda parte detalha só o que a etapa 1 constrói. A motivação está em `proposal.md`.

Restrições que moldam o desenho:

- Os sistemas são desenvolvidos por times diferentes, com agentes de LLM, em stack livre. O que depende de o sistema "fazer certo" precisa ser pequeno e verificável.
- Cada sistema termina como um container em um namespace do Kubernetes, com pipeline próprio.
- Usuários e grupos pertencem ao AD da organização, alcançado através do Keycloak. A integração com o AD não é construída agora; os testes vão até o Keycloak com um realm pré-carregado.

Visão geral da arquitetura final:

```
                         +------------------+
                         |     Keycloak     |<---- AD (futuro)
                         +---------^--------+
                                   | OIDC (Authorization Code)
 Browser --- cookie opaco ---> +---+-------------------------+
                               |          GATEWAY            |
                               |  login, sessao, autorizacao |
                               |  de entrada, proxy por rota,|
                               |  token de identidade,       |
                               |  injecao do menu            |
                               +---+-----------+----------+--+
                                   |           |          |
                          token de |           |          | consulta
                        identidade |           |          v
                                   v           v     +----------+
                              +--------+  +---------+| OpenFGA  |
                              | ADMIN  |  | Sistema ||(um store |
                              |(sistema|  |/cadastro||por       |
                              | zero)  |  |  -pets  || sistema) |
                              +---+----+  +----+----++-----^----+
                                  |            |           |
                                  v            +-----------+
                              Postgres          consulta regras
                              do Hub            por registro
```

## Goals / Non-Goals

**Goals:**

- Fixar as decisões de arquitetura que valem para todas as etapas, para que as propostas seguintes não as rediscutam.
- Entregar na etapa 1 o caminho de login, sessão, perfis, registro e aprovação de sistemas, cards e auditoria, já na forma de dois serviços.
- Fazer o serviço admin receber identidade pelo mesmo mecanismo que os sistemas usarão, para validar esse contrato cedo.

**Non-Goals:**

- Proxy para sistemas, OpenFGA, roles e concessões (etapa 2).
- Kit do contrato, menu injetado e notificações (etapas 3 a 5).
- Integração real com o AD.
- Concessão direta a usuários e roles globais, descartadas para a primeira versão.

## Decisions

### Parte A: arquitetura geral (vale para todas as etapas)

**A1. O Hub faz o proxy das requisições por rota.**
O browser fala sempre com o gateway, que encaminha `/cadastro-pets/...` ao sistema correspondente. Alternativa considerada: Ingress com forward auth, em que o Hub só responde "pode ou não pode" e o Ingress faz o proxy. Foi descartada porque o menu do Hub é funcionalidade do portal e precisa ser injetado no HTML dos sistemas sem a cooperação deles, o que exige que o corpo da resposta passe pelo Hub.

**A2. Gateway e admin são dois serviços desde o início.**
O gateway fica no caminho de todo o tráfego e precisa ser leve, sem estado e replicável. O admin concentra cadastros e telas e pode ficar fora do ar sem derrubar o acesso aos sistemas. Alternativa: um código com dois modos de execução, mais simples de começar; preterida a pedido, para a separação existir desde a primeira versão.

**A3. Keycloak cuida só de identidade e grupos.**
O login usa Authorization Code Flow. Os grupos vêm do AD através do Keycloak e chegam ao Hub no token; o Hub nunca cria nem edita grupos. O Hub depende apenas do formato do claim de grupos, e não da origem deles, o que permite testar com um realm pré-carregado e ligar o AD depois sem mudar o Hub.

**A4. Autorização central no OpenFGA, com um store por sistema.**
O token entregue aos sistemas carrega identidade e grupos, não permissões. Toda decisão de acesso é uma consulta ao OpenFGA. Cada sistema tem um store isolado, que contém as concessões publicadas pelo Hub (grupo, role, permissão) e as relações próprias do sistema (regras por registro). Alternativa: roles e permissões em tabelas do Hub, enviadas prontas no token, com OpenFGA opcional. Foi descartada porque não se sabe de antemão o tipo de permissionamento que cada sistema precisará, e um mecanismo único cobre do caso simples ao caso por registro sem reescrita.

**A5. O modelo de permissões é código no repositório de cada sistema.**
O Hub fornece um módulo base (usuário, grupo, role) e cada sistema acrescenta o seu módulo com as permissões que existem, acompanhado de testes. O pipeline valida, testa e publica. O modelo define o que pode existir; quem recebe o quê é dado, decidido na tela do Hub.

**A6. Roles são por sistema e concedidas apenas a grupos.**
A concessão tem a forma "o grupo G tem a role R no sistema S" e é o que dá acesso ao sistema. O código dos sistemas checa permissões, nunca nomes de roles, para que roles possam ser reorganizadas sem quebrar nada.

**A7. Cache de poucos segundos, nunca dentro dos sistemas.**
O OpenFGA mantém cache curto de consultas. O gateway anexa as permissões gerais do usuário naquele sistema a cada requisição, como atalho. Os sistemas não mantêm cache próprio além da mesma requisição e pedem leitura fresca em ações sensíveis. Uma revogação pode levar alguns segundos para valer, o que foi aceito.

**A8. Identidade entregue como token assinado, a cada requisição.**
O browser guarda só um cookie opaco de sessão. O gateway emite um JWT de vida curta por requisição, com usuário, grupos e o sistema de destino como audiência, e publica as chaves públicas para validação. Alternativa: headers em texto puro, descartados porque seriam aceitos de qualquer origem que alcance o pod.

**A9. O gateway repassa o caminho inteiro.**
O sistema recebe `/cadastro-pets/...` e conhece seu prefixo por configuração. Remover o prefixo no proxy quebraria links absolutos e arquivos estáticos.

**A10. O gateway barra na entrada.**
Antes de encaminhar, o gateway verifica sessão e se a pessoa tem acesso ao sistema. Um sistema que esqueça de checar permissões ainda não fica aberto a quem não deveria entrar.

**A11. Menu do Hub injetado como ícone flutuante.**
O gateway insere uma linha no HTML dos sistemas que carrega o menu a partir do próprio Hub. O menu é um ícone arrastável, com contador de notificações, que abre por cima do conteúdo; assim o sistema não precisa reservar espaço na tela.

**A12. Notificações enviadas por admin e por sistemas, em tempo real.**
O admin envia pela tela; cada sistema envia por API, só para os próprios usuários. O contador atualiza na hora e notificações urgentes aparecem sozinhas.

**A13. Auditoria.**
Registram-se as mudanças administrativas (desde a etapa 1) e, a partir da etapa 2, as entradas em sistemas e as tentativas recusadas. Não se registra cada requisição.

**A14. Stack do Hub: Go, React e Postgres.**
Go tem proxy reverso na biblioteca padrão, lida bem com streaming e é a linguagem do OpenFGA. Postgres também é o banco do OpenFGA.

**A15. Sistemas em stack livre, guiados por contrato.**
O contrato é só de protocolo (HTTP, token, modelo de permissões) e é distribuído como `AGENTS.md`, com uma suite de conformidade que testa o sistema por fora e um emulador local do gateway.

### Parte B: etapa 1

**B1. O gateway é dono do login e da sessão; o admin é o "sistema zero".**
O gateway executa o fluxo OIDC, guarda a sessão e encaminha ao admin tudo que não for rota de sistema, anexando o token de identidade de A8. O admin valida esse token como qualquer sistema fará. Alternativa: login no admin, com o gateway surgindo só na etapa 2; descartada porque obrigaria a mover ou duplicar a lógica de login depois.

**B2. Sessão no Postgres, cookie opaco.**
A sessão guarda os tokens do Keycloak e os grupos do usuário. O cookie é `HttpOnly`, `Secure` e `SameSite=Lax`. O logout apaga a sessão e redireciona para o encerramento de sessão do Keycloak. Alternativa: Redis, que evitaria leitura no banco por requisição; fica como evolução se a carga pedir, para não acrescentar uma peça à primeira versão.

A sessão do Hub dura o que a sessão do Keycloak durar. O Hub não tem tempos de expiração próprios: ele renova o token do Keycloak enquanto a renovação for aceita e encerra a sessão quando ela for recusada. Os limites de inatividade e de duração máxima são configurados em um lugar só, no realm do Keycloak. Alternativa: tempos próprios no Hub (por exemplo 30 minutos inativo e 8 horas no total), descartada para não ter duas configurações que podem divergir.

**B3. Perfis calculados a partir dos grupos, sem cadastro de usuários.**
- Admin: pertence ao grupo cujo nome está na configuração do Hub. O valor padrão é `hub-admins`; o nome real do grupo no AD é informado por configuração quando a integração existir.
- Dono de sistema: pertence ao grupo indicado pelo admin na aprovação daquele sistema.
- Usuário: qualquer pessoa autenticada.

O perfil é derivado a cada requisição dos grupos presentes na sessão, que são renovados junto com o token do Keycloak. Não existe tela para promover alguém: mudar de perfil é mudar de grupo no AD. Ser admin não dá acesso ao interior dos sistemas.

**B4. Registro por API com chave emitida pelo admin.**
O admin gera chaves de registro na tela do Hub, uma por time ou pipeline. A chave é mostrada uma única vez e guardada apenas como hash. No primeiro registro bem-sucedido ela fica ligada àquele sistema e passa a servir só para atualizá-lo. O admin pode revogar a qualquer momento. Alternativas: identidade do provedor de CI, que amarraria o Hub a um provedor; e conta de serviço no Keycloak, que transferiria trabalho a quem administra o Keycloak.

**B5. Ciclo de vida do sistema.**

```
 registro pelo pipeline
          |
          v
     [pendente] --- admin recusa ---> [recusado]
          |
     admin aprova e indica o grupo dono
          v
     [aprovado] <--- admin reativa --- [desativado]
          |                                 ^
          +--------- admin desativa --------+
```

Só sistemas aprovados aparecem em cards e, a partir da etapa 2, recebem tráfego. Atualizações de um sistema já aprovado, enviadas com a chave ligada a ele, entram direto. A recusa libera a rota e desfaz o vínculo da chave, para que o time corrija e registre de novo com a mesma chave; o sistema recusado permanece no histórico.

**B6. Regras da rota.**
A rota é única entre todos os sistemas não recusados, tem um único segmento em minúsculas e não pode usar prefixos reservados ao Hub (`/_hub` e as rotas das telas do próprio Hub). O endereço interno precisa ser um nome de serviço do cluster.

**B7. Cards visíveis a admins e donos nesta etapa.**
Como as concessões só existem na etapa 2, um card aparece para admins e para o grupo dono do sistema. Usuários comuns veem a tela vazia, com uma mensagem explicando. A regra de visibilidade fica isolada em um único ponto do código, que a etapa 2 substitui pela consulta ao OpenFGA.

**B8. Auditoria gravada na mesma transação da mudança.**
Cada mudança administrativa (emitir ou revogar chave, registrar, aprovar, recusar, desativar, reativar, trocar grupo dono, editar dados de apresentação) grava um registro com quem, o quê, quando e os valores antes e depois. A tabela só aceita inserção. Gravar na mesma transação garante que não exista mudança sem registro.

**B9. O gateway lê o catálogo direto do banco.**
O gateway consulta sessões e sistemas aprovados no Postgres, com cache em memória de poucos segundos, sem chamar o admin. Assim o admin fora do ar não impede login nem, a partir da etapa 2, o acesso aos sistemas.

**B10. Ambiente local e testes end-to-end.**
Um ambiente local sobe Keycloak com um realm importado (usuários e grupos fictícios para admin, dono e usuário comum) e Postgres. Os testes end-to-end percorrem login, registro por API, aprovação e visualização dos cards contra esse ambiente.

**B11. Imagens dos cards no Postgres.**
A imagem enviada no registro é guardada no banco do Hub, com limite de tamanho e tipos de arquivo aceitos restritos a imagens. É suficiente para poucas imagens pequenas e não acrescenta dependência. Alternativas: armazenamento de objetos, que acrescentaria um serviço; e link externo, que quebraria o card se o link saísse do ar e faria o Hub carregar conteúdo de fora.

## Risks / Trade-offs

- [O gateway é ponto único de falha para tudo] → Sem estado próprio, com sessão no Postgres, para rodar em várias réplicas.
- [Leitura da sessão no banco a cada requisição pode pesar] → Cache curto em memória no gateway; Redis como evolução prevista em B2.
- [Usuários de AD com muitos grupos geram tokens e sessões grandes] → Os grupos ficam na sessão do servidor, não no cookie; o token de identidade pode filtrar apenas os grupos que o Hub conhece.
- [Formato do claim de grupos varia conforme o mapeamento do Keycloak (nomes ou caminhos)] → Normalização em um único ponto do gateway, coberta por teste com o realm de exemplo.
- [Grupos mudam no AD e a sessão continua com os antigos] → Grupos são atualizados a cada renovação do token do Keycloak; a validade curta do token limita a defasagem.
- [Chave de registro vazada permite alterar um sistema] → Chave guardada como hash, ligada a um único sistema, revogável, com toda alteração auditada.
- [Atualização de um sistema aprovado pode trocar o endereço interno e desviar tráfego] → Endereço restrito a nomes de serviço do cluster, rota única, e alteração registrada na auditoria com valores antes e depois.
- [A etapa 1 entrega cards que ainda não levam a lugar nenhum] → Aceito e explícito na proposta; a etapa 2 liga os cards aos sistemas.
- [Não está confirmado que o OpenFGA open source permite uma credencial por store] → Teste técnico como primeira tarefa da etapa 2; se não permitir, os sistemas acessam o OpenFGA através de uma camada do Hub.
- [A duração da sessão do Hub depende de como o realm do Keycloak está configurado] → O realm de exemplo traz valores explícitos, documentados, e os testes end-to-end cobrem o encerramento da sessão quando a renovação é recusada.
