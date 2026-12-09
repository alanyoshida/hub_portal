# Token de identidade do Hub

Todo serviço atrás do gateway do Hub recebe a identidade da pessoa por um token assinado, nunca por cabeçalhos soltos. Este documento descreve o token e como validá-lo.

## Como o token chega

O gateway anexa o token a cada requisição que encaminha, no cabeçalho:

```
X-Hub-Identity: <token>
```

O navegador nunca vê esse token. Se uma requisição vinda do navegador já trouxer um cabeçalho `X-Hub-Identity`, o gateway o descarta e coloca o dele. Os cookies do próprio Hub (todos com nome começando por `hub_` ou `__Host-hub_`) também são removidos antes do encaminhamento. Cada sistema recebe as requisições no endereço próprio dele, com o caminho como a pessoa pediu: a rota está no nome do endereço e na audiência do token, não no caminho.

Requisições que não vêm de uma pessoa logada, como as do pipeline na API de registro, chegam sem o cabeçalho.

## Formato

O token é um JWT assinado com ES256 (ECDSA P-256 com SHA-256). O cabeçalho do JWT traz `kid`, o identificador da chave usada.

| Claim    | Conteúdo |
|----------|----------|
| `iss`    | Sempre `hub` |
| `aud`    | Serviço de destino. Um sistema recebe a própria rota (`cadastro-pets`); o admin do Hub recebe `hub-admin` nas telas do Hub e `hub-menu` nas chamadas do menu feitas de dentro de um sistema, que só valem em `/api/menu/` |
| `sub`    | Identificador estável da pessoa, vindo do Keycloak |
| `name`   | Nome para exibição |
| `groups` | Grupos da pessoa, sem barra inicial (`/org/time-pets` vira `org/time-pets`). Lista vazia quando não há grupos |
| `permissions` | Só nos tokens para sistemas: as permissões gerais da pessoa naquele sistema, em ordem alfabética. Lista vazia quando a pessoa entra no sistema sem nenhuma permissão |
| `iat`, `nbf` | Momento da emissão |
| `exp`    | 60 segundos após a emissão |
| `jti`    | Identificador único do token |

## Exemplo de conteúdo

```json
{
  "iss": "hub",
  "aud": ["hub-admin"],
  "sub": "8f2c1d7e-3b4a-4f6e-9a1b-2c3d4e5f6a7b",
  "name": "Ana Admin",
  "groups": ["hub-admins"],
  "iat": 1795000000,
  "nbf": 1795000000,
  "exp": 1795000060,
  "jti": "q3V0b2tlbi1leGVtcGxv"
}
```

## Exemplo de token para um sistema

```json
{
  "iss": "hub",
  "aud": ["cadastro-pets"],
  "sub": "8f2c1d7e-3b4a-4f6e-9a1b-2c3d4e5f6a7b",
  "name": "Carla Usuaria",
  "groups": ["veterinarios"],
  "permissions": ["pets_criar", "pets_ler"],
  "iat": 1795000000,
  "nbf": 1795000000,
  "exp": 1795000060,
  "jti": "c2lzdGVtYS1leGVtcGxv"
}
```

O gateway só encaminha a um sistema quem tem pelo menos uma role nele, então todo token que chega a um sistema é de alguém com acesso. As permissões refletem as roles e concessões do Hub com atraso de no máximo 10 segundos. As permissões que podem aparecer são as declaradas no modelo publicado pelo sistema (veja `docs/permission-model.md`).

## Chaves públicas

O gateway publica as chaves de validação, no formato JWK Set, em:

```
GET /_hub/.well-known/jwks.json
```

Dentro do cluster, os serviços buscam esse endereço pelo nome interno do gateway. A resposta pode ser guardada em cache por até 5 minutos. Ao receber um token com um `kid` desconhecido, o serviço deve buscar as chaves de novo, mas não mais que uma vez a cada 10 segundos.

## Como validar

Um serviço deve recusar a requisição com status 401 se qualquer uma destas verificações falhar:

1. O cabeçalho `X-Hub-Identity` está presente.
2. O algoritmo é `ES256`. Qualquer outro, inclusive `none`, é recusado.
3. A assinatura confere com a chave do JWK Set indicada por `kid`.
4. `iss` é `hub`.
5. `aud` contém o nome do próprio serviço; para um sistema, a própria rota. Um token emitido para outro serviço ou sistema não vale.
6. `exp` e `nbf` estão dentro do prazo, com tolerância de até 5 segundos para diferença de relógio.
7. `sub` não está vazio.

O token vale só para a requisição em que veio. Não deve ser guardado nem repassado a outros serviços.
