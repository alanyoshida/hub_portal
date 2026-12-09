# Telas do portal

As telas abaixo são do portal de verdade, rodando no cluster kind de desenvolvimento, com dados de demonstração: as pessoas vêm do realm de desenvolvimento do Keycloak, o Cadastro de Pets é o sistema de exemplo do repositório e os demais sistemas são registros de demonstração. Para gerar de novo, veja [Desenvolvimento](development.md#telas-do-site).

## Quem usa os sistemas

Carla é do grupo `veterinarios`. Na tela inicial ela vê só os sistemas em que tem uma role, como fichas com o nome, a descrição e a rota.

![Tela inicial com os sistemas da pessoa](assets/screens/inicio.png)

Uma notificação urgente aparece no topo de qualquer tela do Hub até ela confirmar que viu.

![Notificação urgente no topo da tela inicial](assets/screens/urgente.png)

Dentro de cada sistema, o menu do Hub traz as notificações, os outros sistemas da pessoa e o caminho de volta. O sistema não escreve nada para isso: o gateway acrescenta o menu à página.

![Menu do Hub aberto dentro do Cadastro de Pets](assets/screens/menu.png)

A página de notificações reúne os avisos dos admins e dos sistemas dos últimos 90 dias.

![Página de notificações](assets/screens/notificacoes.png)

Quem não tem role num sistema e tenta entrar recebe a página do próprio Hub, sem chegar ao sistema.

![Página "Sem acesso" do Hub](assets/screens/sem-acesso.png)

## Admins do Hub

Ana é do grupo `hub-admins`. A tela de Sistemas é o livro de protocolo: cada sistema registrado por um pipeline tem um número e um carimbo de estado.

![Tela de Sistemas com sistemas aprovados, pendentes e desativados](assets/screens/sistemas.png)

Aprovar abre a decisão na própria linha, dizendo o que vai mudar e pedindo o grupo dono.

![Painel de aprovação em linha](assets/screens/aprovar.png)

As chaves de registro são emitidas aqui e aparecem uma única vez; cada uma fica ligada ao sistema no primeiro registro.

![Chaves de registro](assets/screens/chaves.png)

Toda mudança administrativa fica na auditoria, com filtros por sistema, autor e período.

![Auditoria](assets/screens/auditoria.png)

Admins avisam todas as pessoas ou grupos do diretório, com ou sem urgência.

![Envio de notificação](assets/screens/enviar-notificacao.png)

## Donos de sistema

Bruno é do grupo `time-pets`, dono dos sistemas da clínica. Em Meus sistemas ele cuida da apresentação e do acesso a cada um.

![Meus sistemas](assets/screens/meus-sistemas.png)

Na tela de acesso, cada role reúne permissões do modelo publicado pelo sistema e é concedida a grupos do diretório. Ali também ficam as credenciais de execução.

![Acesso do Cadastro de Pets, com roles, permissões e grupos](assets/screens/acesso.png)
