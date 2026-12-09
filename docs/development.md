# Desenvolvimento

Como rodar, testar e implantar o Hub a partir deste repositório. O Hub tem dois serviços em Go, o gateway e o admin, e uma aplicação web em React servida pelo admin; a [arquitetura](architecture.md) mostra como as peças se ligam.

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
| OpenFGA  | `http://localhost:18380` | API HTTP, sem autenticação     |
| Gateway  | `http://localhost:18000` | ponto de entrada do Hub; cada sistema em `http://<rota>.localhost:18000` |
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
| `HUB_GATEWAY_INTERNAL_ADDR` | gateway | não (`:18002`) | Endereço da API de autorização para os sistemas, fora do acesso público (veja `docs/authz-api.md`) |
| `HUB_PUBLIC_URL`         | ambos   | sim | Endereço público do Hub, usado no retorno do login e nos links do menu |
| `HUB_SYSTEMS_URL`        | ambos   | sim | Endereço de cada sistema, com `{rota}` como primeiro nome do host e sem caminho, como `https://{rota}.sistemas.empresa`; nunca igual ao do Hub. Localmente, `http://{rota}.localhost:18000` |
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
| `HUB_OPENFGA_URL`        | ambos   | sim | Endereço da API HTTP do OpenFGA |
| `HUB_OPENFGA_TOKEN`      | ambos   | não | Chave pré-compartilhada do OpenFGA, quando ele exige autenticação |

## Testes

Os testes de integração criam um banco descartável por teste no Postgres local, então precisam de `make up`:

```bash
make test
```

Os testes de ponta a ponta compilam e sobem o gateway e o admin com a configuração de `deploy/local/dev.env`, fazem login no Keycloak local como uma pessoa faria e param os serviços no fim:

```bash
make e2e
```

As verificações estáticas (`gofmt`, `go vet`, `actionlint` nos workflows e a validação das specs do OpenSpec) rodam com:

```bash
make lint
```

### CI

O workflow [`ci.yml`](../.github/workflows/ci.yml) roda a cada envio ao `main`, a cada pull request e sob demanda, com os mesmos comandos da máquina local, em jobs paralelos:

| Job | O que roda |
|-----|------------|
| Verificações estáticas | `make lint` |
| Aplicação web | `make web` (TypeScript e Vite) |
| Testes Go e de ponta a ponta | `make up`, `make test` e `make e2e`; em falha, os logs do ambiente local |
| Exemplo e template | `make example-test` |
| Hub no kind | `scripts/kind-up.sh --no-forward`, `make kind-example` e `scripts/kind-check.sh`; em falha, o estado e os logs dos pods |

O workflow [`tools.yml`](../.github/workflows/tools.yml) continua publicando as ferramentas do contrato.

Para rodar os serviços à mão, use `make run-admin` e `make run-gateway` em terminais separados. A chave de assinatura de desenvolvimento é gerada na primeira execução (`make keys`). O formato do token que o gateway entrega aos serviços está em `docs/identity-token.md`.

## Kubernetes

As imagens saem de um único `Dockerfile`, com os alvos `gateway` e `admin` (este já leva a aplicação web compilada). Os manifests ficam em `deploy/k8s`:

- `base`: namespace `hub`, gateway com duas réplicas, admin com as migrações num init container, Ingress só para o gateway e uma NetworkPolicy que deixa apenas o gateway alcançar o admin.
- `dev`: acrescenta Postgres e Keycloak de desenvolvimento no namespace `hub-deps` e a configuração para rodar num cluster local.
- `prod`: a base com os valores de produção, sem nenhuma dependência (veja [Produção](#produção)).

Para subir tudo num cluster [kind](https://kind.sigs.k8s.io/) próprio, chamado `hub-portal`:

```bash
make kind-up
```

O Hub fica em `http://localhost:18300`, cada sistema em `http://<rota>.localhost:18300` (navegadores levam `*.localhost` ao próprio computador) e o Keycloak em `http://localhost:18280`, por port-forward, até você encerrar com Ctrl+C (`./scripts/kind-up.sh --no-forward` só implanta, sem port-forward). O sistema de exemplo (`examples/cadastro-pets`) é implantado com `make kind-example`. Para conferir que o admin e o exemplo só são alcançáveis pelo gateway, que uma sessão criada numa réplica vale na outra, que o exemplo funciona de ponta a ponta pelo Hub, no endereço próprio dele, e que as origens dos sistemas ficam isoladas do Hub e entre si, com o cluster no ar:

```bash
./scripts/kind-check.sh
```

Para remover o cluster, use `make kind-down`.

O overlay `dev` só serve para testes locais.

## Produção

O overlay `deploy/k8s/prod` aplica o Hub com endereços `https`, TLS no Ingress, a chave do OpenFGA obrigatória e um PodDisruptionBudget que mantém uma réplica do gateway durante manutenções do cluster. Ele não sobe nada além do Hub. Copie-o para o repositório de deploy da sua organização (ou referencie-o como base remota) e troque os domínios de exemplo (`.example`) pelos seus:

- `HUB_PUBLIC_URL`, o endereço do Hub, como `https://hub.empresa.com`.
- `HUB_SYSTEMS_URL`, o endereço de cada sistema, como `https://{rota}.empresa-apps.com`, **num site diferente do do Hub**: não um subdomínio dele. Num mesmo site, a página de um sistema faz o navegador mandar os cookies do Hub e conta como `same-site`.
- `HUB_OIDC_ISSUER`, o realm do Keycloak, e os hosts do Ingress, que precisam bater com os dois endereços acima.

O ambiente fornece, no namespace `hub`:

| O quê | Onde |
|---|---|
| URL do Postgres, segredo do cliente OIDC e chave do OpenFGA | Secret `hub-secrets`, chaves `database-url`, `oidc-client-secret` e `openfga-token` |
| Chave de assinatura do token de identidade | Secret `hub-signing-key`, chave `signing-key.pem` (`go run ./cmd/gateway genkey`) |
| Certificado do host do Hub | Secret TLS `hub-tls` |
| Certificado curinga dos sistemas (`*.empresa-apps.com`) | Secret TLS `hub-sistemas-tls`; com cert-manager, o curinga exige o desafio DNS-01 |
| DNS | o host do Hub e o curinga dos sistemas apontando para o Ingress |
| Postgres, Keycloak (com o realm federando o AD) e OpenFGA com chave pré-compartilhada | serviços da organização; os endereços internos ficam nos ConfigMaps do overlay |

As imagens `ghcr.io/alanyoshida/hub-gateway` e `hub-admin` são publicadas pelo workflow `Imagens do Hub` a cada push na `main` (tags `main` e `sha-<commit>`) e a cada tag `v*`. O overlay usa `main` só como exemplo; em produção, fixe uma versão:

```bash
cd deploy/k8s/prod
kustomize edit set image hub-gateway=ghcr.io/alanyoshida/hub-gateway:sha-<commit> hub-admin=ghcr.io/alanyoshida/hub-admin:sha-<commit>
```

As notificações e o menu do Hub usam fluxos SSE, que ficam abertos por muito tempo: configure o controlador de Ingress para não cortar conexões ociosas em menos de alguns minutos e para não guardar as respostas em buffer.

A CI renderiza o overlay a cada mudança (`go test ./deploy/...`, que precisa de `kubectl`) e falha se ele trouxer endereço `http` ou `localhost`, sistemas no mesmo site do Hub, ConfigMaps do gateway e do admin divergentes, host do Ingress sem TLS, imagem `dev` ou `latest`, recursos de `hub-deps`, ou faltar a chave do OpenFGA ou o PodDisruptionBudget. Rode o mesmo teste no seu repositório de deploy depois de trocar os valores.

## Ferramentas do contrato

Os sistemas atrás do Hub, de qualquer stack, cumprem um contrato: validar o token de identidade, usar as permissões gerais que vêm nele, aplicar regras por registro pela API de autorização do Hub e servir na raiz do próprio endereço, deixando `/_hub/` para o Hub.

- `templates/hub-system/`: o repositório template, com o `AGENTS.md` (o contrato, para agentes de LLM e pessoas), os arquivos do contrato, o passo de pipeline e a CI que o roda (`.github/workflows/hub.yml`: modelo e conformidade pela imagem do sistema em todo push, registro na `main` com `HUB_URL` e `HUB_REGISTRATION_KEY`). `./scripts/export-template.sh <destino>` exporta o template como um repositório git próprio.
- `hub-dev-gateway`: o Hub local, que fica na frente do sistema em desenvolvimento.
- `hub-conformance`: a suíte que verifica o contrato com o sistema rodando, usada no pipeline.
- `docs/identity-token.md`, `docs/permission-model.md`, `docs/authz-api.md`, `docs/hub-menu.md` e `docs/notifications.md`: as referências. O gateway injeta o menu do Hub nas páginas dos sistemas; `docs/hub-menu.md` diz quando e o que isso exige da página.

Times de fora do Hub obtêm as ferramentas sem clonar este repositório:

```bash
go install github.com/alanyoshida/hub_portal/cmd/hub-dev-gateway@main
```

```bash
go install github.com/alanyoshida/hub_portal/cmd/hub-conformance@main
```

ou usam as imagens publicadas pelo workflow `tools.yml` a cada mudança no `main` (etiqueta `main`) e a cada tag de versão, para amd64 e arm64:

```bash
docker run --rm --network host -v "$PWD/hub:/hub" ghcr.io/alanyoshida/hub-dev-gateway:main -config /hub/hub-dev.yaml
```

O template publicado em [alanyoshida/hub-system-template](https://github.com/alanyoshida/hub-system-template) já usa o que estiver instalado ou, na falta, as imagens. `./scripts/publish-template.sh` sincroniza o template publicado com `templates/hub-system`.

Dentro deste repositório:

```bash
make tools        # bin/hub-dev-gateway e bin/hub-conformance
make tool-images  # imagens hub-dev-gateway:dev e hub-conformance:dev
```

O sistema de exemplo (`examples/cadastro-pets`) usa tudo isso; `make example-test` testa o exemplo e o template com ele.

## Compilação

```bash
make build
```

Gera `bin/gateway`, `bin/admin` e `web/dist`.

## Telas do site

As telas do README e do site saem do portal de verdade, com dados de demonstração (`e2e/demo_test.go`), num cluster kind novo:

```bash
kind delete cluster --name hub-portal
```

```bash
./scripts/kind-up.sh --no-forward && make kind-example
```

```bash
./scripts/screenshots.sh
```

As imagens vão para `docs/assets/screens/`. O desenho da arquitetura sai de `site/scripts/architecture.mjs`, em português e em inglês, para `docs/assets/`.

## Site

O site de apresentação e documentação fica em `site/`, com [Astro Starlight](https://starlight.astro.build). As páginas de `docs/` e o `AGENTS.md` do template são copiados para o site a cada build, então a documentação tem uma única fonte. Para ver localmente:

```bash
cd site && npm ci && npm run dev
```

O workflow `pages.yml` publica o site no GitHub Pages a cada envio ao `main`.
