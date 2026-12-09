# Arquitetura

O Hub é a única porta de entrada dos sistemas internos. A pessoa entra uma vez pelo Keycloak, o Hub decide no OpenFGA quem entra em cada sistema e com quais permissões, e o sistema recebe a identidade num token assinado. Os sistemas não implementam login nem cadastro de permissões.

![Arquitetura do Hub: a pessoa e o pipeline chegam ao hub-gateway; o gateway faz o login com o Keycloak, encaminha ao hub-admin e aos sistemas e consulta o OpenFGA; o admin e o gateway guardam os dados no Postgres](assets/architecture.pt.svg)

| Nº | Ligação | O que passa |
|----|---------|-------------|
| 01 | Pessoa → gateway | Navegação e chamadas de API por HTTPS: as telas e a `/api/` do Hub no endereço do Hub, e cada sistema no endereço próprio dele (`<rota>.<domínio dos sistemas>`) |
| 02 | Gateway ↔ Keycloak | Login OIDC com código de autorização. O Keycloak federa o AD e devolve os grupos da pessoa |
| 03 | Gateway → admin | Telas e API do Hub, com o token de identidade para `hub-admin` |
| 04 | Gateway → sistemas | O caminho pedido no endereço do sistema, com o token de identidade da rota (ES256, 60 segundos) e o menu do Hub injetado nas páginas |
| 05 | Sistemas → `hub-authz` | API de autorização por registro, envio de notificações e chaves públicas do token, no endereço interno `:18002`, com a credencial de execução |
| 06 | Pipeline → gateway | Registro do sistema e publicação do modelo de permissões, com a chave de registro |
| 07 | Gateway → OpenFGA | Decisão de entrada e permissões gerais de cada pessoa em cada sistema |
| 08 | Admin → OpenFGA | Modelos, roles e concessões, num store por sistema |
| 09 | Gateway e admin → Postgres | Sessões, sistemas, roles, credenciais, auditoria e notificações |

## Peças

| Peça | Papel |
|------|-------|
| `hub-gateway` | Única entrada vinda de fora do cluster, com duas réplicas. Atende pelo host: o endereço do Hub (`HUB_PUBLIC_URL`) e o de cada sistema (`HUB_SYSTEMS_URL`). Faz o login, guarda a sessão no Postgres (uma sessão criada numa réplica vale na outra), decide quem entra em cada sistema, assina o token de identidade, injeta o menu do Hub e encaminha. No endereço interno `:18002` (serviço `hub-authz`), atende a API de autorização dos sistemas. |
| `hub-admin` | API e aplicação web do Hub (React): sistemas, chaves de registro, roles, credenciais, auditoria e notificações. Só aceita requisições com o token de identidade do gateway; uma NetworkPolicy impede qualquer outro acesso. |
| Keycloak | Login OIDC. Integra o AD e entrega os grupos da pessoa. O Hub nunca edita grupos. |
| OpenFGA | Autorização. Cada sistema tem um store próprio, com o modelo publicado pelo pipeline do sistema e os tipos do Hub (roles e grupos). |
| Postgres | Dados do Hub. As notificações chegam às telas abertas por `LISTEN/NOTIFY` e por um fluxo SSE. |
| Sistemas | Cada um no próprio namespace, em qualquer stack, cumprindo o [contrato](../templates/hub-system/AGENTS.md). Só o gateway os alcança. |

## Caminhos

### Login

1. A pessoa abre o Hub; sem sessão, o gateway a manda ao Keycloak.
2. Depois do login, o gateway troca o código pelos tokens do Keycloak, lê os grupos e cria a sessão no Postgres.
3. A sessão do Hub acompanha os limites da sessão do Keycloak (30 minutos sem uso, 10 horas no total, no realm de desenvolvimento).

### Entrar num sistema

Cada sistema tem um endereço próprio, `https://<rota>.<domínio dos sistemas>/`, e é servido na raiz dele, sem prefixo. A sessão do Hub fica só no endereço do Hub; cada sistema tem uma sessão própria, restrita ao endereço dele e presa à sessão do Hub.

1. A pessoa abre o endereço do sistema. Sem sessão ali, o gateway guarda um estado aleatório num cookie desse endereço e a manda ao Hub, em `/_hub/entrar/<rota>`.
2. No Hub, sem sessão, ela passa pelo login. O gateway consulta o OpenFGA, com os grupos da pessoa como contexto: ela tem pelo menos uma role no sistema? Sem role, quem responde é o próprio Hub, com a página "Sem acesso" (403).
3. Com role, o Hub devolve o navegador ao endereço do sistema com um código de uso único, que vale 60 segundos e só junto com o estado guardado no passo 1. O gateway troca o código pela sessão do sistema e volta ao caminho pedido.
4. A cada requisição, o gateway confere de novo o acesso, assina um token com `aud` igual à rota e as permissões gerais da pessoa, remove os cookies do Hub e encaminha. Sistema fora do ar: página "Indisponível" (502).
5. Se a resposta é uma página HTML de navegação, o gateway acrescenta o menu do Hub logo depois de `<head>`, em streaming. O menu conversa só com `/_hub/` do próprio endereço do sistema, numa lista fechada de caminhos: estado e fluxo do menu, leitura de notificações e saída.

Sair, pelo Hub ou pelo menu de qualquer sistema, encerra a sessão do Hub e todas as sessões de sistema presas a ela. Os endereços antigos, `/<rota>/...` no endereço do Hub, levam a navegação ao endereço do sistema.

O sistema valida o token com as chaves públicas do Hub e usa o claim `permissions` para as permissões gerais. Para regras por registro ("pode editar o pet 7, porque é da clínica dele"), pergunta ao Hub pela [API de autorização](authz-api.md).

### Colocar um sistema no ar

1. Um admin emite uma chave de registro, que aparece uma única vez.
2. O pipeline do sistema registra o sistema e publica o modelo de permissões ([API de registro](registration-api.md)). O sistema fica pendente.
3. Um admin aprova e indica o grupo dono, ou recusa com um motivo.
4. O grupo dono monta as roles com as permissões do modelo, concede-as a grupos do AD e, se o sistema usa regras por registro ou envia notificações, emite a credencial de execução.

Toda mudança administrativa fica na auditoria, com quem fez, quando e o que mudou.

## Fronteiras

- O navegador nunca vê o token de identidade; um `X-Hub-Identity` vindo de fora é descartado.
- O admin e os sistemas só são alcançáveis pelo gateway (NetworkPolicy). A API de autorização (`hub-authz`) é interna ao cluster e não passa pelo Ingress.
- Em produção (`deploy/k8s/prod`), o Hub e os sistemas ficam em `https`, os sistemas num site diferente do do Hub, com certificado curinga, e o OpenFGA exige chave. O banco, o Keycloak e o OpenFGA vêm do ambiente; o Hub não os sobe.
- O token vale 60 segundos e só para a rota de destino.
- Cada sistema está numa origem própria. O JavaScript de um sistema não lê a sessão do Hub nem a de outro sistema (cookies `__Host-` presos a cada endereço) e, no endereço dele, só alcança do Hub a lista fechada de `/_hub/` do menu, que mostra o que a própria pessoa já vê. O gateway recusa, antes de encaminhar, as escritas vindas de outra origem (`Sec-Fetch-Site` e `Origin`) no Hub e em todo o endereço de cada sistema, inclusive nos caminhos do próprio sistema: outro sistema, num endereço vizinho, conta como o mesmo site e seria aceito pelos cookies `SameSite=Lax`.
- Chaves de registro e credenciais de execução aparecem uma única vez e podem ser revogadas a qualquer momento.
- Prefira um domínio de sistemas que não esteja sob o do Hub, e de preferência outro site (`sistemas.empresa-apps.com` em vez de `sistemas.hub.empresa.com`). No mesmo site, os cookies `SameSite=Lax` do Hub ainda viajam em requisições vindas de um sistema; o filtro de origem do Hub cobre as escritas, e outro site fecha também as leituras.
