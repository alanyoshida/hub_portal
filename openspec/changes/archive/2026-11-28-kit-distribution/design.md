# Design

## Context

Ver proposal.md. O `Dockerfile` já tem os alvos `hub-dev-gateway` e `hub-conformance`, compilados para a arquitetura de quem constrói. O template (`templates/hub-system`) chama as ferramentas pelo `PATH`. O repositório do Hub é público e não tem CI.

## Goals / Non-Goals

**Goals:** um time de fora consegue começar e verificar um sistema só com o template publicado e as ferramentas públicas.

**Non-Goals:** CI dos testes completos do Hub (com Postgres, Keycloak e OpenFGA), que é outra mudança; publicar as imagens do gateway e do admin; deploy dos sistemas, que segue com cada time.

## Decisions

### GHCR com GITHUB_TOKEN

O workflow `tools.yml` roda em envios ao `main` que tocam as ferramentas e em tags `v*`. Testa `internal/devhub`, `internal/conformance`, `internal/authzapi` e `internal/hubmenu` (que não precisam de serviços), constrói com Buildx e publica `ghcr.io/alanyoshida/hub-dev-gateway` e `hub-conformance` com as etiquetas `main`, `sha-<curto>` e, nas tags, a versão. Usa o `GITHUB_TOKEN` com `packages: write`, sem segredo extra. A etiqueta `org.opencontainers.image.source` liga os pacotes ao repositório. A visibilidade de um pacote novo no GHCR começa privada e só muda pela interface do GitHub; isso é um passo manual, feito uma vez por pacote.

### Compilação cruzada em vez de emulação

Os estágios de Go e de Node rodam na plataforma de quem constrói (`--platform=$BUILDPLATFORM`) e o Go compila para `TARGETOS/TARGETARCH`. Assim a imagem arm64 sai sem emular a compilação, e o mesmo `Dockerfile` continua servindo o `kind-up` e o `kind-example`.

### Template: binário no PATH, senão imagem

O `Makefile` e o `pipeline.sh` do template procuram `hub-dev-gateway` e `hub-conformance` no `PATH`; sem eles, rodam as imagens publicadas com `--network host` e a pasta `hub/` montada. A versão das imagens é uma variável (`HUB_TOOLS_VERSION`, padrão `main`). O `pipeline.sh` do exemplo continua idêntico ao do template, porque o teste que compara os dois já existe.

### Publicação do template por script

`scripts/publish-template.sh` clona `alanyoshida/hub-system-template`, troca o conteúdo pelo de `templates/hub-system`, faz um commit com o commit do Hub de origem e envia. Na primeira vez cria o repositório e o marca como template. Alternativa considerada: um workflow que publica sozinho. Exigiria um token com escrita em outro repositório guardado como segredo; o script manual basta enquanto o template muda pouco.

### Piloto com agente isolado

O piloto clona o template publicado numa pasta fora do Hub e um agente recebe só essa pasta e o pedido do sistema (Agenda Clínica), com a orientação de não ler o código do Hub e de usar uma stack que não seja Go, para provar a independência de linguagem. A verificação é a conformidade, a implantação no kind (registro pelo pipeline, aprovação, roles e credencial) e o uso no navegador com o menu. Cada lacuna que o agente encontrar no contrato vira correção no template.

## Risks / Trade-offs

- [Pacotes publicados como privados] → Passo manual de mudar a visibilidade, documentado; o `go install` funciona de qualquer forma.
- [`--network host` no Mac] → Funciona no Docker Desktop recente; o README do template indica o `go install` como alternativa.
- [O template publicado ficar para trás do Hub] → O script registra o commit de origem e o `make example-test` continua testando o template dentro do Hub.
