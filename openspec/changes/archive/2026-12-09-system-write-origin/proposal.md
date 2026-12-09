# Proposal

## Why

Com cada sistema numa origem própria, outro sistema do Hub fica num endereço vizinho e o navegador o trata como o mesmo site: os cookies `SameSite=Lax` da sessão de um sistema viajam em formulários e `fetch` disparados pela página de outro. O gateway só recusa escritas de outra origem no Hub e sob `/_hub/` na origem dos sistemas; nos caminhos do próprio sistema, a proteção ficou com cada sistema, pelo contrato. A migração do piloto (Agenda Clínica) mostrou que isso não basta: a agenda recusava só `Sec-Fetch-Site: cross-site`, deixava passar `same-site` e passou na conformidade mesmo assim. Um filtro esquecido num sistema deixa outro sistema agir em nome da pessoa.

## What Changes

- O gateway passa a recusar, com 403 e sem encaminhar, toda escrita (método que não é `GET`, `HEAD` nem `OPTIONS`) na origem de um sistema que o navegador indica ter vindo de outra origem, com a mesma regra que já vale para o Hub: com `Sec-Fetch-Site`, só `same-origin` passa; sem ele, um `Origin` presente precisa ser a própria origem; sem nenhum dos dois, passa. A recusa acontece antes de qualquer outra verificação, e não há exceção para caminhos do sistema.
- O contrato (`AGENTS.md`) deixa de pedir esse filtro como obrigação do sistema: o gateway já recusa; o sistema pode manter o dele como defesa a mais.
- A documentação diz que o gateway recusa essas escritas também nos caminhos do sistema.

## Capabilities

### New Capabilities

Nenhuma.

### Modified Capabilities

- `system-isolation`: a regra de escritas só da própria origem passa a valer para todos os caminhos na origem de um sistema, não só sob `/_hub/`.

## Impact

- `internal/gateway/origin.go` (filtro na origem dos sistemas) e os testes do gateway e de ponta a ponta.
- `templates/hub-system/AGENTS.md`, `docs/architecture.md`, `docs/hub-menu.md`; o template publicado.
- Um sistema que recebia, pelo navegador, escritas vindas de outro site (por exemplo um `form_post` de um provedor externo) passa a ter essas escritas recusadas; os sistemas atrás do Hub não fazem login próprio, então não se espera nenhum caso assim. Chamadas que não vêm de navegador, sem os dois cabeçalhos, continuam passando.
