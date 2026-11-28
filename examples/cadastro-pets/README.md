# Cadastro de Pets (sistema de exemplo)

Um sistema mínimo que mostra o caminho completo de um sistema atrás do Hub: entregue pelo próprio pipeline, registrado e com o modelo de permissões publicado no Hub, e acessado pelas pessoas através do gateway.

## O que ele faz

- Lista, cadastra e exclui pets, guardados em memória.
- Só atende requisições com um token de identidade válido emitido pelo gateway do Hub para a audiência `cadastro-pets`. Sem token, ou com token de outro sistema, responde 401.
- Mostra quem é a pessoa e as permissões que o Hub entregou.
- Exige `pets_ler` para listar, `pets_criar` para cadastrar e `pets_excluir` para excluir. Sem a permissão, responde 403.

Rotas, todas sob o prefixo `/cadastro-pets`, que o gateway repassa inteiro:

| Rota | Permissão |
|------|-----------|
| `GET /cadastro-pets/` | página HTML |
| `GET /cadastro-pets/api/pets` | `pets_ler` |
| `POST /cadastro-pets/api/pets` | `pets_criar` |
| `DELETE /cadastro-pets/api/pets/{id}` | `pets_excluir` |
| `GET /healthz` | nenhuma, sem token |

## Modelo de permissões como código

`authz/model.fga` declara as três permissões. É o arquivo que o pipeline publica no Hub (veja `docs/permission-model.md`).

`authz/model.fga.yaml` traz os testes do modelo, rodados com a CLI do OpenFGA. Como a CLI precisa do modelo inteiro, `authz/hub.fga` é uma cópia do módulo base do Hub; um teste Go falha se a cópia ficar diferente do original.

```bash
make example-test
```

## Pipeline

`pipeline.sh` registra o sistema e publica o modelo com a chave de registro emitida por um admin do Hub:

```bash
HUB_URL=http://localhost:18300 HUB_REGISTRATION_KEY=hubk_... ./examples/cadastro-pets/pipeline.sh
```

`PETS_INTERNAL_ADDRESS` muda o endereço interno registrado; o padrão é o serviço no cluster, `cadastro-pets.pets.svc.cluster.local:8080`.

## Imagem e cluster

A imagem é construída a partir da raiz do repositório, porque o exemplo usa a validação de token do Hub:

```bash
docker build -f examples/cadastro-pets/Dockerfile -t cadastro-pets:dev .
```

`deploy/k8s.yaml` cria o namespace `pets`, o Deployment, o Service e uma NetworkPolicy que só aceita conexões do gateway do Hub. Com o cluster local no ar (`make kind-up`), `make kind-example` constrói a imagem, carrega no cluster e aplica os manifests, e `./scripts/kind-check.sh` roda o pipeline do exemplo contra o Hub do cluster e testa o caminho completo.

## Configuração

| Variável | Padrão | Descrição |
|----------|--------|-----------|
| `PETS_JWKS_URL` | obrigatória | Chaves públicas do gateway do Hub |
| `PETS_ROUTE` | `cadastro-pets` | Rota do sistema no Hub, usada como audiência do token |
| `PETS_ADDR` | `:8080` | Endereço em que o servidor escuta |
