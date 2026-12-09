# Proposal

## Why

Hoje todo sistema roda em `/<rota>/`, na mesma origem do Hub, e o cookie de sessão do Hub vale para essa origem inteira. Qualquer JavaScript de um sistema, por descuido, por uma dependência comprometida ou por um agente de LLM que errou, consegue chamar a `/api/` do Hub em nome de quem está navegando: se a pessoa for admin, o sistema pode aprovar sistemas, emitir chaves de registro ou conceder roles. Também lê as notificações que outros sistemas mandaram para ela. O Hub existe para receber sistemas de muitos times e stacks, então não pode confiar no código de nenhum deles. A arquitetura já registra este passo como o próximo de segurança, e ele precisa vir antes de qualquer implantação de verdade, enquanto o único sistema real é o de exemplo.

## What Changes

- **Origem própria por sistema**: cada sistema aprovado passa a ser servido pelo gateway num endereço próprio, montado a partir da rota e de um domínio de sistemas configurável (por exemplo `https://cadastro-pets.sistemas.empresa/`). O gateway escolhe o sistema pelo nome do host, não mais pelo primeiro segmento do caminho.
- **BREAKING: sistemas na raiz**: o sistema recebe o caminho como foi pedido, sem o prefixo `/<rota>/`, e serve a partir de `/`. Fica reservado ao Hub, na origem de cada sistema, só o caminho `/_hub/`. O token de identidade continua com audiência igual à rota.
- **Entrada pela sessão do Hub**: a primeira navegação a um sistema passa pelo Hub, que confere a sessão e o acesso e devolve a pessoa ao sistema com um código de uso único. O gateway então cria uma sessão do sistema, num cookie que só vale na origem dele e que termina junto com a sessão do Hub. A sessão do Hub nunca chega à origem de um sistema.
- **O que um sistema alcança do Hub**: na origem do sistema, o gateway atende só o que o menu precisa (o script, os dados da pessoa e da lista de sistemas dela, as notificações e a saída). As notificações que outros sistemas mandaram para a pessoa não aparecem dentro de um sistema; o menu indica quantas há e leva ao Hub.
- **Hub recusa escritas de outras origens**: chamadas que mudam algo no Hub e a saída passam a exigir que venham da própria origem do Hub. Os cookies do Hub ganham o prefixo `__Host-`.
- **Endereços antigos**: uma navegação a `/<rota>/...` no Hub leva ao mesmo caminho no endereço do sistema, para que favoritos e links antigos continuem funcionando.
- **BREAKING: links de notificação de sistema**: o link que um sistema envia passa a ser um caminho na origem dele (`/pets/1`), e o Hub mostra o endereço completo.
- **Telas e menu**: cards, lista de sistemas do menu e páginas de erro do Hub apontam para endereços completos. A posição do ícone do menu passa a ser lembrada por sistema, porque cada origem tem o próprio armazenamento.
- **Kit do contrato**: o Hub local serve o sistema na raiz da própria origem (`http://localhost:18400/`); a conformidade usa caminhos sem prefixo e verifica a resposta na raiz; o `AGENTS.md`, o template e o sistema de exemplo deixam o prefixo.
- **Implantação**: o Ingress passa a atender o domínio de sistemas (com certificado curinga em produção); o cluster kind de desenvolvimento usa `http://<rota>.localhost:18300`.

Fora desta mudança: domínio próprio escolhido por sistema, isolamento por processo do navegador além da origem, e sistemas que precisam ser embutidos em outros sites.

## Capabilities

### New Capabilities

- `system-isolation`: o isolamento entre o Hub e os sistemas e entre os sistemas: origem própria de cada sistema, entrada pela sessão do Hub com sessão do sistema presa a ela, o que a origem de um sistema alcança do Hub, e a recusa de escritas no Hub vindas de outras origens.

### Modified Capabilities

- `system-proxy`: o encaminhamento passa a ser pelo endereço do sistema, sem prefixo; a sessão exigida nas rotas de sistema vem da entrada pelo Hub; endereços antigos levam ao novo; nem o cookie da sessão do sistema é repassado.
- `hub-authentication`: a saída encerra também as sessões dos sistemas, e pode ser pedida de dentro de um sistema.
- `hub-menu`: o menu é servido na origem de cada sistema, troca de sistema pelo endereço completo, mostra dentro de um sistema só as notificações dos admins e daquele sistema, e lembra a posição do ícone por sistema.
- `notifications`: o link enviado por um sistema é um caminho na origem dele.
- `system-launcher`: os cards levam ao endereço do sistema.
- `contract-kit`: o emulador serve o sistema na raiz da própria origem; a conformidade e o `AGENTS.md` deixam o prefixo da rota.

## Impact

- **Gateway** (`internal/gateway`): roteamento por host, nova configuração do domínio de sistemas, entrada pelo Hub com código de uso único, sessões de sistema, rotas `/_hub/` na origem dos sistemas encaminhadas ao admin numa lista fechada, checagem de origem nas escritas, cookies `__Host-`, redirecionamento dos endereços antigos, páginas de erro com links absolutos.
- **Banco**: tabelas de códigos de entrada e de sessões de sistema (presas a `sessions`, com remoção em cascata); migração dos links de notificação de sistema para caminhos sem prefixo.
- **Admin** (`internal/admin`, `internal/notify`): endereço do sistema na resposta do launcher e nas notificações; regra nova do link; filtro das notificações por sistema para o menu.
- **Menu** (`internal/hubmenu/menu.js`): chamadas a `/_hub/menu/...` na própria origem, endereços completos, sistema atual pelo host, posição por origem.
- **Web** (`web/`): cards e links com endereço completo.
- **Kit do contrato**: `internal/devhub`, `internal/conformance`, `cmd/hub-dev-gateway`, `templates/hub-system` (inclusive o template publicado, sincronizado depois), `examples/cadastro-pets`.
- **Implantação e testes**: `deploy/k8s` (Ingress com o domínio de sistemas, variáveis do gateway), `scripts/kind-*.sh`, `e2e/` (endereço por sistema e resolução de `*.localhost`), `scripts/screenshots.sh`.
- **Documentação**: `docs/architecture.md`, `docs/hub-menu.md`, `docs/notifications.md`, `docs/identity-token.md`, `docs/contract-files.md`, `docs/development.md`, READMEs e o site.
