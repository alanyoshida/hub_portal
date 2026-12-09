# Design

## Context

`deploy/k8s/base` tem o Hub (gateway com duas réplicas, admin com a migração num init container, Services, Ingress e a NetworkPolicy do admin) e lê a configuração de dois ConfigMaps, `hub-gateway` e `hub-admin`, e dos Secrets `hub-secrets` e `hub-signing-key`, que nenhum overlay gera. O overlay `dev` acrescenta as dependências de desenvolvimento (`hub-deps`) e gera os ConfigMaps com endereços `localhost`. As imagens do Hub só existem no kind, construídas por `scripts/kind-up.sh`.

## Goals / Non-Goals

**Goals:**
- Um overlay que se aplica num cluster real trocando só domínios e versão, com o que o ambiente precisa fornecer escrito.
- Uma verificação automática que impede o overlay de voltar a ter valores de desenvolvimento ou de quebrar o isolamento das origens.
- Imagens do Hub publicadas, versionadas por commit e por tag.

**Non-Goals:**
- Subir Postgres, Keycloak ou OpenFGA de produção, emitir certificados ou criar Secrets: cada organização tem os seus.
- Escolher o controlador de Ingress. O overlay não fixa classe nem anotações de um controlador.
- Integração real com o AD, que é uma mudança própria.

## Decisions

### Overlay só com valores, sem dependências

`deploy/k8s/prod` usa a base, gera os dois ConfigMaps com `configMapGenerator`, substitui as regras do Ingress por um patch com `tls`, acrescenta `HUB_OPENFGA_TOKEN` ao gateway e ao admin a partir de `hub-secrets` e cria um PodDisruptionBudget (`minAvailable: 1`) para o gateway. Os domínios de exemplo são `hub.empresa.example` e `{rota}.empresa-apps.example`, num site diferente, e o Keycloak em `login.empresa.example`.

Alternativa considerada: um chart Helm com valores. O repositório já usa Kustomize no `dev` e no kind, e trocar domínios num overlay é tão simples quanto num `values.yaml`.

### Chave do OpenFGA obrigatória em produção

No `dev` o OpenFGA roda sem autenticação. Em produção, o store de cada sistema guarda quem acessa o quê; o overlay exige a chave pré-compartilhada no Secret (`openfga-token`), sem `optional`, para o pod não subir sem ela.

### TLS com Secrets fornecidos pelo ambiente

O Ingress declara `hub-tls` para o host do Hub e `hub-sistemas-tls` para o curinga. Quem opera escolhe como emiti-los (cert-manager com desafio DNS-01, que o curinga exige, ou a PKI da organização). Os fluxos SSE (`/api/notifications/stream`, `/_hub/menu/fluxo`) ficam abertos por muito tempo: a documentação pede que o Ingress não corte conexões ociosas em menos de alguns minutos e não guarde a resposta em buffer.

### Imagens no GHCR, fixadas por versão

Um workflow publica `hub-gateway` e `hub-admin` (alvos já existentes do `Dockerfile`) para amd64 e arm64, com as tags `main`, `sha-<commit>` e a tag `v*`. O overlay aponta para `ghcr.io/alanyoshida/hub-gateway` e `hub-admin` com a tag `main`. A documentação manda fixar uma versão (`sha-<commit>` ou `v*`) com `kustomize edit set image` no repositório de deploy. A verificação recusa `dev` e `latest`, mas aceita `main`, para o exemplo funcionar sem uma versão publicada.

### Verificação como teste Go

Um teste em `deploy/k8s` roda `kubectl kustomize deploy/k8s/prod`, lê os documentos com `gopkg.in/yaml.v3` e confere as regras. A validação de endereços reaproveita `origins.Parse`, a mesma do gateway. O "mesmo site" é comparado pelo domínio registrável (`publicsuffix.EffectiveTLDPlusOne`). Sem `kubectl` o teste é pulado localmente e falha quando `CI` está definido, porque a CI precisa provar o overlay a cada mudança.

## Risks / Trade-offs

- [Domínios de exemplo aplicados por engano] → `.example` não resolve; o Ingress não recebe tráfego e o login falha cedo, sem expor nada.
- [Tag `main` em produção] → A documentação e o comentário no overlay pedem uma versão fixa. A verificação não a exige, para o repositório não precisar de uma versão publicada.
