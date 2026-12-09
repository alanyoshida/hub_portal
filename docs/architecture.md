# Arquitetura

O Hub é a única porta de entrada dos sistemas internos. A pessoa entra uma vez pelo Keycloak, o Hub decide no OpenFGA quem entra em cada sistema e com quais permissões, e o sistema recebe a identidade num token assinado. Os sistemas não implementam login nem cadastro de permissões.

![Arquitetura do Hub: a pessoa e o pipeline chegam ao hub-gateway; o gateway faz o login com o Keycloak, encaminha ao hub-admin e aos sistemas e consulta o OpenFGA; o admin e o gateway guardam os dados no Postgres](assets/architecture.pt.svg)

| Nº | Ligação | O que passa |
|----|---------|-------------|
| 01 | Pessoa → gateway | Navegação e chamadas de API por HTTPS: as telas do Hub, `/api/` e `/<rota>/` de cada sistema |
| 02 | Gateway ↔ Keycloak | Login OIDC com código de autorização. O Keycloak federa o AD e devolve os grupos da pessoa |
| 03 | Gateway → admin | Telas e API do Hub, com o token de identidade para `hub-admin` |
| 04 | Gateway → sistemas | `/<rota>/` com o token de identidade da rota (ES256, 60 segundos) e o menu do Hub injetado nas páginas |
| 05 | Sistemas → `hub-authz` | API de autorização por registro, envio de notificações e chaves públicas do token, no endereço interno `:18002`, com a credencial de execução |
| 06 | Pipeline → gateway | Registro do sistema e publicação do modelo de permissões, com a chave de registro |
| 07 | Gateway → OpenFGA | Decisão de entrada e permissões gerais de cada pessoa em cada sistema |
| 08 | Admin → OpenFGA | Modelos, roles e concessões, num store por sistema |
| 09 | Gateway e admin → Postgres | Sessões, sistemas, roles, credenciais, auditoria e notificações |

## Peças

| Peça | Papel |
|------|-------|
| `hub-gateway` | Única entrada vinda de fora do cluster, com duas réplicas. Faz o login, guarda a sessão no Postgres (uma sessão criada numa réplica vale na outra), decide quem entra em cada sistema, assina o token de identidade, injeta o menu do Hub e encaminha. No endereço interno `:18002` (serviço `hub-authz`), atende a API de autorização dos sistemas. |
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

1. A pessoa abre `/<rota>/`. O gateway consulta o OpenFGA, com os grupos da pessoa como contexto: ela tem pelo menos uma role no sistema?
2. Sem role, quem responde é o próprio Hub, com a página "Sem acesso" (403). Sistema fora do ar: página "Indisponível" (502).
3. Com role, o gateway assina um token com `aud` igual à rota e as permissões gerais da pessoa, remove os cookies do Hub e encaminha.
4. Se a resposta é uma página HTML de navegação, o gateway acrescenta o menu do Hub logo depois de `<head>`, em streaming.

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
- O token vale 60 segundos e só para a rota de destino.
- Chaves de registro e credenciais de execução aparecem uma única vez e podem ser revogadas a qualquer momento.
- Hoje todos os sistemas ficam na mesma origem do Hub (`/<rota>/`). Isolar cada sistema numa origem própria é o próximo passo de segurança previsto.
