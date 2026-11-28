# Tasks

## 1. Modelo com regras por registro

- [ ] 1.1 Ampliar `Compile` para aceitar tipos próprios (nomes válidos, nada de `user`/`group`/`role`/`system`, tipos diretos `user`, `group#member` e tipos do módulo, sem condições, curingas, `role` nem `system`), mantendo `system` só com `[role#assignee]`, e verificar com testes de aceitação do modelo da clínica e de cada recusa com a relação indicada
- [ ] 1.2 Garantir que as permissões gerais continuam sendo só as relações de `system` (publicação, retirada de permissões, consulta) e verificar com teste de publicação de um modelo com tipos próprios
- [ ] 1.3 Restringir a reconstrução do espelho às tuplas de objetos `role` e `system`, e verificar com teste que uma tupla `pet`/`clinic` sobrevive à reconstrução enquanto tuplas estranhas de `role` são apagadas
- [ ] 1.4 Documentar regras por registro em `docs/permission-model.md` (tipos próprios, o que é recusado, limpeza de dados de tipos removidos) e verificar com o teste de exemplos do documento

## 2. Credenciais de execução

- [ ] 2.1 Criar a migração `00011` com `runtime_credentials` e `system_groups`, e verificar que aplica e reverte
- [ ] 2.2 Implementar emissão, listagem e revogação no admin (`/api/systems/{id}/credentials`), só para admins e o grupo dono, valor `hubrt_` mostrado uma vez e guardado como hash, auditoria `emitir_credencial` e `revogar_credencial` sem o valor, e verificar com testes de dono, admin, 403 e conteúdo da auditoria
- [ ] 2.3 Adicionar à página do sistema a seção de credenciais de execução (lista, emitir com o valor mostrado uma vez, revogar com confirmação), no padrão do design system, e verificar com `npm run build` e conferência visual no navegador

## 3. API de autorização no gateway

- [ ] 3.1 Adicionar o listener interno (`HUB_GATEWAY_INTERNAL_ADDR`, padrão `:18002`) com testes de configuração e o README atualizado
- [ ] 3.2 Criar o handler da API (check, list-objects, write) como pacote reutilizável, com objetos e sujeitos estruturados, escape de ids, limites de itens, recusa de `user`/`group`/`role`/`system` (400), e verificar com testes unitários de validação
- [ ] 3.3 Ligar checagem e listagem ao token (`X-Hub-Identity`, audiência = rota, 401 para token ausente, expirado, adulterado ou do admin), com grupos como tuplas contextuais filtrados por `system_groups`, e verificar com testes de integração contra o OpenFGA local, incluindo clínica concedida a grupo
- [ ] 3.4 Ligar a gravação à credencial (consulta ao banco a cada chamada, 401 para ausente, desconhecida ou revogada), registrando os grupos sujeitos em `system_groups`, e verificar com testes de gravação, credencial revogada e isolamento entre dois sistemas (tipo do outro → 400)
- [ ] 3.5 Responder 409 para sistema pendente, desativado ou sem store, e verificar com testes
- [ ] 3.6 Implementar `fresh` como `HIGHER_CONSISTENCY`, ligar o cache de checagens do OpenFGA (TTL 5s) no compose e no kind, e verificar com teste que uma checagem `fresh` logo após uma gravação reflete a mudança
- [ ] 3.7 Garantir que gravações pela API não geram auditoria, e verificar com teste
- [ ] 3.8 Escrever `docs/authz-api.md` (rotas, formatos, erros, variáveis do contrato, uso durante a requisição) com exemplos que um teste executa contra o handler

## 4. Núcleo local, emulador e conformidade

- [ ] 4.1 Criar `internal/devhub` com chave efêmera e JWKS, emissão de token igual à do Hub, OpenFGA em memória embutido (v1.23.0), carga do modelo com o `Compile` do Hub e o handler da API do grupo 3, e verificar com testes que um token emitido valida no `identity.Verifier` e que checagens seguem o modelo carregado
- [ ] 4.2 Criar `cmd/hub-dev-gateway` (lê `hub-dev.yaml`, proxy sob `/<rota>/` repassando o caminho inteiro, troca de pessoa por cookie e página `/_hub/dev` ou cabeçalho, API em `:18402`, relações iniciais) e verificar com testes do proxy, da troca de pessoa sem reinício e da API
- [ ] 4.3 Criar `cmd/hub-conformance` (lê `conformance.yaml` e `hub-dev.yaml`, sobe JWKS e API, espera o sistema, roda as verificações de token ausente, audiência errada, expirado, outra chave, permissão exigida e prefixo da rota, com saída por verificação e código 1 em falha) e verificar com testes contra um sistema conforme e contra sistemas que falham cada verificação
- [ ] 4.4 Adicionar imagens e alvos do Makefile para os dois binários e verificar com `make build` e a execução de `--help` de cada um

## 5. Exemplo com regra por clínica

- [ ] 5.1 Trocar a configuração do cadastro-pets para `HUB_ROUTE`, `HUB_JWKS_URL`, `HUB_AUTHZ_URL` e `HUB_RUNTIME_CREDENTIAL`, e verificar com os testes do exemplo
- [ ] 5.2 Adicionar `clinic` e `pet` ao módulo com testes do modelo (`model.fga.yaml`), e verificar com `fga model test`
- [ ] 5.3 Implementar clínicas no exemplo (relações iniciais na partida, pet ligado à clínica na criação, editar e excluir só com `editor`, exclusão com `fresh`), e verificar com os testes do exemplo rodando contra o núcleo local
- [ ] 5.4 Adicionar `hub-dev.yaml` e `conformance.yaml` ao exemplo, e verificar que `hub-conformance` passa contra ele
- [ ] 5.5 Atualizar os manifests do exemplo (variáveis, Secret com a credencial, NetworkPolicy de saída para `hub-authz`) e o README, e verificar com `kubectl apply --dry-run=server` no cluster kind

## 6. Repositório template

- [ ] 6.1 Criar `templates/hub-system/` com `AGENTS.md`, arquivos do contrato, `hub-dev.yaml`, `conformance.yaml`, `pipeline.sh` e `Makefile`, e verificar com teste que o `AGENTS.md` cita cada verificação da conformidade
- [ ] 6.2 Criar `scripts/export-template.sh` e verificar que exporta para um diretório temporário com um repositório git inicializado
- [ ] 6.3 Verificar o template com o cadastro-pets: preencher os arquivos do template com os dados do exemplo, rodar o emulador e a conformidade por eles, num teste do `make example-test`

## 7. Integração no cluster

- [ ] 7.1 Implantar no kind o listener interno, o Service `hub-authz` e a NetworkPolicy, emitir a credencial do cadastro-pets pelo admin e verificar com `scripts/kind-check.sh` que carla edita pet da própria clínica, recebe recusa em pet de outra clínica e que uma credencial revogada passa a receber 401
- [ ] 7.2 Rodar `make test`, `make e2e` e `npm run build` e verificar que passam sem falhas

## Workflow follow-up

- Arquivar a mudança e sincronizar as specs depois da revisão.
- Propor a etapa 4 (menu do Hub injetado nos sistemas).
