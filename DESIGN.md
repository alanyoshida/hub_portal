---
name: Hub
description: Porta de entrada única para os sistemas internos, desenhada como um livro de protocolo com carimbos de estado.
colors:
  paper: "#f2f3ef"
  paper-raised: "#fbfbf9"
  paper-sunk: "#e7e9e3"
  ink: "#1d1f24"
  ink-2: "#474b54"
  ink-3: "#62666f"
  rule: "#d3d6cf"
  rule-strong: "#8f939b"
  stamp: "#5b3fa0"
  stamp-red: "#b3261e"
  stamp-grey: "#62666f"
  pen: "#1f3fa6"
  pen-strong: "#172f80"
  pen-tint: "#e4e8f6"
  red-tint: "#f6e3e1"
typography:
  wordmark:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "22px"
    fontWeight: 800
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "32px"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.02em"
  title:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "19px"
    fontWeight: 700
    letterSpacing: "-0.01em"
  card-title:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "17px"
    fontWeight: 700
    lineHeight: 1.3
  body:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "14px"
    fontWeight: 600
  small:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "13px"
    fontWeight: 400
  column-head:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "12px"
    fontWeight: 700
    letterSpacing: "0.08em"
  stamp:
    fontFamily: "system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif"
    fontSize: "12px"
    fontWeight: 800
    letterSpacing: "0.14em"
  mono:
    fontFamily: "ui-monospace, SF Mono, Cascadia Mono, JetBrains Mono, Liberation Mono, Menlo, monospace"
    fontSize: "0.93em"
    fontFeature: "tnum"
rounded:
  sm: "2px"
  stamp: "3px"
spacing:
  u-half: "4px"
  u: "8px"
  u2: "16px"
  u3: "24px"
  u4: "32px"
  u5: "40px"
  u6: "48px"
  u8: "64px"
components:
  button-primary:
    backgroundColor: "{colors.pen}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
    padding: "0 16px"
    height: "36px"
  button-primary-hover:
    backgroundColor: "{colors.pen-strong}"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.pen}"
    rounded: "{rounded.sm}"
    padding: "0 16px"
    height: "36px"
  button-ghost-hover:
    backgroundColor: "{colors.pen-tint}"
    textColor: "{colors.pen-strong}"
  button-quiet:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "0 16px"
    height: "36px"
  button-quiet-hover:
    backgroundColor: "{colors.paper-sunk}"
  button-danger:
    backgroundColor: "{colors.stamp-red}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
    padding: "0 16px"
    height: "36px"
  button-small:
    padding: "0 12px"
    height: "30px"
  input:
    backgroundColor: "{colors.paper-raised}"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "0 10px"
    height: "38px"
  stamp-pending:
    textColor: "{colors.stamp}"
    typography: "{typography.stamp}"
    rounded: "{rounded.stamp}"
    padding: "3px 10px 2px"
  stamp-approved:
    textColor: "{colors.stamp}"
    typography: "{typography.stamp}"
    rounded: "{rounded.stamp}"
    padding: "3px 10px 2px"
  stamp-refused:
    textColor: "{colors.stamp-red}"
    typography: "{typography.stamp}"
    rounded: "{rounded.stamp}"
    padding: "3px 10px 2px"
  stamp-disabled:
    textColor: "{colors.stamp-grey}"
    typography: "{typography.stamp}"
    rounded: "{rounded.stamp}"
    padding: "3px 10px 2px"
  nav-link:
    textColor: "{colors.ink}"
    height: "64px"
  nav-link-active:
    textColor: "{colors.pen}"
  tab:
    textColor: "{colors.ink-2}"
    padding: "10px 16px"
  tab-selected:
    textColor: "{colors.ink}"
  slip:
    backgroundColor: "{colors.paper}"
    padding: "16px"
  slip-hover:
    backgroundColor: "{colors.paper-raised}"
  receipt:
    backgroundColor: "{colors.paper-raised}"
    rounded: "{rounded.stamp}"
    padding: "24px"
  inline-panel:
    backgroundColor: "{colors.paper-raised}"
    rounded: "{rounded.sm}"
    padding: "16px"
  notice:
    backgroundColor: "{colors.paper-raised}"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "12px 16px"
  notice-error:
    backgroundColor: "{colors.red-tint}"
    textColor: "#7d1a14"
  role-card:
    backgroundColor: "{colors.paper}"
    padding: "16px"
  hub-page:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    padding: "40px 48px"
---

# Design System: Hub

## Overview

**Creative North Star: "O Livro de Protocolo"**

O Hub é lido como um livro de protocolo de repartição: papel ofício frio, texto em carbono, fios finos separando os registros e, ao lado de cada pedido, um carimbo de borracha que diz em que pé ele está. Todo sistema entra como um pedido numerado (0001, 0002…), e o estado dele não é uma etiqueta colorida: é uma impressão de tinta, levemente torta, com fio duplo, que qualquer pessoa reconhece de longe. A decisão do admin é o gesto de carimbar, e a interface mostra esse gesto com um movimento curto de pressão.

A densidade é de ferramenta de operação, não de vitrine. A tela de Sistemas é uma tabela de protocolo de largura total, com número, sistema, rota, endereço, carimbo e ações alinhadas à direita; a tela inicial empacota os sistemas como fichas de papel encostadas umas nas outras, imagem primeiro. Tudo é plano, quase sem cantos arredondados e sem sombras: a profundidade vem do tom do papel (fundo, papel mais claro para o que se preenche, papel mais escuro para o que está rebaixado) e da espessura dos fios.

A cor fica de quarentena. Há uma única cor de ação, o azul de caneta, e uma família de tintas de carimbo (violeta, vermelho, cinza) que só falam de estado e de decisão. O resto é papel, carbono e cinzas. Recusa explicitamente o painel cinza com barra lateral e as etiquetas arredondadas de status.

**Key Characteristics:**
- Papel ofício frio como fundo, carbono como texto, fios cinza como estrutura.
- Estado como carimbo de borracha inclinado (-4deg), fio duplo, caixa alta espaçada.
- Uma só cor de ação (azul de caneta); tinta de carimbo nunca vira botão.
- Sans do sistema para a interface; monoespaçada tabular só para dado de máquina.
- Plano: nenhuma sombra, cantos de 2px, fichas sem canto.
- Módulo de 8px; tabelas refluem em blocos empilhados abaixo de 900px.

## Colors

Paleta de repartição: papel e carbono quase neutros, uma caneta azul para agir e três tintas de carimbo para dizer o estado.

### Primary
- **Azul de Caneta** (pen): a única cor de ação. Preenche o botão primário, contorna e colore os botões fantasma, colore links, o item atual da navegação (texto e sublinhado de 3px), o anel de foco de 2px, o cursor de texto, o `accent-color` dos controles nativos e o botão de escolher arquivo.
- **Azul de Caneta Carregado** (pen-strong): estado de hover do botão primário, do fantasma e dos links. Nunca aparece em repouso.
- **Véu de Caneta** (pen-tint): fundo de hover dos botões fantasma e do botão de arquivo. Só existe sob o cursor.

### Secondary
- **Tinta Violeta de Carimbo** (stamp): a tinta dos carimbos Pendente e Aprovado, o fio duplo do recibo da chave de registro e o fio do aviso que confirma uma decisão. É a cor dos registros, não das ações.
- **Vermelho de Carimbo** (stamp-red): carimbo Recusado, texto de erro dos campos, borda de campo inválido, borda do aviso de erro e o botão de confirmação destrutiva (Recusar, Revogar, Desativar no passo de confirmar).
- **Véu Vermelho** (red-tint): fundo do aviso de erro, nada mais.
- **Tinta Cinza de Carimbo** (stamp-grey): carimbo Desativado e Revogada. Tem o mesmo valor do Grafite Claro, mas é um papel separado: quando o cinza fala de estado, usa este nome.

### Neutral
- **Papel Ofício** (paper): fundo da página, da barra superior e das fichas da tela inicial.
- **Papel Alto** (paper-raised): o que se preenche ou se lê em destaque: campos, painéis em linha, avisos, recibo da chave e o hover das fichas.
- **Papel Rebaixado** (paper-sunk): poço da imagem do card (fundo do monograma) e hover dos botões discretos.
- **Carbono** (ink): texto principal, marca "Hub", fio de 2px sob a barra superior, fio de 1px sob o cabeçalho da tabela e sobre a ficha de fatos, sublinhado da aba selecionada.
- **Grafite** (ink-2): texto de apoio, descrições de página, cabeçalhos de coluna, rótulos de abas não selecionadas, borda de campo em hover.
- **Grafite Claro** (ink-3): texto terciário (dicas, metadados, contagem nas abas, rota na ficha, placeholder, valor antigo riscado na auditoria).
- **Fio** (rule): divisórias entre linhas de tabela, base das abas, filtros, poço da imagem.
- **Fio Forte** (rule-strong): bordas de campos, botões discretos, painéis, avisos e o contorno compartilhado das fichas.

### Named Rules
**A Regra da Tinta de Carimbo.** Violeta, vermelho de carimbo e cinza de carimbo só dizem estado ou registram uma decisão. A tinta violeta nunca preenche um botão, nunca colore um link e nunca marca foco.

**A Regra da Caneta.** Azul de caneta só aparece no que se pode acionar: botões, links, navegação atual e foco. Se não é clicável nem está focado, não é azul.

**A Regra do Vermelho na Confirmação.** O verbo destrutivo é discreto (contorno cinza) na linha da tabela e só fica vermelho cheio no passo de confirmação, dentro do painel em linha.

**A Regra do Acento Único.** Não existe segundo acento. Cores de imagem dos sistemas ficam dentro do poço da ficha; nenhuma cor nova entra no cromo da interface.

## Typography

**Fonte da interface:** sans do sistema (`system-ui`, com -apple-system, Segoe UI, Roboto, Noto Sans e Liberation Sans de reserva)
**Fonte de dados:** monoespaçada do sistema (`ui-monospace`, com SF Mono, Cascadia Mono, JetBrains Mono, Liberation Mono e Menlo de reserva), sempre com algarismos tabulares

**Character:** A sans do sistema é o papel timbrado sem enfeite; a hierarquia vem de tamanho e peso, não de uma fonte de display. A monoespaçada é a máquina de escrever do protocolo: aparece onde o texto é dado que uma pessoa pode copiar ou comparar.

### Hierarchy
- **Wordmark** (800, 22px, -0.02em): a palavra "Hub" na barra superior. Único uso.
- **Headline** (700, 32px, 1.15, -0.02em): título de página (Sistemas, Chaves de registro, Auditoria, "Olá, Ana").
- **Title** (700, 19px): títulos de seção, do estado vazio e do recibo.
- **Card title** (700, 17px, 1.3): nome do sistema na ficha da tela inicial. Na tabela, o nome do sistema usa 16px em negrito.
- **Body** (400, 15px, 1.5): texto corrido, células da tabela, botões (que sobem para 600). Descrições de página limitadas a 70ch.
- **Label** (600, 14px): rótulos de campo e botões pequenos.
- **Small** (400, 13px): dicas, erros de campo (600), metadados sob o nome do sistema, tipo de autor na auditoria.
- **Column head** (700, 12px, 0.08em, caixa alta): cabeçalhos de coluna, termos da ficha de fatos e rótulos de célula na tabela refluída do celular.
- **Stamp** (800, 12px, 0.14em, caixa alta): texto dos carimbos. Só no carimbo.
- **Mono** (0.93em do contexto, tabular): números de protocolo, rotas, endereços internos, datas e horas, grupo dono na ficha de fatos, valor da chave de registro.

### Named Rules
**A Regra da Monoespaçada.** Monoespaçada só para código, rotas, endereços, números e datas. Nome de sistema, nome de pessoa e qualquer frase ficam na sans.

**A Regra da Caixa Alta Funcional.** Caixa alta espaçada existe em três lugares: carimbo, cabeçalho de coluna e termo de ficha de fatos. Nunca como sobretítulo acima de um título.

## Layout

O espaço é um módulo de 8px (`--u`). Os passos usados são 4, 8, 16, 24, 32, 40, 48 e 64px; os valores de 10px e 12px dentro de campos, avisos e cabeçalhos de tabela são ajustes ópticos internos dos controles, e os 25px que alinham botões ao campo vizinho são calculados (linha do rótulo mais o espaço do campo), não passos da escala.

- **Moldura:** barra superior de 64px com a marca, a navegação e a pessoa com Sair à direita, apoiada sobre um fio carbono de 2px. Margem lateral da página de 48px. O conteúdo tem até 1440px de largura, com 40px acima e 64px abaixo.
- **Cabeçalho de página:** título e descrição à esquerda, ação opcional alinhada à base, à direita; 24px até o conteúdo.
- **Tabela de protocolo:** largura total, células com 16px de respiro, ações alinhadas à direita com botões pequenos de largura mínima de 96px. O painel de decisão abre como uma linha logo abaixo do registro, sem modal.
- **Fichas da tela inicial:** grade `auto-fill` com colunas de no mínimo 264px, fichas encostadas que dividem um único fio entre vizinhas. Imagem em proporção 16:10 em cima, texto embaixo.
- **Formulários:** coluna de até 640px; o formulário de emitir chave e o recibo vão até 820px. Textos explicativos limitados a 60–70ch.
- **Abaixo de 900px:** a margem lateral cai para 16px; a barra superior quebra e a navegação desce para uma linha própria com alvos de 44px; as abas quebram em linhas; a tabela deixa de ser tabela e cada registro vira um bloco empilhado, com o nome da coluna em caixa alta acima de cada valor e as ações à esquerda; o editor de imagem vira uma coluna; o carimbo do recibo sai do canto e entra no fluxo.

## Elevation & Depth

O sistema é plano. Não há `box-shadow` em lugar nenhum. A profundidade é tonal e por fio: o Papel Alto destaca o que se preenche ou se lê com atenção (campos, painéis, avisos, recibo), o Papel Rebaixado afunda o poço da imagem, e a força do fio marca a hierarquia (carbono de 2px sob a barra superior, carbono de 1px sob o cabeçalho da tabela, fio claro entre registros).

### Named Rules
**A Regra do Papel Sobre Papel.** Nada flutua. Uma superfície se distingue por tom de papel e por fio, nunca por sombra ou desfoque. A única exceção é o menu do Hub dentro dos sistemas, que precisa ficar sobre a página de outro sistema: mesmo ali, ele se separa pelo fio carbono de 2px, nunca por sombra.

## Shapes

Cantos quase retos: 2px em botões, campos, painéis e avisos. As fichas da tela inicial não têm canto arredondado, porque se encostam umas nas outras. O carimbo e o recibo usam 3px, o canto gasto de um carimbo de borracha. Bordas são sempre fios de 1px, com três exceções deliberadas: o fio duplo de 3px do carimbo e do recibo, o tracejado de 2px do carimbo Pendente e os fios de 2–3px que marcam lugar atual (barra superior, item de navegação, aba selecionada). A única forma inclinada do sistema é o carimbo, a -4deg.

## Components

### Buttons
Retangulares, firmes, sem enfeite: parecem botões de formulário de repartição.
- **Shape:** quase reto (2px), altura mínima de 36px, 16px de respiro lateral, texto em 600.
- **Primário:** fundo e borda em azul de caneta, texto branco. Uma ação principal por contexto (Emitir chave, Aprovar, Salvar, Filtrar).
- **Hover / Foco:** o fundo escurece para azul carregado em 120ms; foco é um anel de caneta de 2px afastado 2px. Desabilitado cai para 55% de opacidade.
- **Fantasma:** contorno e texto em azul de caneta sobre transparente; hover com véu azul. Para ações positivas secundárias (Editar, Reativar, Copiar).
- **Discreto:** contorno cinza forte, texto carbono; hover em papel rebaixado com borda carbono. Para Cancelar, Sair, Limpar, Trocar dono e para os verbos destrutivos na linha da tabela (Recusar, Revogar, Desativar).
- **Perigo:** vermelho de carimbo cheio, texto branco. Só no passo de confirmação de uma ação destrutiva.
- **Pequeno:** 30px de altura, 12px de respiro, 14px. Usado nas ações das linhas de tabela.

### Carimbo de estado (assinatura)
O estado de um sistema ou de uma chave é impresso, não etiquetado.
- **Forma:** caixa alta em 800, 12px, espaçamento 0.14em; fio duplo de 3px na cor da tinta, canto de 3px, inclinado -4deg, opacidade 0.9 para parecer tinta sobre papel.
- **Pendente:** tinta violeta com fio tracejado de 2px: um carimbo ainda não definitivo.
- **Aprovado:** tinta violeta, fio duplo.
- **Recusado:** vermelho de carimbo, fio duplo.
- **Desativado / Revogada:** cinza de carimbo, fio duplo.
- **Pressão:** quando o admin decide, o carimbo novo entra com uma animação de 420ms (curva `cubic-bezier(0.16, 1, 0.3, 1)`): surge maior, mais inclinado e desfocado, assenta um pouco abaixo do tamanho e volta ao normal. Com movimento reduzido, aparece sem animação.

### Navigation
Barra superior em papel ofício, sem fundo próprio. Itens em carbono, 600, com sublinhado de 3px transparente; hover muda o texto para azul de caneta; o item atual (`aria-current="page"`) fica azul com sublinhado azul de 3px encostado no fio carbono. No celular, a navegação desce para uma linha própria, quebra quando precisa e cada item tem 44px de altura.

### Tabs (abas por estado)
Filtros da tabela de Sistemas, com contagem em grafite claro e algarismos tabulares. Texto em grafite 600; a aba selecionada vira carbono com sublinhado carbono de 3px sobre o fio da base. São estado de leitura, por isso usam carbono e não azul de caneta.

### Tabela de protocolo
Cabeçalho em caixa alta de 12px sobre fio carbono de 1px; registros separados por fio claro. Número de protocolo em mono grafite, nome do sistema em 16px negrito com detalhe em 13px abaixo (data de registro, dono ou motivo da recusa), rota e endereço em mono, carimbo, e ações alinhadas à direita.

### Painel de decisão em linha
Abre sob o registro, dentro da própria tabela, em papel alto com fio forte e canto de 2px. Diz em uma frase o que vai mudar, traz o campo necessário (grupo dono, motivo da recusa) e os botões Cancelar e confirmar alinhados com o campo, não com a dica. O primeiro controle recebe foco ao abrir; erros aparecem em vermelho 600 dentro do painel.

### Inputs / Fields
- **Style:** papel alto, fio forte de 1px, canto de 2px, 38px de altura, 10px de respiro; área de texto com 88px de altura mínima e redimensionamento vertical.
- **Rótulo e dica:** rótulo em 14px 600 acima; dica em 13px grafite claro abaixo; o erro substitui a dica, em vermelho 600.
- **Hover / Focus:** hover escurece a borda para grafite; foco troca a borda por azul de caneta com anel de 2px colado. Cursor de texto em azul de caneta.
- **Error:** `aria-invalid` deixa a borda em vermelho de carimbo.
- **Arquivo:** o botão nativo de escolher arquivo é vestido como botão fantasma.

### Ficha de sistema (tela inicial)
Imagem 16:10 primeiro, em um poço de papel rebaixado; sem imagem, um monograma em 56px 800 carbono ocupa o poço. Embaixo, nome em 17px 700, descrição em duas linhas no máximo e a rota em mono 13px grafite claro. As fichas dividem um único fio forte com as vizinhas. Hover clareia a ficha para papel alto e sublinha o nome em azul de caneta (160ms); o foco fica por dentro da borda.

### Recibo da chave de registro
A chave aparece uma única vez, então é apresentada como um comprovante a guardar: papel alto, fio duplo violeta de 3px, canto de 3px, 24px de respiro e um carimbo no canto superior direito. O valor da chave fica em mono 14px numa caixa branca com fio forte, selecionável por inteiro, ao lado de um botão fantasma de copiar.

### Ficha de role (tela de acesso)
Cada role é uma ficha com fio forte e sem sombra: no cabeçalho, nome em 17px 700, descrição em grafite e as ações quietas Editar e Excluir; um fio fino separa o corpo em duas colunas divididas por outro fio fino. À esquerda, as permissões do modelo como caixas de seleção nativas em grade, com o nome em mono porque é código; o botão de salvar só aparece quando a seleção difere da gravada. À direita, os grupos concedidos em lista com fio fino entre itens, nome do grupo em mono e Retirar em botão quieto, seguidos do campo de concessão. Abaixo de 900px as colunas empilham. Excluir abre a confirmação em linha, com o botão vermelho só nesse passo.

### Página do Hub para recusa e indisponibilidade
Quando o gateway barra uma pessoa (403) ou o sistema não responde (502), a resposta é uma página do próprio Hub: topo com o nome Hub sobre o fio carbono de 2px, um carimbo vermelho ("Sem acesso" ou "Indisponível") inclinado como os demais, título de 32px dizendo o que aconteceu com o nome do sistema e uma frase dizendo o que fazer, até 70ch, e o link para voltar ao início. Chamadas que não são navegação recebem o mesmo status em JSON.

### Menu do Hub nos sistemas
O Hub entra na página de cada sistema como um selo pequeno e um painel, dentro de um Shadow DOM fechado. É a única superfície que flutua, porque fica sobre a página de outro sistema; a separação vem do fio carbono de 2px, sem sombra.
- **Ícone:** quadrado de 44px em papel alto, fio carbono de 2px, canto de 2px, a letra "H" no peso e tamanho da marca (800, 22px). Hover em papel rebaixado; aberto, papel rebaixado com sublinhado carbono de 3px na base, como o lugar atual da navegação. Arrastável; o cursor vira mão.
- **Painel:** 304px de largura, papel ofício, fio carbono de 2px, abre ao lado do ícone, para o lado com mais espaço. Cabeçalho com "Hub" na fonte da marca e o nome da pessoa em grafite 13px sobre fio carbono de 2px, como a barra superior; fechar com um X desenhado.
- **Sistemas:** cabeçalho de coluna "Seus sistemas"; cada sistema é um link de 44px de altura com o nome em 600 e a rota em mono 13px grafite claro abaixo. O sistema atual fica em azul de caneta, como a navegação atual, com "você está aqui" ao lado da rota.
- **Ações:** "Tela inicial do Hub" como link sublinhado; "Mudar de canto" e "Sair do Hub" como botões discretos pequenos.
- **Contador:** quadrado carbono de 22px com o número em papel, 800 tabular, preso ao canto superior direito do ícone por um fio de papel; some quando não há não lidas, e o nome acessível do ícone diz a quantidade.
- **Notificações no painel:** primeira seção, com "Marcar todas como lidas" como link; cada notificação tem o título (700 quando não lida), até duas linhas do texto em grafite 13px e a linha de dados com "Urgente" em vermelho de carimbo, "Nova" em carbono, remetente e momento relativo.
- **Urgente:** cartão em papel alto com fio carbono de 2px junto ao ícone, com o carimbo "Urgente" (vermelho, fio duplo, -4deg), título 17px 700, texto, remetente, o botão primário pequeno "Entendi" e o link "Abrir". Entra com a pressão do carimbo (420ms) e não tira o foco; fica numa região de alerta para leitores de tela.
- **Movimento:** o painel aparece em 160ms, subindo ou descendo 6px na direção do ícone; sem movimento com movimento reduzido.

### Notificações nas telas do Hub
- **Barra superior:** "Notificações" fica junto da pessoa, com o mesmo contador carbono do menu dos sistemas; o item atual segue a regra da navegação (azul com sublinhado de 3px).
- **Faixa de urgente:** no topo do conteúdo de qualquer tela, papel alto com fio carbono de 2px, o carimbo "Urgente" em vermelho, título de 19px, texto, remetente e momento, e as ações "Entendi" (primário pequeno) e "Abrir" (fantasma pequeno). Fica numa região de alerta e some ao confirmar.
- **Página de notificações:** lista sob um fio carbono, com fio claro entre os itens; título em 700 quando não lida, texto em grafite, linha de dados com "Urgente" em vermelho de carimbo, "Nova" em carbono, remetente e data em mono. Ações à direita: "Abrir" (fantasma) e "Marcar como lida" (discreto).
- **Envio pelo admin:** formulário de até 640px com título, texto, link, público em botões de opção e "Urgente" como caixa de seleção com a consequência escrita ao lado; abaixo, a tabela das enviadas com quantas pessoas leram.

### Avisos e estados vazios
Aviso padrão em papel alto com fio forte; o aviso de confirmação usa fio violeta (registra uma decisão); o aviso de erro usa véu vermelho, fio vermelho e texto vermelho escuro, e recebe foco ao aparecer. O estado vazio é texto puro: título de 19px e uma frase em grafite, até 60ch, com 48px de respiro vertical.

## Do's and Don'ts

### Do:
- **Do** mostrar todo estado de sistema ou chave com o carimbo: tinta violeta para Pendente (tracejado) e Aprovado, vermelho para Recusado, cinza para Desativado e Revogada, sempre a -4deg com fio duplo.
- **Do** tocar a animação de pressão só no carimbo que acabou de mudar por decisão do admin, e respeitar movimento reduzido.
- **Do** usar azul de caneta para tudo que se aciona (botões, links, navegação atual, foco) e para mais nada.
- **Do** deixar o verbo destrutivo discreto na linha e só pintá-lo de vermelho no passo de confirmação.
- **Do** usar a monoespaçada tabular para protocolo, rota, endereço interno, datas e horas e valores de chave.
- **Do** construir profundidade com tom de papel e força de fio, em passos do módulo de 8px.
- **Do** refluir tabelas em blocos empilhados com rótulos em caixa alta abaixo de 900px, mantendo alvos de 44px na navegação.

### Don't:
- **Don't** usar tinta violeta, vermelho de carimbo ou cinza de carimbo como cor de destaque, de botão comum ou de link.
- **Don't** introduzir um segundo acento além do azul de caneta.
- **Don't** usar sombra, desfoque de fundo ou superfícies flutuantes; o sistema é papel sobre papel. O menu do Hub dentro dos sistemas é a única superfície flutuante, e também sem sombra.
- **Don't** usar cantos arredondados maiores que 3px, etiquetas em pílula ou chips coloridos para estado.
- **Don't** colocar nome de sistema, nome de pessoa ou frases em monoespaçada.
- **Don't** inclinar nada além do carimbo, nem mudar o ângulo de -4deg.
- **Don't** usar caixa alta espaçada como sobretítulo acima de um título.
