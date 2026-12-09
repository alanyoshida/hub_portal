# hub-menu Specification

## Purpose

Leva o Hub para dentro de cada sistema: o gateway injeta nas páginas dos sistemas um menu flutuante, igual em todos, com o caminho de volta ao Hub, os outros sistemas da pessoa e a saída, sem depender do código de cada sistema.

## Requirements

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

### Requirement: Respostas comprimidas
O menu MUST aparecer também quando o sistema comprime a resposta HTML com gzip, e a página MUST chegar inteira e legível. Para outras codificações que o gateway não consegue reescrever, a página MUST chegar como o sistema enviou, sem o menu.

#### Scenario: Sistema que comprime
- **WHEN** o sistema responde a página com `Content-Encoding: gzip`
- **THEN** o navegador recebe a página completa, com o menu

### Requirement: Páginas em streaming
A injeção MUST NOT esperar a resposta inteira: o que o sistema já enviou MUST seguir para o navegador enquanto o resto chega.

#### Scenario: Página longa enviada aos poucos
- **WHEN** o sistema envia o começo da página e só termina o resto segundos depois
- **THEN** o começo da página chega ao navegador antes de o sistema terminar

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

### Requirement: Uso pelo teclado
O ícone e cada item do painel MUST ser alcançáveis e acionáveis pelo teclado, com nomes acessíveis. Ao abrir, o foco MUST ir para o painel; ao fechar, MUST voltar ao ícone.

#### Scenario: Navegação só com teclado
- **WHEN** a pessoa chega ao ícone com Tab e aperta Enter
- **THEN** o painel abre com o foco no primeiro item, e Esc o fecha devolvendo o foco ao ícone

### Requirement: Isolamento entre menu e sistema
O menu MUST manter a aparência e o funcionamento independentemente do CSS e do JavaScript globais do sistema, e MUST NOT alterar a aparência nem o comportamento da página do sistema. O menu MUST aparecer uma única vez por página, também em aplicações de página única e quando o script é carregado de novo.

#### Scenario: Sistema com CSS agressivo
- **WHEN** o sistema define estilos globais para `button`, `a` e `*`
- **THEN** o menu continua com a aparência do Hub e a página do sistema continua igual

#### Scenario: Aplicação de página única
- **WHEN** a pessoa navega entre telas de um sistema de página única
- **THEN** continua havendo um único menu, que permanece funcionando

### Requirement: Falhas do menu não afetam o sistema
Se os dados do menu não puderem ser carregados, a página do sistema MUST continuar funcionando e o painel MUST oferecer ao menos o link para a tela inicial do Hub e a saída.

#### Scenario: Hub lento
- **WHEN** a lista de sistemas da pessoa não responde
- **THEN** o painel mostra o link para o Hub e a saída, e o sistema segue funcionando

### Requirement: Contador no ícone
O ícone do menu MUST mostrar a quantidade de notificações não lidas da pessoa, atualizada em tempo real, e MUST NOT mostrar contador quando não houver nenhuma. O nome acessível do ícone MUST incluir a quantidade.

#### Scenario: Chega uma notificação
- **WHEN** chega uma notificação para a pessoa com o menu fechado
- **THEN** o contador do ícone aumenta

### Requirement: Urgente dentro do sistema
Dentro de um sistema, uma notificação urgente não lida, enviada por um admin ou por aquele sistema, MUST aparecer sozinha junto ao ícone do menu, com título, texto, link e o botão para confirmar, sem cobrir a página inteira e sem tirar o foco do que a pessoa está fazendo; o aviso MUST ser anunciado a leitores de tela.

#### Scenario: Confirmar urgente
- **WHEN** a pessoa confirma o aviso urgente
- **THEN** o aviso some, a notificação fica lida e o contador diminui
