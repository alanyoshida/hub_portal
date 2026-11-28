# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Usuários**: funcionários da organização que abrem o Hub no navegador do computador de trabalho para chegar aos sistemas internos a que têm acesso. Querem encontrar o sistema certo e entrar nele sem pensar em login.
- **Admins do Hub**: integrantes do grupo de admin no AD. Aprovam ou recusam sistemas registrados pelos pipelines, indicam o grupo dono, desativam sistemas, emitem e revogam chaves de registro e consultam a auditoria.
- **Donos de sistema**: integrantes do grupo dono de um sistema. Mantêm o nome, a descrição e a imagem do card dos próprios sistemas.

O uso principal é em desktop. Celular é secundário.

## Product Purpose

O Hub centraliza identidade e acesso aos sistemas internos. Cada sistema é desenvolvido separadamente, por times diferentes e com agentes de LLM, e entregue como container no Kubernetes; o Hub é a porta de entrada única, com login pelo Keycloak (integrado ao AD) e, nas próximas etapas, autorização central e proxy para os sistemas.

Sucesso nesta etapa: a pessoa entra uma vez e vê os sistemas ligados a ela; o admin coloca um sistema no ar com segurança e sabe depois quem mudou o quê.

## Positioning

Os sistemas não implementam login nem cadastro de permissões: eles se registram pelo pipeline e o Hub decide quem entra. Grupos vêm do AD e o Hub nunca os edita.

## Operating Context

- Login pelo Keycloak com Authorization Code Flow; o Hub não tem tela de usuário e senha.
- Sistemas chegam pelo pipeline com uma chave de registro e ficam pendentes até um admin aprovar.
- Toda mudança administrativa fica na auditoria.
- Termos usados na interface: sistema, rota, endereço interno, grupo dono, chave de registro, pendente, aprovado, recusado, desativado.

## Capabilities and Constraints

- Etapa 1 de 5: login, perfis, registro e aprovação de sistemas, tela inicial com cards, auditoria. Proxy, roles e permissões (etapa 2), kit do contrato (3), menu injetado nos sistemas (4) e notificações (5) ainda não existem.
- Nesta etapa os cards ainda não levam a um sistema em funcionamento.
- Perfis são derivados dos grupos do AD; não existe tela para promover alguém.
- Interface em português do Brasil.
- Stack: React com Vite, servido pelo serviço admin em Go, sem biblioteca de componentes.

## Brand Commitments

Nenhuma identidade visual obrigatória. O nome "Hub" é provisório.

## Evidence on Hand

Não há logos, imagens de sistemas reais nem depoimentos. Os dados de exemplo vêm do realm de desenvolvimento do Keycloak (`deploy/local/keycloak/hub-realm.json`). Não inventar sistemas, números ou clientes reais.

## Product Principles

1. Chegar ao sistema certo é a tarefa principal; nada na tela inicial compete com isso.
2. Decisões administrativas mostram o que muda antes de acontecer e deixam rastro depois.
3. Segredos aparecem uma única vez e nunca são reexibidos.
4. Estado sempre explícito: um sistema é pendente, aprovado, recusado ou desativado, e a tela diz qual.

## Accessibility & Inclusion

WCAG 2.2 AA: contraste, navegação completa por teclado, foco visível e compatibilidade com leitores de tela.
