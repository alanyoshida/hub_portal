# Cadastro de Pets (sistema de exemplo)

Um sistema mínimo que mostra o caminho completo de um sistema atrás do Hub: desenvolvido com o Hub local, verificado pela suíte de conformidade, entregue pelo próprio pipeline, registrado e com o modelo de permissões publicado no Hub, e acessado pelas pessoas através do gateway.

Os arquivos do contrato ficam em `hub/`, no mesmo formato do repositório template (`templates/hub-system/`).

## O que ele faz

- Lista, cadastra, edita e exclui pets, guardados em memória. Cada pet é de uma clínica.
- Só atende requisições com um token de identidade válido emitido pelo Hub para a audiência `cadastro-pets`. Sem token, ou com token de outro sistema, responde 401.
- **Permissões gerais**, do token: `pets_ler` para listar, `pets_criar` para cadastrar, `pets_editar` para editar e `pets_excluir` para excluir. Sem a permissão, responde 403 com `sem_permissao`.
- **Regra por registro**, pela API de autorização do Hub: só quem é da clínica do pet pode editá-lo ou excluí-lo, e só se cadastra pet na própria clínica. Fora da clínica, responde 403 com `fora_da_clinica`. A exclusão checa sem atraso (`fresh`).
- Se o Hub não responder, nega a ação (503).
- **Notificação**: ao cadastrar um pet, avisa quem cadastrou pelas notificações do Hub (`docs/notifications.md`), com link para a lista. Se o aviso falhar, o cadastro continua valendo.

As clínicas e quem trabalha em cada uma:

| Clínica | Grupo do diretório |
|---------|--------------------|
| `centro` (Clínica Centro) | `veterinarios` |
| `norte` (Clínica Norte) | `time-pets` |

Ao iniciar, o sistema grava no Hub os membros das clínicas e a clínica de cada pet guardado, e só fica pronto (`/healthz` 204) depois disso. Ao cadastrar, grava a clínica do pet novo; ao excluir, apaga a relação.

Rotas, todas sob o prefixo `/cadastro-pets`, que o gateway repassa inteiro:

| Rota | Permissão | Regra por registro |
|------|-----------|--------------------|
| `GET /cadastro-pets/` | página HTML | mostra as clínicas da pessoa |
| `GET /cadastro-pets/api/pets` | `pets_ler` | `editavel` em cada pet |
| `POST /cadastro-pets/api/pets` | `pets_criar` | `member` da clínica escolhida |
| `PATCH /cadastro-pets/api/pets/{id}` | `pets_editar` | `editor` do pet |
| `DELETE /cadastro-pets/api/pets/{id}` | `pets_excluir` | `editor` do pet, sem atraso |
| `GET /healthz` | nenhuma, sem token | |

`hubauthz.go` é o cliente da API interna do Hub (autorização e notificações): poucas chamadas JSON, que qualquer linguagem repete.

## Modelo de permissões como código

`hub/authz/model.fga` declara as permissões gerais e os tipos `clinic` e `pet`, com `editor` derivado dos membros da clínica. É o arquivo que o pipeline publica no Hub (veja `docs/permission-model.md`).

`hub/authz/model.fga.yaml` traz os testes do modelo, rodados com a CLI do OpenFGA. Como a CLI precisa do modelo inteiro, `hub/authz/hub.fga` é uma cópia do módulo base do Hub; um teste Go falha se a cópia ficar diferente do original.

```bash
make example-test
```

## Desenvolvimento local

O Hub local (`hub-dev-gateway`) fica na frente do sistema, entrega o token da pessoa escolhida e oferece a API de autorização com o modelo do repositório:

```bash
make tools
./bin/hub-dev-gateway -config examples/cadastro-pets/hub/hub-dev.yaml
```

```bash
HUB_ROUTE=cadastro-pets HUB_JWKS_URL=http://localhost:18402/_hub/.well-known/jwks.json HUB_AUTHZ_URL=http://localhost:18402 HUB_RUNTIME_CREDENTIAL=hubrt_local go run ./examples/cadastro-pets
```

Abra `http://localhost:18400/cadastro-pets/` e troque de pessoa em `http://localhost:18400/_hub/dev`. As pessoas estão em `hub/hub-dev.yaml`.

## Conformidade

Com o sistema rodando como acima (sem o emulador, que usa a mesma porta 18402), a suíte verifica o contrato nas rotas de `hub/conformance.yaml`:

```bash
./bin/hub-conformance -config examples/cadastro-pets/hub/conformance.yaml
```

## Pipeline

`hub/pipeline.sh` é o mesmo script do template: `model-test`, `conformance`, `register` e `publish`, ou `all`. Os dois últimos usam a chave de registro emitida por um admin do Hub:

```bash
HUB_URL=http://localhost:18300 HUB_REGISTRATION_KEY=hubk_... ./examples/cadastro-pets/hub/pipeline.sh register
```

`HUB_INTERNAL_ADDRESS` muda o endereço interno de `hub/registration.json`.

## Imagem e cluster

A imagem é construída a partir da raiz do repositório, porque o exemplo usa a validação de token do Hub:

```bash
docker build -f examples/cadastro-pets/Dockerfile -t cadastro-pets:dev .
```

`deploy/k8s.yaml` cria o namespace `pets`, o Deployment, o Service e duas NetworkPolicies: só o gateway do Hub alcança o sistema, e o sistema só alcança o endereço interno do Hub (`hub-authz`) e o DNS. A credencial de execução vem do Secret `cadastro-pets-hub` (chave `runtime-credential`), emitida no Hub na página de acesso do sistema. Com o cluster local no ar (`make kind-up`), `make kind-example` constrói a imagem e aplica os manifests, e `./scripts/kind-check.sh` registra o sistema, emite a credencial, cria o Secret e testa o caminho completo.

## Configuração

| Variável | Padrão | Descrição |
|----------|--------|-----------|
| `HUB_ROUTE` | `cadastro-pets` | Rota do sistema no Hub, usada como audiência do token |
| `HUB_JWKS_URL` | obrigatória | Chaves públicas do Hub |
| `HUB_AUTHZ_URL` | obrigatória | API de autorização do Hub |
| `HUB_RUNTIME_CREDENTIAL` | obrigatória | Credencial de execução do sistema |
| `PETS_ADDR` | `:8080` | Endereço em que o servidor escuta |
