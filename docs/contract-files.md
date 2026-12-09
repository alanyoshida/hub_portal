# Arquivos do contrato: hub-dev.yaml e conformance.yaml

Todo sistema criado a partir do template ([alanyoshida/hub-system-template](https://github.com/alanyoshida/hub-system-template)) tem dois arquivos que configuram as ferramentas do Hub: `hub/hub-dev.yaml`, para o Hub local (`hub-dev-gateway`), e `hub/conformance.yaml`, para a suíte de conformidade (`hub-conformance`). Campos desconhecidos são recusados, para que um erro de digitação não passe em silêncio.

## hub-dev.yaml

```yaml
route: agenda                  # rota do sistema: audiência do token; o Hub local o serve na raiz
name: Agenda Clínica           # nome no menu do Hub (padrão: a rota)
upstream: http://localhost:8080 # onde o sistema roda
listen: ":18400"               # endereço público do Hub local (padrão :18400)
authz_listen: ":18402"         # chaves públicas e API interna (padrão :18402)
model: authz/model.fga         # modelo de permissões, relativo a este arquivo
credential: hubrt_local        # credencial de execução aceita localmente (padrão hubrt_local)
people:                        # pessoas simuladas; a primeira é a padrão
  - id: ana                    # vira o sub do token
    name: Ana                  # vira o name do token (padrão: o id)
    groups: [veterinarios]     # vira groups; pode ser []
    permissions: [agenda_ver]  # permissões gerais no token; pode ser []
relations:                     # gravadas no espaço de autorização ao iniciar; pode ser []
  - object: {type: clinica, id: centro}
    relation: member
    subject: {type: group, id: veterinarios, relation: member}
```

As relações usam o mesmo formato da API de autorização ([authz-api.md](authz-api.md)). Declare aqui as relações fixas que o sistema grava ao iniciar, para o Hub local e a suíte já começarem com elas.

O Hub local escolhe a pessoa pelo cookie da página `/_hub/dev` ou, em scripts, pelo cabeçalho `X-Hub-Dev-Pessoa: <id>`, em qualquer caminho dele: as páginas do sistema e o menu do Hub em `/_hub/menu/`. O Hub local serve o sistema na raiz, como o Hub serve no endereço do sistema, e reserva `/_hub/` para si.

O Hub local e a suíte assinam os tokens com a mesma chave de desenvolvimento, fixa, em toda execução e em toda máquina. Ela só vale para quem aponta `HUB_JWKS_URL` para o Hub local; o Hub de verdade nunca a usa.

## conformance.yaml

```yaml
dev_config: hub-dev.yaml       # o hub-dev.yaml com modelo, pessoas e relações (padrão hub-dev.yaml)
person: ana                    # quem faz as requisições (padrão: a primeira pessoa)
home: /                       # página inicial verificada (padrão /)
ready: /healthz                # espera este caminho responder 2xx antes de começar
timeout: 60s                   # quanto esperar o sistema (padrão 60s)
checks:
  - name: marcar consulta
    method: POST               # padrão GET
    path: /api/consultas
    body: '{"pet": "Rex", "tutor": "Joana", "data_hora": "2030-01-10T10:00", "clinica": "centro"}'
    headers: {Accept: application/json}
    permission: agenda_marcar  # permissão geral exigida (opcional)
    expect: 201                # status com a permissão (padrão 200)
    save: {consulta: id}       # guarda o campo id da resposta como {{consulta}}
  - name: cancelar de outra clínica
    method: POST
    path: /api/consultas/{{consulta}}/cancelar
    permission: agenda_cancelar
    person: davi               # roda como outra pessoa do hub-dev.yaml
    expect: 403                # recusa por regra de registro
  - name: cancelar da própria clínica
    method: POST
    path: /api/consultas/{{consulta}}/cancelar
    permission: agenda_cancelar
    expect: 200
```

Todo `path` começa por `/`, na raiz do sistema, e nunca por `/_hub/`, que é do Hub; a suíte recusa o roteiro antes de rodar se algum caminho fugir disso.

As verificações rodam na ordem do arquivo. Para cada uma, a suíte faz, nesta ordem:

1. as recusas de token: sem token, de outro sistema, do admin do Hub, expirado e de outra chave (espera 401 ou 403);
2. se houver `permission`, a mesma requisição com um token sem essa permissão (espera 403);
3. a requisição com todas as permissões do modelo, como `person` (espera `expect`); se der certo, guarda os campos de `save`.

`{{nome}}` vale em `path`, `body` e `headers` depois que alguma verificação anterior o guardou com `save`; `save` lê campos do primeiro nível de uma resposta JSON. Antes das rotas, a suíte verifica que a página inicial responde com sucesso a um token válido ("responde na raiz") e que a CSP dela, se houver, permite o menu do Hub ("permite o menu do Hub").

O espaço de autorização da suíte começa a cada execução só com as relações do `hub-dev.yaml`. Um sistema que grava as relações fixas periodicamente e usa ids únicos pode rodar a suíte várias vezes sem reiniciar.
