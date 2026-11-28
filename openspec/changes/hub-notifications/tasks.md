# Tasks

## 1. Modelo e entrega

- [ ] 1.1 Criar a migração `00012` com `notifications` e `notification_reads` (índices por data e por leitor), e verificar que aplica e reverte
- [ ] 1.2 Criar `internal/notify` com o modelo, a validação (tamanhos, link do Hub e de sistema, público, até 100 pessoas) e o `Store` no Postgres (gravar com `pg_notify`, listar visíveis por `Viewer`, contar não lidas, marcar uma e todas), e verificar com testes de validação e de cada regra de visibilidade
- [ ] 1.3 Implementar o `Store` em memória com as mesmas regras, e verificar rodando os mesmos testes de visibilidade nas duas implementações
- [ ] 1.4 Implementar o distribuidor com `LISTEN` (reconexão com espera crescente, estado reenviado ao voltar) e verificar com teste de dois processos: gravar por um e receber o aviso pelo outro

## 2. APIs

- [ ] 2.1 Expor no admin a lista, a leitura e a leitura de todas, com o `Viewer` da pessoa (grupos do token e `visibleSystems`), e verificar com testes de admin para todos, para grupo, de sistema com e sem acesso, e leitura refletida na contagem
- [ ] 2.2 Expor o fluxo `GET /api/notifications/stream` (evento `estado` ao abrir, após notificação visível e após leitura da pessoa; comentário a cada 25s; fim após 10 min; `X-Accel-Buffering: no`) e verificar com testes do fluxo direto e através do gateway
- [ ] 2.3 Expor o envio e a lista de enviadas para admins, com auditoria `enviar_notificacao` na mesma transação, e verificar com testes de 403, 400 por campo e conteúdo da auditoria
- [ ] 2.4 Expor `POST /_hub/notifications` no endereço interno do gateway com a credencial de execução, e verificar com testes de 401, 409, 400 (link fora da rota, pessoas demais), visibilidade só para quem tem acesso e ausência de auditoria
- [ ] 2.5 Documentar em `docs/notifications.md` o envio por sistema, o que a pessoa vê e o tempo real, com exemplos que um teste executa

## 3. Menu

- [ ] 3.1 Mostrar o contador no ícone a partir do fluxo, com o nome acessível incluindo a quantidade, e verificar no navegador com notificações chegando
- [ ] 3.2 Acrescentar ao painel a seção de notificações (recentes, nova destacada, marcar todas, seguir link marca como lida), e verificar no navegador
- [ ] 3.3 Mostrar a urgente não lida como cartão junto ao ícone, anunciado sem tirar o foco, com "Entendi", e verificar no navegador, inclusive a urgente que chegou antes da página abrir
- [ ] 3.4 Aplicar o `DESIGN.md` (carimbo Urgente, contador, estados) e rodar o detector de design sem achados

## 4. Telas do Hub

- [ ] 4.1 Acrescentar à barra superior o item Notificações com o contador ao vivo e a página `/notificacoes`, e verificar com `npm run build` e no navegador
- [ ] 4.2 Mostrar a faixa de urgente no topo das telas do Hub com "Entendi", e verificar no navegador
- [ ] 4.3 Criar a tela `/admin/notificacoes` (enviar para todos ou grupos, link, urgente; lista das enviadas), registrar o rótulo da ação na auditoria, e verificar no navegador enviando uma notificação

## 5. Kit e exemplo

- [ ] 5.1 Ligar o `Store` em memória ao emulador (envio no endereço da API de autorização, APIs da pessoa e fluxo no público), e verificar com testes do emulador
- [ ] 5.2 Fazer o cadastro-pets avisar quem cadastra um pet, e verificar com os testes do exemplo contra o núcleo local
- [ ] 5.3 Acrescentar ao `AGENTS.md` do template o envio de notificações e verificar com `make example-test`

## 6. Integração

- [ ] 6.1 Conferir no cluster kind: e2e com admin enviando urgente para um grupo, sistema enviando pela API interna, a pessoa vendo as duas e o fluxo entregando o estado; `scripts/kind-check.sh` passa
- [ ] 6.2 Rodar `make test`, `make e2e`, `make example-test` e `npm run build` e verificar que passam

## Workflow follow-up

- Arquivar a mudança e sincronizar as specs.
