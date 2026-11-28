# Tasks

## 1. Injeção

- [x] 1.1 Criar `internal/hubmenu` com o injetor em streaming (após `<head>`, nunca `<header>`; senão antes de `</body>`; senão no fim; tags partidas entre pedaços; maiúsculas) e a descompressão gzip, e verificar com testes de cada caso e de pedaços de 1 byte
- [x] 1.2 Implementar `Rewrite` (condições do pedido e da resposta, `Content-Length` removido, `ETag` fraco, outras codificações intactas) e verificar com testes de navegação, `fetch`, `iframe`, `HEAD`, JSON, `HX-Request` e brotli
- [x] 1.3 Servir `/_hub/menu.js` embutido, com `ETag` e `Cache-Control: no-cache`, e verificar com teste de 200 e 304

## 2. Gateway

- [ ] 2.1 Ligar `Rewrite` ao proxy de sistemas, pedir gzip ao sistema nas navegações e servir `/_hub/menu.js`, e verificar com testes de integração: página com o script, API e fragmento sem, página do Hub sem, sistema com gzip e página em streaming chegando antes do fim
- [ ] 2.2 Registrar no log, uma vez por sistema, as páginas sem menu por codificação não suportada, e verificar com teste
- [ ] 2.3 Documentar o menu para os times em `docs/hub-menu.md` (quando aparece, o que exige da página, CSP) e verificar que o README e `docs/authz-api.md` apontam para ele

## 3. Menu

- [ ] 3.1 Escrever `menu.js`: montagem única em Shadow DOM fechado anexado a `documentElement`, estilos por `adoptedStyleSheets`, `MutationObserver` que recoloca o elemento, e verificar no navegador com uma página de CSS agressivo e uma de página única
- [ ] 3.2 Implementar o ícone (arrastar com limiar, posição por pessoa relativa ao canto, sempre visível ao redimensionar, "Mudar de canto") e verificar no navegador arrastando, recarregando e trocando de sistema
- [ ] 3.3 Implementar o painel (pessoa, Hub, sistemas com o atual indicado, sair; fechar por ícone, Esc e clique fora; falha dos dados com Hub e sair) e verificar no navegador, inclusive com `/api/launcher` falhando
- [ ] 3.4 Garantir o uso pelo teclado (nomes acessíveis, foco ao abrir e ao fechar) e verificar no navegador só com teclado
- [ ] 3.5 Aplicar o `DESIGN.md` ao menu (papel, tinta, carimbo, fio no lugar de sombra, movimento reduzido) e verificar com capturas em janela larga e estreita

## 4. Kit do contrato

- [ ] 4.1 Fazer o emulador injetar o menu, servir `/_hub/menu.js`, `/api/me`, `/api/launcher` e a saída, e verificar com testes do emulador
- [ ] 4.2 Adicionar à conformidade a verificação "permite o menu do Hub" (CSP com `'self'` em `script-src` e `connect-src`, ou `default-src`), e verificar com testes de CSP ausente, `'self'`, `*` e sem `'self'`
- [ ] 4.3 Acrescentar ao `AGENTS.md` do template as regras do menu, e verificar com o teste que confere as verificações citadas e com `make example-test`

## 5. Integração

- [ ] 5.1 Conferir o menu no cluster kind: e2e verifica o script na página do cadastro-pets e `/_hub/menu.js` servido, e `scripts/kind-check.sh` passa
- [ ] 5.2 Rodar `make test`, `make e2e`, `make example-test` e `npm run build` e verificar que passam

## Workflow follow-up

- Arquivar a mudança e sincronizar as specs.
- Propor a etapa 5 (notificações).
