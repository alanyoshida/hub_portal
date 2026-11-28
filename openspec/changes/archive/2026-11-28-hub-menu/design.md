# Design

## Context

Ver proposal.md para a motivação. O que molda a solução:

- O gateway já encaminha as rotas de sistema por um `httputil.ReverseProxy` (`internal/gateway/systems.go`, `newSystemProxy`), com `FlushInterval: -1` para streaming e WebSocket. As páginas do Hub (SPA do admin) passam por outro caminho, o `Forward`.
- Sistemas e Hub estão na mesma origem: o script do menu chama `/api/me` e `/api/launcher` (já existentes, servidos pelo admin através do gateway) com o cookie de sessão, sem CORS.
- `/api/launcher` devolve `{"systems": [{id, name, description, route, ...}]}` com os sistemas que a pessoa pode usar; `/api/me` devolve `subject`, `name`, `is_admin`, `is_owner`.
- A saída é um `POST /_hub/auth/logout` que redireciona para o Keycloak.
- O `DESIGN.md` do Hub ("Protocolo e carimbo") proíbe sombras e superfícies flutuantes nas telas do Hub. O menu é a exceção inevitável: ele vive por cima da página de outro sistema.
- O emulador local (`internal/devhub`) imita o gateway para quem desenvolve.

## Goals / Non-Goals

**Goals:**

- O menu aparece em toda página de sistema aberta pelo navegador, sem nenhum código no sistema, e nunca quebra a página.
- O mesmo código injeta e serve o menu no gateway e no emulador.

**Non-Goals:**

- Notificações e contador no ícone (etapa 5). O ícone já reserva o lugar do contador no desenho, mas não o mostra.
- Reescrever CSP dos sistemas. O contrato pede `'self'`, e a conformidade verifica.
- Codificações além de gzip (brotli, zstd): a página passa sem o menu.
- Isolar o Hub do JavaScript dos sistemas: eles já estão na mesma origem desde a etapa 2.

## Decisions

### Um pacote `internal/hubmenu` com o script, o servidor e o injetor

`hubmenu` embute `menu.js` (`go:embed`), serve-o em `/_hub/menu.js` com `ETag` pelo hash do conteúdo e `Cache-Control: no-cache` (revalida a cada carga, sem baixar de novo), e oferece `Rewrite(req, resp)`, que decide e aplica a injeção numa `*http.Response`. O gateway chama `Rewrite` no `ModifyResponse` do proxy de sistemas; o emulador, no do proxy dele. Alternativa considerada: injetar no próprio handler do gateway, com um `ResponseWriter` interceptador. O `ModifyResponse` já entrega cabeçalhos e corpo antes da cópia e mantém o streaming do proxy.

### Quando injetar

Pedido: `GET`; `Sec-Fetch-Dest: document` quando o navegador envia os cabeçalhos `Sec-Fetch-*`; sem eles, `Accept` com `text/html` e sem `HX-Request` nem `X-Requested-With`. Resposta: `Content-Type` `text/html` (qualquer status com corpo, para que páginas de erro do sistema também tragam o menu). Isso exclui `fetch` (`Sec-Fetch-Dest: empty`), `iframe`, `HEAD`, JSON e tudo que não é HTML. Só as rotas de sistema passam por ali; as páginas do Hub nunca.

### Injetar após `<head>`, em streaming

O injetor é um `io.Reader` sobre o corpo que procura, sem diferenciar maiúsculas, a primeira tag `<head>` (ou `<head ` com atributos, nunca `<header`), e insere `<script src="/_hub/menu.js" defer data-hub-menu></script>` logo após o `>`. Se antes aparecer `</body`, insere antes dela; se o corpo acabar sem nenhuma das duas, acrescenta no fim. Entre leituras, guarda só os poucos bytes que podem ser o começo de uma tag partida entre dois pedaços, e devolve o resto na hora, então o streaming continua.

Por que `<head>` e não antes de `</body>`: num envio em streaming não dá para saber qual `</body>` é o último, e a primeira ocorrência pode estar dentro de uma string de um script inline; inserir ali quebraria o script. `<head>` vem antes do conteúdo e dos scripts da página. Com `defer`, a posição não muda quando o menu roda.

`Content-Length` é removido (a resposta segue em chunked); `ETag` forte vira fraco (`W/`), porque o corpo mudou. 

### Compressão

Em pedidos de navegação, o gateway troca o `Accept-Encoding` enviado ao sistema por `gzip`. Se a resposta vier com `Content-Encoding: gzip`, o injetor descomprime em streaming e entrega sem compressão (o Ingress pode comprimir de novo). Qualquer outra codificação passa intacta, sem menu, com um aviso no log uma vez por sistema. Alternativa considerada: pedir `identity`. Funciona igual, mas alguns servidores comprimem mesmo assim; aceitar gzip deixa o caminho explícito e testado.

### O menu dentro de um Shadow DOM fechado

O script cria um `div` próprio anexado a `document.documentElement` (não ao `body`, que frameworks de página única costumam reescrever), com `attachShadow({mode: "closed"})`. Os estilos entram por `adoptedStyleSheets` (que a CSP de estilos não bloqueia), com `:host { all: initial }` contra herança e `z-index` no topo. Uma marca global impede segunda montagem, e um `MutationObserver` recoloca o elemento se o sistema o remover. Nenhum listener global altera eventos da página, exceto o fechamento por clique fora, que só observa (`composedPath`).

### Dados do menu

Na primeira abertura, o script busca `/api/me` e `/api/launcher` em paralelo. Falhas (rede, 401, 5xx) não impedem o painel: ele mostra o link para o Hub e a saída. O sistema atual é o primeiro segmento de `location.pathname`. A saída é um `form` `POST` para `/_hub/auth/logout` dentro da sombra, igual à saída da tela inicial.

### Posição

O ícone guarda o canto mais próximo e a distância até as duas bordas desse canto, em `localStorage`, na chave `hub-menu:pos:<subject>` (o `subject` vem de `/api/me`; até ele chegar, usa a posição de quem usou por último no navegador). Guardar relativo ao canto mantém o ícone no lugar certo quando a janela muda de tamanho, e ele é sempre recolocado dentro da área visível. Arrastar usa Pointer Events com limiar de 4px para separar clique de arraste. Pelo teclado, o painel tem a ação "Mudar de canto", que gira entre os quatro cantos.

### Visual

O menu segue o `DESIGN.md`: papel, tinta e o carimbo violeta do Hub, tipografia do sistema. Como flutua sobre outra página, a separação vem do fio forte de tinta (2px) em vez de sombra. O ícone é um selo quadrado com o monograma "H", com área de toque de pelo menos 44px. O painel abre ancorado ao ícone, do lado com mais espaço. Movimento só com `prefers-reduced-motion: no-preference`.

### Emulador

`devhub` passa a injetar o menu nas páginas do sistema com o mesmo `hubmenu.Rewrite`, a servir `/_hub/menu.js` e a responder `/api/me` (a pessoa escolhida) e `/api/launcher` (o próprio sistema). `POST /_hub/auth/logout` no emulador leva à página de troca de pessoa.

### Conformidade

Nova verificação "permite o menu do Hub", feita na página inicial com token válido: para cada cabeçalho `Content-Security-Policy` (não o `-Report-Only`), `script-src` e `connect-src`, ou `default-src` na falta deles, precisam conter `'self'` (ou `*`). Sem CSP, passa.

## Risks / Trade-offs

- [Um sistema remove ou esconde o menu por CSS dentro da página] → O Shadow DOM fechado e o `MutationObserver` resistem ao comum; um sistema hostil está na mesma origem e pode tudo de qualquer forma. O contrato pede que não se mexa no elemento do Hub.
- [`<head>` dentro de um comentário antes do `<head>` real] → O script entraria no comentário e o menu não apareceria naquela página. Raro, e a página continua funcionando.
- [Páginas servidas com brotli] → Sem menu nelas; aviso no log orienta o time. O gateway pede gzip, então só acontece com servidores que ignoram o `Accept-Encoding`.
- [Sistemas com CSP sem `'self'`] → O navegador bloqueia o script e a página continua funcionando, sem menu; a conformidade pega isso no pipeline.
- [Custo de descomprimir e reescrever HTML no gateway] → Só nas navegações de documento, não nas APIs nem nos arquivos estáticos, que são a maior parte do tráfego.
