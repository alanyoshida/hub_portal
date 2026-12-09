# Spec Delta

## MODIFIED Requirements

### Requirement: Injeção nas páginas de navegação
Quando o navegador abre uma página de um sistema (requisição GET de navegação de documento), e a resposta do sistema é HTML, o gateway MUST inserir na resposta um único elemento `<script>` que carrega o menu de `/_hub/menu.js`, na origem do próprio sistema, logo depois da abertura de `<head>`. Sem `<head>`, o elemento MUST ir antes de `</body>` e, sem nenhum dos dois, no fim da resposta. O resto da resposta MUST chegar ao navegador sem outras mudanças.

#### Scenario: Página do sistema
- **WHEN** uma pessoa com acesso abre `https://cadastro-pets.sistemas.empresa/`
- **THEN** a página do sistema chega com o script do menu no começo de `<head>` e o restante do HTML igual ao que o sistema enviou

#### Scenario: Página de erro do sistema
- **WHEN** a pessoa abre um endereço que o sistema responde com uma página HTML 404
- **THEN** a página de erro também traz o menu, para ela voltar ao Hub

### Requirement: Nada além das páginas de navegação
O gateway MUST NOT alterar respostas que não sejam HTML, respostas a requisições feitas por código da página (como fragmentos HTML pedidos com `fetch`), respostas para quadros (`iframe`), respostas a `HEAD` nem as páginas do próprio Hub.

#### Scenario: Chamada de API
- **WHEN** o frontend do sistema chama `/api/pets` no endereço do cadastro-pets
- **THEN** a resposta JSON chega exatamente como o sistema enviou

#### Scenario: Fragmento HTML
- **WHEN** o frontend do sistema pede com `fetch` um trecho HTML para trocar parte da tela
- **THEN** o trecho chega sem o script do menu

### Requirement: Ícone flutuante
Fechado, o menu MUST ser um ícone pequeno sobre a página do sistema, que a pessoa pode arrastar para qualquer ponto da tela ou mudar de canto pelo teclado. A posição MUST ficar lembrada para aquela pessoa naquele navegador e naquele sistema, e o ícone MUST continuar visível quando a janela muda de tamanho.

#### Scenario: Ícone cobre um botão do sistema
- **WHEN** a pessoa arrasta o ícone para outro canto
- **THEN** o ícone fica ali, também ao recarregar a página ou voltar ao mesmo sistema depois

#### Scenario: Janela menor
- **WHEN** a janela fica menor do que a posição guardada do ícone
- **THEN** o ícone aparece dentro da área visível

### Requirement: Painel do menu
Ao acionar o ícone, um painel MUST abrir por cima do conteúdo, sem mover a página do sistema, com: o nome da pessoa, as notificações recentes dela que podem ser mostradas naquele sistema (dos admins e do próprio sistema, com as não lidas destacadas e a opção de marcar todas como lidas), a quantidade de não lidas de outros sistemas com um link para as notificações no Hub, um link para a tela inicial do Hub, os sistemas que ela pode usar (com o atual indicado) e a opção de sair do Hub. O painel MUST fechar pelo ícone, pela tecla Esc e por um clique fora dele.

#### Scenario: Trocar de sistema
- **WHEN** a pessoa abre o menu dentro do cadastro-pets e escolhe a Agenda
- **THEN** o navegador vai para o endereço da Agenda, como `https://agenda.sistemas.empresa/`

#### Scenario: Sair
- **WHEN** a pessoa escolhe sair no menu
- **THEN** a sessão do Hub termina como na saída pela tela inicial

#### Scenario: Ler notificação no menu
- **WHEN** a pessoa abre o menu e escolhe uma notificação com link
- **THEN** a notificação é marcada como lida e o navegador vai para o endereço completo do link

#### Scenario: Não lidas de outros sistemas
- **WHEN** carla tem duas notificações não lidas da agenda e abre o menu dentro do cadastro-pets
- **THEN** o painel não mostra o conteúdo delas, diz que há 2 não lidas em outros sistemas e leva à página de notificações do Hub

### Requirement: Urgente dentro do sistema
Dentro de um sistema, uma notificação urgente não lida, enviada por um admin ou por aquele sistema, MUST aparecer sozinha junto ao ícone do menu, com título, texto, link e o botão para confirmar, sem cobrir a página inteira e sem tirar o foco do que a pessoa está fazendo; o aviso MUST ser anunciado a leitores de tela.

#### Scenario: Confirmar urgente
- **WHEN** a pessoa confirma o aviso urgente
- **THEN** o aviso some, a notificação fica lida e o contador diminui
