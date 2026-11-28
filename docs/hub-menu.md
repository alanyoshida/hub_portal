# Menu do Hub nos sistemas

Toda página de um sistema aberta pelo Hub ganha o menu do Hub: um ícone pequeno que flutua sobre a página e, quando acionado, abre um painel com o nome da pessoa, o caminho de volta à tela inicial do Hub, os outros sistemas que ela pode usar e a saída. O sistema não escreve nada para isso: o gateway acrescenta o menu à página no caminho.

## Quando o menu aparece

O gateway acrescenta uma linha logo depois da abertura de `<head>` (ou antes de `</body>`, ou no fim, se a página não tiver `<head>`):

```html
<script src="/_hub/menu.js" defer data-hub-menu></script>
```

Isso acontece quando as duas coisas valem:

- o navegador está carregando a página como documento: `GET` com `Sec-Fetch-Dest: document` (ou, em navegadores sem os cabeçalhos `Sec-Fetch-*`, `Accept` com `text/html` e sem `HX-Request` nem `X-Requested-With`);
- a resposta do sistema é `text/html`, de qualquer status com corpo, inclusive as páginas de erro.

Não recebem o menu: chamadas feitas pelo código da página (`fetch`, XHR, htmx), quadros (`iframe`), `HEAD`, respostas que não são HTML e as telas do próprio Hub.

A página segue em streaming: o gateway não espera o sistema terminar para começar a entregar.

## Compressão

Nas navegações, o gateway pede ao sistema `Accept-Encoding: gzip`. Páginas sem compressão ou em gzip recebem o menu; a página reescrita segue sem compressão para o navegador. Páginas em outra codificação (brotli, zstd) passam intactas, sem o menu, e o gateway registra um aviso por sistema.

## O que o sistema precisa respeitar

- **CSP**: se a página envia `Content-Security-Policy`, `script-src` e `connect-src` (ou `default-src`, na falta deles) precisam permitir `'self'`. O menu é um script da mesma origem e busca `/api/me` e `/api/launcher` do Hub. Sem isso, o navegador bloqueia o menu; a página continua funcionando, mas a suíte de conformidade falha.
- **Não mexer no menu**: o menu vive num elemento próprio, com Shadow DOM fechado, anexado a `<html>`. Não remova, esconda nem estilize esse elemento. CSS global do sistema não o alcança.
- **Espaço na tela**: nenhum. O ícone fica sobre a página e a pessoa pode arrastá-lo para onde não atrapalhe; a posição fica lembrada para ela em todos os sistemas.
- **Página única**: o menu é montado uma vez por carga de documento e continua funcionando durante a navegação interna de uma aplicação de página única.

## No desenvolvimento

O Hub local (`hub-dev-gateway`) injeta o mesmo menu, com a pessoa escolhida, para o sistema ser visto como ficará no Hub. A suíte `hub-conformance` verifica a CSP da página inicial ("permite o menu do Hub").
