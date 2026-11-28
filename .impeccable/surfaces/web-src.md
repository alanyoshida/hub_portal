---
version: 1
slug: "web-src"
primary_target: "web/src"
related_targets: []
---

# Superfície: aplicação web do Hub

Modo: Operate. Telas: início (cards dos sistemas), Sistemas (admin), Chaves de registro, Auditoria, edição de apresentação.

Público e tarefa: funcionários internos no desktop encontram e abrem o sistema certo; admins aprovam ou recusam sistemas, emitem e revogam chaves e consultam a auditoria; donos editam nome, descrição e imagem dos próprios sistemas.

Restrições: português do Brasil, WCAG 2.2 AA, sem biblioteca de componentes, controles nativos da web.

## Direction contract

THESIS: Todo sistema entra no Hub como um pedido protocolado e o estado dele é um carimbo que todo mundo sabe ler. Recusa o painel cinza com barra lateral e etiquetas arredondadas.

OWN-WORLD: Papel ofício frio (#F2F3EF), texto carbono (#1D1F24), fios cinza; tinta de carimbo violeta (#5B3FA0) para pendente e aprovado, vermelho de carimbo (#B3261E) para recusado, cinza para desativado; azul de caneta (#1F3FA6) só para ações e foco. Sans do sistema para a interface, monoespaçada tabular para todo código. Cantos quase retos, sem sombras.

STORY: A pessoa entra e vê os sistemas dela; o admin lê o livro de protocolo, vê o carimbo de cada pedido e decide; toda decisão deixa registro na auditoria.

FIRST VIEWPORT: Barra superior com Hub, navegação (Início, Sistemas, Chaves de registro, Auditoria para admins) e a pessoa com Sair, sobre um fio carbono de 2px. Na tela de Sistemas: título, abas por estado com contagem, tabela de protocolo com número, sistema, rota, endereço, carimbo de estado e ações Aprovar e Recusar alinhadas à direita.

FORM: Livro de protocolo (1º de 7 na minha lista era Crachá e portaria; esta é a 3ª). seed:8b7f8ba0a325f7b8. Assinatura: estado como carimbo de borracha inclinado, que é impresso com um movimento curto de pressão quando o admin decide. Raises: escala fixa de estados; módulo de 8px e refluxo em células inteiras; cor em quarentena; cards empacotados com imagem primeiro; monoespaçada tabular única.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
