# Menu do Hub nos sistemas

Toda página de um sistema aberta pelo Hub ganha o menu do Hub: um ícone pequeno que flutua sobre a página e, quando acionado, abre um painel com o nome da pessoa, as notificações dela, o caminho de volta à tela inicial do Hub, os outros sistemas que ela pode usar e a saída. O sistema não escreve nada para isso: o gateway acrescenta o menu à página no caminho.

Cada sistema tem a própria origem (`https://cadastro-pets.sistemas.empresa`), separada da origem do Hub. O menu roda na origem do sistema e só fala com o Hub pelo caminho reservado `/_hub/` dessa origem.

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

- **CSP**: se a página envia `Content-Security-Policy`, `script-src` e `connect-src` (ou `default-src`, na falta deles) precisam permitir `'self'`. O menu é um script da mesma origem e busca `/_hub/menu/...` na mesma origem. Sem isso, o navegador bloqueia o menu; a página continua funcionando, mas a suíte de conformidade falha.
- **`/_hub/` é do Hub**: o sistema não serve nada sob `/_hub/`; o gateway atende esse caminho antes de chegar ao sistema.
- **Não mexer no menu**: o menu vive num elemento próprio, com Shadow DOM fechado, anexado a `<html>`. Não remova, esconda nem estilize esse elemento. CSS global do sistema não o alcança.
- **Espaço na tela**: nenhum. O ícone fica sobre a página e a pessoa pode arrastá-lo para onde não atrapalhe; a posição fica lembrada para ela naquele navegador e naquele sistema.
- **Página única**: o menu é montado uma vez por carga de documento e continua funcionando durante a navegação interna de uma aplicação de página única.

## O que o menu recebe do Hub

Na origem de um sistema, o Hub atende só esta lista; qualquer outro caminho sob `/_hub/` responde 404:

| Caminho | O que é |
|---------|---------|
| `GET /_hub/menu.js` | o script do menu |
| `GET /_hub/sessao` | o fim da entrada no sistema: troca o código de uso único que veio do Hub pela sessão do sistema |
| `GET /_hub/menu/estado` | a pessoa (nome e `sub`), os sistemas dela com o endereço de cada um, o sistema atual, os endereços da tela inicial e das notificações do Hub, e as notificações |
| `GET /_hub/menu/fluxo` | Server-Sent Events com o evento `state` a cada mudança nas notificações |
| `POST /_hub/menu/notificacoes/{id}/lida` | marca uma notificação como lida |
| `POST /_hub/menu/notificacoes/lidas` | marca todas as que o menu mostra como lidas |
| `POST /_hub/sair` | sai do Hub: encerra a sessão do Hub, a de todos os sistemas e a do Keycloak |

As notificações do menu são só as dos admins e as do próprio sistema. As de outros sistemas não chegam à origem deste: o menu recebe só a contagem delas (`unread_other_systems`) e um link para as notificações no Hub. `unread` é o total de não lidas, o mesmo número do Hub.

Tudo isso também fica ao alcance do código do sistema, que roda na mesma origem: é o mínimo que o menu precisa para existir dentro da página. As escritas só são aceitas vindas da própria origem do sistema, aqui e em qualquer caminho do sistema: o gateway recusa com 403, antes de encaminhar, toda escrita que o navegador indica ter vindo de outra origem. Uma página de outro sistema não consegue marcar notificações, tirar a pessoa do Hub nem mudar dados do sistema em nome dela.

## No desenvolvimento

O Hub local (`hub-dev-gateway`) injeta o mesmo menu, com a pessoa escolhida, para o sistema ser visto como ficará no Hub. A suíte `hub-conformance` verifica a CSP da página inicial ("permite o menu do Hub").
