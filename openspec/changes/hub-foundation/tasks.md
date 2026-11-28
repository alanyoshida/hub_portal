# Tasks

## 1. Estrutura do projeto e ambiente local

- [x] 1.1 Criar o módulo Go com os dois executáveis (gateway e admin) e a aplicação React, e verificar que `go build ./...` e o build da aplicação web terminam sem erro
- [x] 1.2 Criar o ambiente local com Postgres e Keycloak e verificar que os dois sobem com um único comando e respondem às checagens de saúde
- [x] 1.3 Criar o realm de exemplo do Keycloak com o cliente do Hub, o claim de grupos e usuários fictícios para admin (grupo `hub-admins`), dono e usuário comum, e verificar que cada um consegue logar na tela do Keycloak
- [x] 1.4 Configurar a ferramenta de migrações do banco e verificar que aplicar e reverter uma migração vazia funciona no Postgres local
- [x] 1.5 Definir a configuração dos dois serviços por variáveis de ambiente (endereço do Keycloak, banco, nome do grupo de admin) e verificar que cada serviço se recusa a iniciar, com mensagem clara, quando falta um valor obrigatório
- [x] 1.6 Escrever o README com os passos para subir o ambiente e rodar os testes, e verificar seguindo os passos em um clone limpo

## 2. Login e sessão no gateway

- [x] 2.1 Criar a migração da tabela de sessões e verificar que ela aplica e reverte sem erro
- [x] 2.2 Implementar o início do login com redirecionamento ao Keycloak, guardando estado e endereço de retorno, e verificar com teste que uma tela aberta sem sessão redireciona ao Keycloak
- [x] 2.3 Implementar o retorno do login com troca do código por tokens e criação da sessão, e verificar com testes o caso de sucesso (volta ao endereço original) e os casos de estado ausente, repetido e diferente
- [x] 2.4 Emitir o cookie de sessão opaco com os atributos de segurança e verificar com teste que o cookie não carrega tokens e tem `HttpOnly`, `Secure` e `SameSite=Lax`
- [x] 2.5 Implementar a renovação transparente do token do Keycloak e o encerramento da sessão quando a renovação é recusada, e verificar os dois casos com testes
- [x] 2.6 Atualizar os grupos guardados na sessão a cada renovação e normalizar o formato do claim de grupos em um único ponto, e verificar com teste usando grupos em formato de nome e de caminho
- [x] 2.7 Implementar o logout que apaga a sessão e encerra a sessão no Keycloak, e verificar com teste que o cookie antigo deixa de ser aceito
- [x] 2.8 Responder 401 sem redirecionar para chamadas de API sem sessão e verificar com teste

## 3. Token de identidade e encaminhamento ao admin

- [x] 3.1 Gerar e carregar o par de chaves de assinatura do gateway e publicar as chaves públicas, e verificar que o endereço de chaves públicas devolve um conjunto válido
- [x] 3.2 Emitir o token de identidade de curta duração por requisição (pessoa, nome, grupos, serviço de destino) e verificar com teste o conteúdo e a validade da assinatura
- [x] 3.3 Encaminhar ao admin as requisições que não são de login, descartando qualquer cabeçalho de identidade vindo do navegador, e verificar com teste que um cabeçalho forjado é substituído
- [x] 3.4 Validar o token de identidade no admin e recusar com 401 requisições sem token, com token expirado, adulterado ou de outro destino, e verificar cada caso com teste
- [x] 3.5 Documentar o formato do token de identidade e o endereço das chaves públicas em `docs/identity-token.md` e verificar que um exemplo do documento é validado pelo teste de 3.4

## 4. Perfis

- [x] 4.1 Derivar os perfis de admin e usuário a partir dos grupos do token e do grupo configurado, e verificar com testes o grupo padrão `hub-admins` e um nome alterado por configuração
- [x] 4.2 Aplicar a restrição de admin às operações de administração com resposta 403 e verificar com teste que um usuário comum é recusado e nada é alterado
- [x] 4.3 Implementar a consulta da própria identidade (nome, admin ou não, sistemas de que é dono) e verificar com teste para os três usuários do realm de exemplo

## 5. Auditoria

- [x] 5.1 Criar a migração da tabela de auditoria, que só aceita inserção, e verificar com teste que alterar ou apagar um registro falha no banco
- [x] 5.2 Implementar a gravação do registro na mesma transação da mudança (autor, ação, item, momento, valores antes e depois) e verificar com teste que uma falha na gravação desfaz a mudança
- [x] 5.3 Garantir que valores de chaves e tokens nunca entram nos registros e verificar com teste na emissão de chave
- [x] 5.4 Implementar a consulta da auditoria para admins, da mais recente para a mais antiga, com filtros por sistema, autor e período, e verificar com testes os filtros e a recusa 403 para quem não é admin

## 6. Chaves de registro

- [x] 6.1 Criar a migração da tabela de chaves de registro, guardando apenas o hash, e verificar que ela aplica e reverte sem erro
- [x] 6.2 Implementar a emissão de chave pelo admin, com o valor exibido uma única vez, e verificar com teste que consultas posteriores não devolvem o valor e que a emissão gera registro de auditoria
- [x] 6.3 Implementar a listagem e a revogação de chaves e verificar com teste que uma chave revogada é recusada com 401 e que o sistema ligado a ela não muda de estado

## 7. Registro e ciclo de vida dos sistemas

- [x] 7.1 Criar as migrações das tabelas de sistemas e de imagens, com unicidade da rota entre sistemas não recusados, e verificar que aplicam e revertem sem erro
- [ ] 7.2 Implementar a API de registro autenticada por chave, criando o sistema como pendente e ligando a chave a ele, e verificar com testes o primeiro registro, a chave ausente ou desconhecida e os campos obrigatórios ausentes
- [ ] 7.3 Validar a rota (um segmento, minúsculas, números e hífens, única, fora das reservadas) e verificar com testes os casos de formato inválido (400), rota em uso (409) e rota reservada (400)
- [ ] 7.4 Validar o endereço interno como nome de serviço do cluster e verificar com testes a aceitação de um serviço com porta e a recusa de domínio público, IP e endereço do próprio Hub
- [ ] 7.5 Aceitar e guardar a imagem com limite de tamanho e formatos permitidos e verificar com testes a imagem válida, o arquivo grande demais e o arquivo que não é imagem
- [ ] 7.6 Restringir a chave ao sistema ligado e aplicar atualizações sem nova aprovação, e verificar com testes a recusa 403 para outra rota e a atualização de sistema aprovado e de sistema pendente
- [ ] 7.7 Implementar a aprovação com grupo dono obrigatório e a recusa com motivo, liberando a rota e o vínculo da chave, e verificar com testes a aprovação sem grupo dono e o novo registro após recusa
- [ ] 7.8 Implementar desativação, reativação e troca do grupo dono pelo admin e verificar com testes as transições de estado e a preservação dos dados
- [ ] 7.9 Implementar a edição de nome, descrição e imagem por admins e donos, derivando o perfil de dono do grupo dono, e verificar com testes o dono no próprio sistema, o dono em sistema alheio (403) e o dono tentando alterar rota ou endereço (403)
- [ ] 7.10 Implementar a listagem de sistemas para o admin com filtro por estado e verificar com teste a lista de pendentes
- [ ] 7.11 Verificar com teste que cada operação dos itens 7.2 a 7.9 gera o registro de auditoria correspondente e que operações recusadas não geram
- [ ] 7.12 Documentar a API de registro em `docs/registration-api.md`, com um exemplo de chamada para uso em pipeline, e verificar executando o exemplo contra o ambiente local

## 8. Tela inicial e telas de administração

- [ ] 8.1 Implementar a API que alimenta a tela inicial, devolvendo só sistemas aprovados visíveis à pessoa, com a regra de visibilidade isolada em um único ponto, e verificar com testes admin, dono e usuário comum (lista vazia)
- [ ] 8.2 Montar a estrutura da aplicação web com o tratamento de 401 levando ao login e a opção de sair, e verificar no navegador o ciclo de entrar e sair
- [ ] 8.3 Construir a tela inicial com cards (nome, descrição, imagem ou imagem padrão, link para a rota) e a mensagem para quem não vê nenhum sistema, e verificar no navegador com os três usuários do realm de exemplo
- [ ] 8.4 Construir a tela de sistemas do admin com filtro por estado e as ações de aprovar, recusar, desativar, reativar e trocar grupo dono, e verificar no navegador cada ação
- [ ] 8.5 Construir a tela de edição dos dados de apresentação, usada por admins e donos, e verificar no navegador com o usuário dono
- [ ] 8.6 Construir a tela de chaves de registro, com o valor exibido uma única vez na emissão, e verificar no navegador a emissão e a revogação
- [ ] 8.7 Construir a tela de auditoria com os filtros e verificar no navegador que as ações feitas em 8.4 e 8.6 aparecem
- [ ] 8.8 Ocultar as opções de administração para quem não é admin e verificar no navegador com o usuário comum e com o dono

## 9. Implantação no Kubernetes

- [ ] 9.1 Criar as imagens de container do gateway e do admin (este servindo também a aplicação web) e verificar que as duas iniciam e respondem às checagens de saúde
- [ ] 9.2 Criar os manifests dos dois serviços, com só o gateway exposto para fora do cluster, e verificar em um cluster local que o admin não é alcançável sem passar pelo gateway
- [ ] 9.3 Rodar o gateway com duas réplicas e verificar que uma sessão criada em uma réplica é aceita pela outra

## 10. Verificação de ponta a ponta

- [ ] 10.1 Escrever o teste end-to-end do caminho principal contra o ambiente local: admin emite chave, pipeline registra, admin aprova indicando grupo dono, dono vê o card, e verificar que o teste passa
- [ ] 10.2 Escrever o teste end-to-end de sessão: login, renovação, encerramento da sessão no Keycloak e logout, e verificar que o teste passa
- [ ] 10.3 Rodar `openspec validate hub-foundation --strict` e a suíte completa de testes e verificar que ambos terminam sem erro
