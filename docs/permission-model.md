# Modelo de permissões de um sistema

Cada sistema declara, como código no próprio repositório, as permissões que existem nele. O pipeline publica esse arquivo no Hub, e a partir daí admins e donos do sistema podem montar roles com essas permissões e conceder as roles a grupos do diretório.

O Hub usa o [OpenFGA](https://openfga.dev) como motor de autorização. O arquivo do sistema é um módulo da linguagem de modelagem do OpenFGA, que o Hub junta com o seu próprio módulo base.

## O que o Hub já declara

O módulo base do Hub define os tipos `user`, `group`, `role` e `system`, e a relação `access` em `system`, que toda role do sistema concede. Esses nomes são reservados: o módulo do sistema não pode declará-los nem estendê-los, com exceção do tipo `system`.

## O que o sistema declara

O módulo do sistema tem duas partes:

- **Permissões gerais**: valem para o sistema como um todo ("pode excluir pets"). São relações em `extend type system`, sempre atribuíveis a `role#assignee`. Admins e donos montam roles com elas no Hub, e elas chegam ao sistema no token de identidade.
- **Regras por registro** (opcional): valem para um registro específico ("pode editar o pet 7, porque é da clínica dele"). São tipos próprios do sistema, como `clinic` e `pet`, com relações entre eles. O sistema grava e consulta essas relações pela API de autorização do Hub (`docs/authz-api.md`).

## Exemplo de módulo

```fga
module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_criar: [role#assignee]
    define pets_excluir: [role#assignee]

type clinic
  relations
    define member: [user, group#member]

type pet
  relations
    define clinic: [clinic]
    define editor: member from clinic
```

Aqui, quem é membro de uma clínica (diretamente ou por um grupo do diretório) é `editor` de todo pet ligado a ela.

Regras das permissões gerais:

- Use `extend type system`, nunca `type system`.
- Cada permissão é `define <nome>: [role#assignee]`, sem relações derivadas nem outros tipos de atribuição.

Regras dos tipos próprios:

- Declare com `type <nome>`, nunca com `extend`.
- Atribuições diretas aceitam `user`, `group#member` e os tipos do próprio sistema (com ou sem `#relação`).
- Relações derivadas são livres dentro do módulo: `or`, `and`, `but not`, `<relação> from <relação>` e relações computadas.
- Não são aceitos: `role`, `system`, curingas (`user:*`) e condições. Roles e o acesso ao sistema são só do Hub.

Regras gerais:

- Nomes de tipos, permissões e relações usam letras minúsculas, números e sublinhado, começando por letra.
- O módulo é validado por inteiro, como o OpenFGA faria: uma relação que refere algo inexistente é recusada.

### Tipos removidos

Uma versão nova pode deixar de declarar um tipo próprio ou uma relação. As relações já gravadas para eles continuam no espaço do sistema, mas deixam de valer nas checagens. Apagá-las é responsabilidade do sistema, pela API de autorização, antes de publicar a versão que as remove. A reconstrução do espelho feita por um admin nunca mexe nas relações dos tipos próprios.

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

Para as permissões gerais, o sistema não consulta o Hub: cada requisição que chega pelo Hub traz, no token de identidade, o claim `permissions` com as permissões gerais da pessoa naquele sistema. Veja `docs/identity-token.md`.

Para as regras por registro, o sistema usa a API de autorização do Hub durante o atendimento da requisição. Veja `docs/authz-api.md`.
