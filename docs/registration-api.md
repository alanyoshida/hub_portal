# API de registro de sistemas

O pipeline de cada sistema usa esta API para registrar o sistema no Hub e para mantê-lo atualizado a cada entrega.

## Antes de começar

Um admin do Hub emite uma chave de registro na tela **Chaves de registro**. O valor da chave aparece uma única vez; guarde-o como segredo do pipeline (por exemplo, `HUB_REGISTRATION_KEY`).

A chave fica ligada ao sistema no primeiro registro e, a partir daí, só serve para atualizá-lo. Se a chave vazar, peça ao admin que a revogue.

## Chamada

```
PUT /api/registration/system
Authorization: Bearer <chave de registro>
Content-Type: application/json
```

| Campo              | Obrigatório | Regras |
|--------------------|-------------|--------|
| `name`             | sim | Até 100 caracteres |
| `description`      | não | Até 500 caracteres |
| `route`            | sim | Um único segmento com letras minúsculas, números e hífens, como `cadastro-pets`. Não pode ser uma rota reservada ao Hub (`api`, `admin`, `assets`, `editar`, `healthz`, `static`, `login`, `logout`, `hub`). Depois do primeiro registro, não muda |
| `internal_address` | sim | Serviço do cluster no formato `servico.namespace.svc[.cluster.local][:porta]`, fora do namespace do Hub |
| `image`            | não | Imagem do card em base64: PNG, JPEG, GIF ou WebP, com até 512 KB |

## Exemplo

```bash
curl -sS --fail-with-body -X PUT "$HUB_URL/api/registration/system" \
  -H "Authorization: Bearer $HUB_REGISTRATION_KEY" \
  -H "Content-Type: application/json" \
  --data '{
    "name": "Cadastro de Pets",
    "description": "Cadastro dos pets atendidos pela clínica",
    "route": "cadastro-pets",
    "internal_address": "cadastro-pets.pets.svc.cluster.local:8080"
  }'
```

Para enviar a imagem do card, acrescente o campo `image` com o arquivo em base64, por exemplo `"image": "'"$(base64 -w0 card.png)"'"` dentro do JSON acima.

## Respostas

| Status | Quando |
|--------|--------|
| `201`  | Primeiro registro: o sistema foi criado e aguarda aprovação de um admin |
| `200`  | O sistema já existia e foi atualizado, ou os dados enviados já eram os atuais |
| `400`  | Dados inválidos. O campo `campos` da resposta indica cada problema |
| `401`  | Chave ausente, desconhecida ou revogada |
| `403`  | A chave pertence a outro sistema (a rota enviada é diferente da registrada) |
| `409`  | A rota já é usada por outro sistema |

O corpo das respostas `200` e `201` traz o sistema, inclusive o campo `status`: `pending` (aguardando aprovação), `approved`, `refused` ou `disabled`.

## O que acontece depois

- Enquanto o sistema está pendente, o pipeline pode reenviar os dados quantas vezes quiser.
- Um admin aprova o sistema e indica o grupo dono, ou o recusa com um motivo.
- Se o sistema for recusado, a rota fica livre e a mesma chave pode registrar de novo, com os dados corrigidos.
- Depois de aprovado, as atualizações enviadas pelo pipeline entram direto, sem nova aprovação, e nunca mudam o estado nem o grupo dono.
