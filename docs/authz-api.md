# API de autorização para sistemas

Um sistema atrás do Hub tem dois tipos de regra de acesso:

- **Permissões gerais** ("pode excluir pets"): vêm prontas no token de identidade, no claim `permissions` (veja `docs/identity-token.md`). Não é preciso consultar o Hub.
- **Regras por registro** ("pode editar o pet 7, porque é da clínica dele"): o sistema declara tipos próprios no modelo de permissões (veja `docs/permission-model.md`), grava as relações entre os registros e pergunta ao Hub se a pessoa tem uma relação com um registro. É para isso que serve esta API.

O sistema nunca fala direto com o OpenFGA e nunca recebe credenciais dele. Cada sistema tem o próprio espaço de autorização, e a API só alcança o espaço de quem chama.

## Onde fica

A API é servida pelo gateway num endereço interno do cluster, fora do acesso público. O navegador não alcança a API e não precisa dela. No cluster, o endereço é o do Service `hub-authz` do namespace do Hub, na porta `18002`. O mesmo endereço também publica as chaves públicas que validam o token, em `/_hub/.well-known/jwks.json`.

## Variáveis do contrato

Todo sistema lê a configuração do Hub destas variáveis, que o deploy, o emulador local e a suíte de conformidade preenchem:

| Variável | Conteúdo |
|----------|----------|
| `HUB_ROUTE` | A rota do sistema, por exemplo `cadastro-pets`. É a audiência esperada no token |
| `HUB_JWKS_URL` | Endereço das chaves públicas que validam o token |
| `HUB_AUTHZ_URL` | Endereço base desta API, sem barra no fim |
| `HUB_RUNTIME_CREDENTIAL` | Credencial de execução do sistema, para gravar relações e enviar notificações. Só é necessária se o sistema usa regras por registro ou envia notificações |

## Quem é a pessoa, qual é o sistema

- **Checagem e listagem** usam o token de identidade que o sistema acabou de receber do gateway, repassado sem mudanças no cabeçalho `X-Hub-Identity`. O sistema consultado é sempre o da audiência do token. O token vale 60 segundos: chame a API durante o atendimento da requisição que trouxe o token, nunca depois.
- **Gravação** usa a credencial de execução do sistema, em `Authorization: Bearer <credencial>`. Admins e o grupo dono emitem e revogam credenciais na página de acesso do sistema, no Hub. Uma credencial revogada deixa de funcionar na hora.

Nenhuma chamada tem um campo dizendo qual é o sistema: ele sai sempre do token ou da credencial.

## Objetos e sujeitos

Um **objeto** é um registro de um tipo do sistema:

```json
{"type": "pet", "id": "7"}
```

Um **sujeito** é quem recebe a relação:

| Sujeito | Forma |
|---------|-------|
| Uma pessoa | `{"type": "user", "id": "<sub do token>"}` |
| Os integrantes de um grupo do diretório | `{"type": "group", "id": "veterinarios", "relation": "member"}` |
| Um registro do sistema | `{"type": "clinic", "id": "centro"}` |
| Quem tem uma relação com um registro | `{"type": "clinic", "id": "centro", "relation": "member"}` |

Ids são texto livre de até 256 bytes, inclusive com espaços e acentos. Tipos e relações usam letras minúsculas, números e sublinhado. Os tipos `user`, `group`, `role` e `system` são do Hub: objetos desses tipos são recusados, e `role` e `system` também não são aceitos como sujeito.

Os grupos da pessoa vêm do token. Uma relação concedida a um grupo vale para todos os integrantes dele.

## Gravar relações

`POST $HUB_AUTHZ_URL/_hub/authz/write`, com a credencial de execução. Até 100 relações por chamada entre `writes` e `deletes`, aplicadas todas ou nenhuma. Gravar uma relação que já existe ou apagar uma que não existe não é erro.

<!-- exemplo pedido=write -->
```json
{
  "writes": [
    {"object": {"type": "clinic", "id": "centro"}, "relation": "member", "subject": {"type": "group", "id": "veterinarios", "relation": "member"}},
    {"object": {"type": "pet", "id": "7"}, "relation": "clinic", "subject": {"type": "clinic", "id": "centro"}},
    {"object": {"type": "pet", "id": "8"}, "relation": "clinic", "subject": {"type": "clinic", "id": "norte"}}
  ],
  "deletes": []
}
```

<!-- exemplo resposta=write -->
```json
{"written": 3, "deleted": 0}
```

## Checar

`POST $HUB_AUTHZ_URL/_hub/authz/check`, com o token da pessoa em `X-Hub-Identity`. Até 50 checagens por chamada; os resultados vêm na mesma ordem.

<!-- exemplo pedido=check -->
```json
{
  "checks": [
    {"relation": "editor", "object": {"type": "pet", "id": "7"}},
    {"relation": "editor", "object": {"type": "pet", "id": "8"}}
  ]
}
```

<!-- exemplo resposta=check -->
```json
{"results": [{"allowed": true}, {"allowed": false}]}
```

### Leitura sem atraso

Por padrão, a resposta pode vir de um cache de até 5 segundos. Para ações sensíveis logo depois de uma mudança, como excluir um registro, peça `"fresh": true`: a checagem lê o estado mais recente, com um custo um pouco maior.

```json
{"fresh": true, "checks": [{"relation": "editor", "object": {"type": "pet", "id": "7"}}]}
```

## Listar

`POST $HUB_AUTHZ_URL/_hub/authz/list-objects`, com o token da pessoa. Devolve os ids dos registros de um tipo com os quais a pessoa tem a relação. Aceita `fresh` como a checagem.

<!-- exemplo pedido=list -->
```json
{"type": "pet", "relation": "editor"}
```

<!-- exemplo resposta=list -->
```json
{"objects": ["7"]}
```

## Erros

Toda resposta de erro tem o formato `{"error": "<código>", "mensagem": "<explicação>"}`.

| Status | Código | Quando |
|--------|--------|--------|
| `400` | `corpo_invalido` | JSON malformado ou com campos desconhecidos |
| `400` | `pedido_invalido` | Tipo do Hub, nome inválido, id vazio, sujeito não aceito, chamada vazia ou acima do limite |
| `400` | `fora_do_modelo` | O modelo do sistema não tem o tipo ou a relação, ou não aceita aquele sujeito |
| `401` | `token_invalido` | Token ausente, expirado, adulterado ou emitido para o admin do Hub |
| `401` | `credencial_invalida` | Credencial ausente, desconhecida ou revogada |
| `409` | `sistema_indisponivel` | O sistema não está aprovado, foi desativado ou ainda não tem espaço de autorização |
| `502` | `autorizacao_indisponivel` | O serviço de autorização não respondeu; tente de novo |

Na dúvida, negue: se a API não responder, o sistema não deve liberar a ação.

## Veja também

- `docs/identity-token.md`: o token de identidade e como validá-lo.
- `docs/permission-model.md`: o modelo de permissões e as regras por registro.
- `docs/hub-menu.md`: o menu que o Hub injeta nas páginas do sistema.
- `docs/notifications.md`: como o sistema envia notificações, com a mesma credencial.

## O que não é registrado

As relações gravadas pelos sistemas são dados do próprio sistema e não entram na auditoria do Hub. A reconstrução do espelho feita por um admin nunca mexe nelas.
