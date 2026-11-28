# Tasks

## 1. OpenFGA nos ambientes e cliente do Hub

- [x] 1.1 Adicionar o OpenFGA ao Docker Compose local, com banco `openfga` no Postgres e migração antes de subir, e verificar que `make up` o deixa saudável
- [x] 1.2 Adicionar `HUB_OPENFGA_URL` (obrigatória) e `HUB_OPENFGA_TOKEN` (opcional) à configuração do gateway e do admin, com testes de configuração e as variáveis documentadas no README
- [x] 1.3 Criar o pacote de autorização do Hub sobre o SDK Go do OpenFGA (criar store, gravar modelo, escrever e apagar tuplas, `BatchCheck` com tuplas contextuais) e verificar com testes de integração contra o OpenFGA local
- [x] 1.4 Criar um auxiliar de teste que cria e descarta um store por teste, e verificar que testes paralelos não interferem entre si

## 2. Modelo de permissões

- [x] 2.1 Criar as migrações (store e versão atual do modelo em `systems`, tabela de versões com texto e permissões) e verificar que aplicam e revertem
- [x] 2.2 Embutir o módulo base, juntar com o módulo do sistema pela biblioteca de linguagem do OpenFGA e validar as regras da etapa (só tipo `system`, relações `[role#assignee]`, nomes válidos, nomes reservados), com testes para cada recusa e para a linha do erro de sintaxe
- [x] 2.3 Implementar `PUT /api/registration/system/permissions` (chave ligada obrigatória, versões, republicação idêntica sem nova versão) e verificar com testes de 401, 403, primeira versão, nova versão e republicação
- [x] 2.4 Criar o store do sistema na aprovação e na primeira publicação de sistema já aprovado, gravando o modelo nele, e verificar com testes que o store recebe o modelo combinado
- [x] 2.5 Retirar das roles as permissões removidas por uma nova versão, listando as roles afetadas na resposta, e verificar com teste que tabelas e tuplas perdem a permissão
- [x] 2.6 Implementar a consulta das permissões do sistema para admins e donos (versão, data, lista; vazio sem modelo) e verificar com testes de acesso permitido e 403
- [x] 2.7 Documentar a publicação do modelo em `docs/permission-model.md`, com um módulo de exemplo, e verificar com teste que o exemplo do documento é aceito

## 3. Roles e concessões

- [x] 3.1 Criar as migrações de roles, permissões das roles e concessões, com nome de role único por sistema, e verificar que aplicam e revertem
- [x] 3.2 Implementar criação, renomeação e exclusão de roles e a definição das permissões de uma role, com escrita no OpenFGA antes do commit, e verificar com testes de nome repetido (409), permissão inexistente (400) e tuplas resultantes
- [x] 3.3 Implementar concessão e retirada de role a grupo, com escrita no OpenFGA, e verificar com teste que o `BatchCheck` passa a responder conforme a concessão
- [x] 3.4 Garantir que falha no OpenFGA desfaz a mudança no banco e não gera auditoria, e verificar com teste usando um OpenFGA inacessível
- [x] 3.5 Restringir a gestão a admins e ao grupo dono do sistema, e verificar com testes de admin, dono, dono de outro sistema e usuário comum
- [x] 3.6 Implementar a reconstrução do espelho (API para admin e subcomando `admin authz sync`) e verificar com teste que apaga tuplas estranhas e recria as que faltam
- [x] 3.7 Implementar a consulta do acesso de um sistema (roles, permissões, grupos) e verificar com teste
- [x] 3.8 Verificar com teste que cada operação de roles, permissões, concessões, publicação de modelo e reconstrução gera o registro de auditoria esperado, e que operações recusadas não geram

## 4. Proxy no gateway

- [x] 4.1 Implementar o catálogo de sistemas aprovados lido do banco com cache de 5 segundos e verificar com teste que um sistema desativado sai do catálogo dentro do prazo
- [x] 4.2 Encaminhar `/<rota>/...` dos sistemas aprovados preservando caminho, query, método, corpo e `Host`, com streaming e WebSocket, e verificar com testes contra um servidor de teste
- [x] 4.3 Aplicar as regras de sessão às rotas de sistema (login para navegação, 401 para o resto) e verificar com testes
- [x] 4.4 Implementar a barragem com `BatchCheck` (tuplas contextuais filtradas, no máximo 100) e cache de 5 segundos por sessão e sistema, e verificar com testes de acesso, recusa e retirada de concessão
- [x] 4.5 Emitir o token com audiência igual à rota e o claim `permissions`, e verificar com teste que o sistema recebe as permissões certas e que o token é recusado com outra audiência
- [x] 4.6 Criar as páginas do Hub de acesso recusado (403) e de sistema indisponível (502) e verificar com testes de status e conteúdo
- [x] 4.7 Registrar entradas e recusas uma vez por sessão e sistema, com as colunas de deduplicação na sessão, e verificar com testes de várias requisições, nova sessão e recusas repetidas
- [x] 4.8 Atualizar `docs/identity-token.md` com a audiência por sistema e o claim `permissions`, e verificar que o teste do exemplo do documento continua passando

## 5. Tela inicial, perfis e chaves

- [x] 5.1 Mudar `visibleSystems` para a regra de acesso por role e verificar com testes de admin sem role, dono sem role, pessoa com role e sistema desativado
- [x] 5.2 Incluir em `/api/me` a indicação de dono e criar a API de Meus sistemas, e verificar com testes
- [x] 5.3 Permitir que o admin emita chave ligada a sistema existente (409 para sistema recusado), com auditoria, e verificar com testes de emissão, uso pelo pipeline e recusa

## 6. Telas

- [x] 6.1 Construir a tela de acesso do sistema (permissões do modelo, roles com permissões, concessões, reconstrução para admins) na direção visual do DESIGN.md e verificar no navegador como dono e como admin
- [x] 6.2 Construir a área Meus sistemas e o item de navegação só para donos, e verificar no navegador com dono e com usuária comum
- [x] 6.3 Acrescentar a escolha de sistema existente na emissão de chave e verificar no navegador
- [x] 6.4 Remover a página de espera das rotas de sistema e verificar que uma rota inexistente mostra a página de não encontrado
- [x] 6.5 Rodar o detector de design sobre as telas alteradas, corrigir o que for mecânico e atualizar o DESIGN.md se algum componente novo entrar no sistema visual

## 7. Sistema de exemplo

- [x] 7.1 Criar `examples/cadastro-pets` (página HTML e API em memória que validam o token, mostram a pessoa e as permissões e exigem `pets_criar` e `pets_excluir`) com testes do próprio exemplo
- [x] 7.2 Escrever `authz/model.fga` e os testes do modelo para a CLI do OpenFGA, e verificar rodando os testes pela CLI
- [x] 7.3 Escrever o script de pipeline do exemplo (registro e publicação do modelo com a chave) e verificar executando contra o ambiente local
- [x] 7.4 Criar o Dockerfile e os manifests do exemplo no namespace `pets`, com NetworkPolicy que só aceita o gateway, e documentar o exemplo em `examples/cadastro-pets/README.md`

## 8. Kubernetes

- [x] 8.1 Adicionar o OpenFGA ao overlay `dev` (Deployment com migração no init container, banco no Postgres de desenvolvimento) e a configuração do Hub para ele, e verificar com `make kind-up`
- [x] 8.2 Permitir no cluster que o gateway alcance os namespaces dos sistemas e o OpenFGA, e verificar que um pod qualquer não alcança o exemplo
- [x] 8.3 Implantar o exemplo no cluster pelo seu próprio caminho de entrega (imagem, manifests, script de pipeline) e verificar que ele aparece pendente no Hub

## 9. Verificação de ponta a ponta

- [x] 9.1 Escrever o teste end-to-end do caminho completo contra o cluster kind local com o exemplo implantado (o endereço interno de um sistema é sempre um serviço do cluster, que o ambiente local não resolve): pipeline registra e publica o modelo, admin aprova, dono cria role e concede a um grupo, pessoa do grupo vê o card, entra pelo proxy e recebe as permissões, e verificar que passa
- [x] 9.2 Escrever o teste end-to-end das recusas: pessoa sem role recebe 403, a recusa fica na auditoria uma vez, e a retirada da concessão passa a valer em até 10 segundos, e verificar que passa
- [x] 9.3 Rodar `openspec validate hub-access --strict`, a suíte completa e a verificação no cluster kind, e verificar que tudo termina sem erro
