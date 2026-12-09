# Design

## Context

O filtro `sameOrigin` do gateway envolve o mux do Hub (com exceção de `/api/registration/`) e a lista fechada de `/_hub/` na origem dos sistemas. O encaminhamento aos caminhos do sistema (`forwardToSystem`) não passa por ele: a decisão anterior (mudança `system-origins`) deixou essas escritas ao contrato. O piloto mostrou um sistema que seguia uma versão antiga da regra e passava na conformidade.

## Goals / Non-Goals

**Goals:**
- Nenhum sistema depende de lembrar o filtro para estar protegido contra outro sistema ou outro site.
- Mesma regra, mesma resposta, em todo endereço que o gateway atende.

**Non-Goals:**
- Verificar o filtro do sistema na conformidade: com o gateway recusando antes, a suíte não teria o que medir pelo Hub.
- Tratar leituras (`GET`) de outra origem: elas não mudam dados, e o navegador já impede a página de outra origem de ler a resposta.

## Decisions

### O filtro envolve toda a origem do sistema

`serveSystemOrigin` aplica o filtro antes de olhar o caminho, com o esquema da origem dos sistemas e sem a exceção de `/api/registration/`, que só faz sentido no host do Hub (no endereço de um sistema esse caminho é do sistema). Isso cobre `/_hub/` e os caminhos do sistema com um só filtro, e a recusa acontece antes da sessão e do acesso: uma escrita forjada não renova sessão, não gera auditoria de recusa e não chega ao sistema.

O filtro ganha um parâmetro com os caminhos isentos, em vez de duas funções; o Hub passa `/api/registration/`, a origem dos sistemas não passa nada.

### Recusa como página ou JSON do Hub

A mesma resposta de hoje (`g.page` com 403, que responde em JSON a quem não pede HTML). O texto passa a não dizer "o Hub" só: "Esta ação só é aceita vinda das páginas do próprio endereço."

### Alternativa: verificação na conformidade

Uma verificação "recusa escrita de outra origem" na suíte faria cada sistema provar que se protege, mas a proteção continuaria dependendo de cada time e só seria vista antes da entrega. Com o filtro no gateway, a proteção vale para todos, inclusive os já no ar.

## Risks / Trade-offs

- [Um sistema que dependa de escritas de outro site pelo navegador para de funcionar] → Não se espera nenhum: sistemas atrás do Hub não fazem login próprio nem recebem `form_post` de terceiros. Webhooks e chamadas de servidor não mandam `Sec-Fetch-Site` nem `Origin` e continuam passando.
- [Navegador antigo sem `Sec-Fetch-Site`] → O `Origin`, que todo navegador atual manda em `POST`, cobre; sem os dois, passa, como no Hub.
