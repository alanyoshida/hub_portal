# Modelo de permissões de um sistema

Cada sistema declara, como código no próprio repositório, as permissões que existem nele. O pipeline publica esse arquivo no Hub, e a partir daí admins e donos do sistema podem montar roles com essas permissões e conceder as roles a grupos do diretório.

O Hub usa o [OpenFGA](https://openfga.dev) como motor de autorização. O arquivo do sistema é um módulo da linguagem de modelagem do OpenFGA, que o Hub junta com o seu próprio módulo base.

## O que o Hub já declara

O módulo base do Hub define os tipos `user`, `group`, `role` e `system`, e a relação `access` em `system`, que toda role do sistema concede. Esses nomes são reservados: o módulo do sistema não pode declará-los nem estendê-los, com exceção do tipo `system`.

## O que o sistema declara

Nesta etapa, o módulo do sistema só estende o tipo `system` com uma relação por permissão, sempre atribuível a `role#assignee`:

## Exemplo de módulo

```fga
module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_criar: [role#assignee]
    define pets_excluir: [role#assignee]
```

Regras:

- Use `extend type system`, nunca `type system`.
- Cada permissão é `define <nome>: [role#assignee]`, sem relações derivadas nem outros tipos de atribuição.
- Nomes de permissão usam letras minúsculas, números e sublinhado, começando por letra.
- Outros tipos, como `type pet`, ainda não são aceitos: regras por registro chegam numa etapa posterior.

## Publicação

O pipeline usa a mesma chave de registro do sistema, depois que o sistema já foi registrado:

```bash
jq -n --rawfile module authz/model.fga '{module: $module}' |
  curl -sS --fail-with-body -X PUT "$HUB_URL/api/registration/system/permissions" \
    -H "Authorization: Bearer $HUB_REGISTRATION_KEY" \
    -H "Content-Type: application/json" \
    --data @-
```

A resposta traz a versão, as permissões declaradas, se algo mudou e as roles que perderam alguma permissão:

```json
{"version": 2, "permissions": ["pets_criar", "pets_ler"], "changed": true, "affected_roles": ["Operador"]}
```

| Status | Quando |
|--------|--------|
| `200`  | Modelo publicado, ou idêntico ao atual (nesse caso `changed` é `false` e nenhuma versão nova é criada) |
| `400`  | Módulo inválido. `mensagem` explica o problema e `linha` aponta a linha no arquivo, quando houver |
| `401`  | Chave ausente, desconhecida ou revogada |
| `403`  | A chave ainda não tem sistema ligado: registre o sistema antes |

Publicar uma versão que deixa de declarar uma permissão retira essa permissão de todas as roles do sistema.

## Como o sistema usa as permissões

O sistema não consulta o Hub para saber o que a pessoa pode fazer. Cada requisição que chega pelo Hub traz, no token de identidade, o claim `permissions` com as permissões gerais da pessoa naquele sistema. Veja `docs/identity-token.md`.
