# Hub

Portal que centraliza identidade e acesso aos sistemas da organização. As decisões de arquitetura estão em `openspec/changes/hub-foundation/design.md`.

O Hub tem dois serviços em Go e uma aplicação web em React:

- **gateway**: ponto único de entrada. Faz o login pelo Keycloak, guarda a sessão e encaminha as requisições.
- **admin**: cadastros, APIs e telas. Só aceita requisições que passaram pelo gateway.
- **web**: aplicação React servida pelo admin.

## Pré-requisitos

- Go 1.26 ou mais recente
- Node.js 24 ou mais recente
- Docker com o plugin Compose

## Ambiente local

Suba o Postgres e o Keycloak. O comando espera os dois ficarem saudáveis:

```bash
make up
```

| Serviço  | Endereço                 | Acesso                         |
|----------|--------------------------|--------------------------------|
| Postgres | `localhost:55432`        | usuário `hub`, senha `hub`     |
| Keycloak | `http://localhost:18180` | console: `admin` / `admin`     |
| Gateway  | `http://localhost:18000` | ponto de entrada do Hub        |
| Admin    | `http://localhost:18001` | só acessado através do gateway |

O Keycloak importa o realm `hub` de `deploy/local/keycloak/hub-realm.json`. Os usuários de teste têm a senha `dev-senha-123`:

| Usuário         | Grupo          | Perfil esperado no Hub     |
|-----------------|----------------|----------------------------|
| `ana.admin`     | `hub-admins`   | admin                      |
| `bruno.dono`    | `time-pets`    | dono, depois de aprovado um sistema com esse grupo dono |
| `carla.usuaria` | `veterinarios` | usuário                    |

O realm envia os grupos no claim `groups`, em formato de caminho (`/hub-admins`). A sessão no Keycloak expira após 30 minutos sem uso ou 10 horas no total, e a sessão do Hub acompanha esses limites.

Para parar o ambiente, use `make down`. Para apagar também os dados, `make reset`.

## Banco de dados

As migrações ficam em `internal/db/migrations` e são embutidas no binário do admin:

```bash
make migrate
```

O admin também aceita `migrate down` (reverte a última) e `migrate status`.

## Configuração

Os serviços são configurados por variáveis de ambiente e se recusam a iniciar quando falta um valor obrigatório, listando todos os que faltam. Os valores do ambiente local estão em `deploy/local/dev.env`.

| Variável                 | Serviço | Obrigatória | Descrição |
|--------------------------|---------|-------------|-----------|
| `HUB_DATABASE_URL`       | ambos   | sim | Conexão com o Postgres |
| `HUB_GATEWAY_ADDR`       | gateway | não (`:18000`) | Endereço em que o gateway escuta |
| `HUB_PUBLIC_URL`         | gateway | sim | Endereço público do Hub, usado no retorno do login |
| `HUB_OIDC_ISSUER`        | gateway | sim | Issuer do realm no Keycloak |
| `HUB_OIDC_DISCOVERY_URL` | gateway | não (igual ao issuer) | Endereço interno do Keycloak, quando difere do público |
| `HUB_OIDC_CLIENT_ID`     | gateway | sim | Cliente do Hub no Keycloak |
| `HUB_OIDC_CLIENT_SECRET` | gateway | sim | Segredo desse cliente |
| `HUB_ADMIN_URL`          | gateway | sim | Endereço interno do admin |
| `HUB_SIGNING_KEY_FILE`   | gateway | sim | Chave privada que assina o token de identidade |
| `HUB_ADMIN_ADDR`         | admin   | não (`:18001`) | Endereço em que o admin escuta |
| `HUB_GATEWAY_JWKS_URL`   | admin   | sim | Chaves públicas do gateway |
| `HUB_ADMIN_GROUP`        | admin   | não (`hub-admins`) | Grupo cujos integrantes são admins do Hub |
| `HUB_WEB_DIR`            | admin   | não | Pasta com a aplicação web compilada |
| `HUB_NAMESPACE`          | admin   | não (`hub`) | Namespace do Hub no cluster; nenhum sistema pode apontar para ele |

## Testes

Os testes de integração criam um banco descartável por teste no Postgres local, então precisam de `make up`:

```bash
make test
```

Os testes de ponta a ponta compilam e sobem o gateway e o admin com a configuração de `deploy/local/dev.env`, fazem login no Keycloak local como uma pessoa faria e param os serviços no fim:

```bash
make e2e
```

Para rodar os serviços à mão, use `make run-admin` e `make run-gateway` em terminais separados. A chave de assinatura de desenvolvimento é gerada na primeira execução (`make keys`). O formato do token que o gateway entrega aos serviços está em `docs/identity-token.md`.

## Compilação

```bash
make build
```

Gera `bin/gateway`, `bin/admin` e `web/dist`.
