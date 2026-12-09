---
version: 1
slug: "site"
primary_target: "site"
related_targets: []
---

# Superfície: site de apresentação e documentação (GitHub Pages)

Modo: Persuade na página inicial (pt e en); Read nas páginas de documentação (só pt). Astro Starlight, publicado no GitHub Pages.

Público e ação: times de plataforma e de sistemas (e quem decide adotar o Hub) entendem que os sistemas não implementam login nem cadastro de permissões e começam um sistema pelo template. Ação principal: "Começar com o template"; secundária: ler a documentação. Prova: telas reais do portal com dados de demonstração rotulados, o modelo de permissões como código, a suíte de conformidade passando e o desenho da arquitetura.

Restrições: herda o mundo do DESIGN.md (livro de protocolo); sem números, clientes ou depoimentos inventados; WCAG 2.2 AA; README e página inicial em português e inglês.

## Direction contract

THESIS: O contrato é o produto: o topo mostra o modelo de permissões e a conformidade passando ao lado da tela do portal que resulta deles. Recusa o hero centralizado com fileira de cards de recursos.

OWN-WORLD: Papel ofício, carbono e fios do DESIGN.md; azul de caneta só em links e botões; carimbos violeta, vermelho e cinza só para estado. Código em painéis de papel alto com monoespaçada tabular; telas do portal como folhas com fio forte, sem sombra.

STORY: O visitante lê que o sistema dele não precisa de login, vê o arquivo do modelo virar roles e permissões na tela, segue o protocolo de um sistema do registro ao menu, entende a arquitetura numerada e sai com os comandos para começar.

FIRST VIEWPORT: Título "Seu sistema não implementa login." com a frase do Hub; à esquerda, painel de código com model.fga e o resultado de make conformance; à direita, a tela de acesso do portal com as mesmas permissões, carimbo APROVADO; ações Começar com o template e Documentação.

FORM: Livro de protocolo aplicado a uma página de produto: etapas numeradas 0001 a 0005 como registros, cada uma com a tela real. seed:f8b0930e15f2101be656d43cde61b299. Assinatura: carimbo que pressiona a tela do topo ao carregar (420ms, respeitando movimento reduzido).

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
