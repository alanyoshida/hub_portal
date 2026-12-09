# Tasks

## 1. Configuração e dados

- [x] 1.1 Acrescentar `HUB_SYSTEMS_URL` ao gateway e ao admin (modelo com `{rota}` no primeiro rótulo, sem caminho, host nunca igual ao do Hub) e `HUB_PUBLIC_URL` ao admin, com uma função que monta e reconhece o endereço de um sistema, e verificar com testes de configuração válida, inválida e de reconhecimento de host com e sem porta
- [x] 1.2 Criar as migrações `system_entry_codes` e `system_sessions` (com remoção em cascata a partir de `sessions` e de `systems`) e a reescrita dos links de notificação de sistema sem o prefixo `/<rota>`, com a volta, e verificar com `make migrate` para cima e para baixo e um teste da reescrita
- [x] 1.3 Reservar as rotas da aplicação web (`notificacoes`, `meus-sistemas`, `sistemas`) e alinhar a regra de rota do emulador à do admin, e verificar com os testes de validação de rota

## 2. Gateway: endereço do sistema e entrada

- [x] 2.1 Despachar pelo host (Hub, sistema aprovado, desconhecido com 404 do Hub), encaminhar ao sistema sem prefixo e com o host do sistema, e redirecionar navegações a `/<rota>/...` no Hub para o endereço do sistema (o resto com 404), e verificar com testes de integração de cada caso, inclusive sistema não aprovado e query preservada
- [x] 2.2 Implementar a entrada: estado em `__Host-hub_entrada` e 303 para o Hub; `GET /_hub/entrar/{rota}` no Hub com sessão, acesso (403 e auditoria de recusa no Hub), volta segura e código de 60 s; `GET /_hub/sessao` na origem do sistema consumindo o código, conferindo o estado e criando `__Host-hub_sistema`; 401 para chamadas sem sessão; e verificar com testes de entrada com e sem sessão do Hub, sem acesso, código reaproveitado, vencido, de outro sistema e com estado diferente
- [x] 2.3 Ler a sessão do sistema pelo cookie (recusando cookie de outro sistema e a sessão do Hub na origem do sistema), reaproveitando renovação do token e cache de acesso, tirar `__Host-hub_*` e `hub_*` das requisições ao sistema, e verificar com testes de cookie cruzado, renovação, acesso retirado e cookies repassados
- [x] 2.4 Trocar os cookies do Hub para `__Host-hub_session` e `__Host-hub_login_state` (`Path=/`) e usar links absolutos do Hub nas páginas de erro e de login, e verificar com os testes de autenticação e de páginas atualizados

## 3. Gateway: lista fechada, saída e origem das escritas

- [x] 3.1 Atender na origem do sistema só `/_hub/menu.js`, `/_hub/sessao`, `/_hub/menu/estado`, `/_hub/menu/fluxo`, as leituras e `/_hub/sair` (404 para o resto de `/_hub/`), encaminhando o menu ao admin em `/api/menu/{rota}/...` com a rota tirada do host e token de audiência `hub-menu`, e verificar com testes de cada caminho e de `/_hub/auth/callback` e `/api/...` na origem do sistema
- [x] 3.2 Implementar `POST /_hub/sair` na origem do sistema com o mesmo fim da saída do Hub (sessões do Hub e dos sistemas apagadas, Keycloak), e verificar com teste de saída por um sistema derrubando a sessão de outro
- [x] 3.3 Implementar o filtro de origem para escritas no Hub (fora `/api/registration/`) e sob `/_hub/` na origem dos sistemas, e verificar com testes de `Sec-Fetch-Site` cross-site e same-site, `Origin` de outro sistema, cliente sem cabeçalhos e API de registro

## 4. Admin

- [x] 4.1 Aceitar a audiência `hub-menu` só em `/api/menu/...` e só `hub-admin` no resto, e verificar com testes de cada audiência em cada lado
- [x] 4.2 Implementar `/api/menu/{rota}/estado`, `/fluxo` e as leituras (pessoa, sistemas com `url`, `current`, `hub_home`, `hub_notifications`, notificações dos admins e do sistema, contagem total e de outros sistemas; leitura só do que é mostrado), e verificar com testes de filtro, contagens e leitura de notificação de outro sistema recusada
- [x] 4.3 Devolver `url` em `/api/launcher` e nas notificações, aplicar a regra nova de link de sistema (caminho na origem dele, nunca `/_hub/`), e verificar com testes da API de notificações e do launcher; atualizar `docs/notifications.md`

## 5. Menu e telas do Hub

- [x] 5.1 Mudar o `menu.js` para `/_hub/menu/estado` e `/_hub/menu/fluxo`, endereços vindos do estado, sistema atual por `current`, saída para `/_hub/sair`, notificações filtradas com a linha de não lidas de outros sistemas e urgentes só das mostradas, e verificar no navegador dentro do cadastro-pets no kind (trocar de sistema, ler, urgente, sair, posição do ícone)
- [x] 5.2 Usar `url` nos cards, na lista de sistemas e nas notificações da aplicação web, mostrando o host no lugar de `/<rota>`, e verificar com os testes da aplicação web e no navegador
- [x] 5.3 Atualizar `docs/hub-menu.md` (origem do sistema, o que o código do sistema consegue ler) e verificar que o texto bate com a lista fechada do gateway

## 6. Kit do contrato, exemplo e template

- [x] 6.1 Servir o sistema na raiz no emulador, com `/_hub/` reservado (`dev`, `menu.js`, `menu/*` em memória, `sair`, chaves públicas), e verificar com os testes do emulador e abrindo `http://localhost:18400/` com o exemplo
- [x] 6.2 Mudar a conformidade (caminhos com `/` e nunca `/_hub/`, página inicial `/`, "responde na raiz"), e verificar com os testes da conformidade, inclusive roteiro com caminho reservado
- [x] 6.3 Tirar o prefixo do exemplo (rotas, redirecionamentos, formulários, link da notificação, `conformance.yaml`, README) e do template (`AGENTS.md` regra 4, `conformance.yaml`, README, `Makefile`), e verificar com `make example-test`
- [x] 6.4 Atualizar `docs/contract-files.md` e `docs/identity-token.md` onde citam o prefixo, e verificar com `grep` que nenhuma documentação de contrato pede o prefixo

## 7. Implantação e testes de ponta a ponta

- [x] 7.1 Acrescentar `HUB_SYSTEMS_URL` e `HUB_PUBLIC_URL` aos manifestos (`deploy/k8s`, `deploy/local/dev.env`), o host curinga do domínio de sistemas ao Ingress, e verificar com `kubectl kustomize deploy/k8s/dev` e `./scripts/kind-up.sh --no-forward`
- [x] 7.2 Dar aos testes de ponta a ponta o endereço por sistema (`HUB_E2E_SYSTEMS_URL`), a resolução de `*.localhost` e o pote de cookies seguro para `*.localhost`, e passar os testes atuais para os endereços novos, verificando com `make e2e`
- [x] 7.3 Escrever testes de ponta a ponta do isolamento: API do Hub inalcançável pela origem do sistema, cookie de um sistema recusado em outro, escrita de outra origem recusada, saída em cascata, endereço antigo redirecionado e notificação de outro sistema fora do menu, e verificar com `make e2e` e `./scripts/kind-check.sh`
- [x] 7.4 Atualizar `scripts/screenshots.sh` e `site/scripts/screenshots.mjs` para os endereços novos, e verificar gerando as telas de novo

## 8. Documentação e integração

- [x] 8.1 Atualizar `docs/architecture.md` (origens, entrada pelo Hub, fronteiras, recomendação de outro site), o desenho da arquitetura, `docs/development.md` e os READMEs, e verificar com `npm run build` do site sem links quebrados
- [x] 8.2 Rodar `make lint`, `make test`, `make e2e`, `make example-test` e `./scripts/kind-check.sh`, e verificar que todos passam

## Workflow follow-up

- Depois do merge, publicar as ferramentas novas pelo `tools.yml` e sincronizar o template publicado com `./scripts/publish-template.sh`.
- Arquivar a mudança depois da revisão.
