# hub-deployment Specification

## Purpose
Define como o Hub vai para produção: um overlay do Kubernetes só com os valores de produção, as imagens do Hub publicadas e uma verificação que impede o overlay de levar valores de desenvolvimento ou de quebrar o isolamento das origens.

## Requirements

### Requirement: Overlay de produção
O repositório MUST ter um overlay de produção que aplica a base do Hub com endereços `https` para o Hub e para os sistemas, os sistemas num site diferente do do Hub, Ingress com TLS para o host do Hub e para o host curinga dos sistemas, a chave do OpenFGA vinda de um Secret e um PodDisruptionBudget para as réplicas do gateway. O overlay MUST NOT conter dependências, senhas ou endereços de desenvolvimento.

#### Scenario: Render do overlay
- **WHEN** quem opera roda `kubectl kustomize deploy/k8s/prod`
- **THEN** sai o Hub com os ConfigMaps de produção, o Ingress com TLS nos dois hosts e nenhum recurso de `hub-deps`

#### Scenario: O que o ambiente fornece
- **WHEN** quem opera lê a documentação de produção
- **THEN** encontra os Secrets, os certificados, o banco, o Keycloak e o OpenFGA que precisa fornecer, e o que o Ingress precisa para os fluxos SSE

### Requirement: Imagens do Hub publicadas
As imagens `hub-gateway` e `hub-admin` MUST ser publicadas a cada push na `main` e a cada tag de versão, com uma tag por commit, para que o overlay de produção as fixe numa versão.

#### Scenario: Versão fixada
- **WHEN** quem opera fixa `sha-<commit>` de um commit da `main` no overlay
- **THEN** as imagens com essa tag existem no registro

### Requirement: Verificação do overlay
A CI MUST renderizar o overlay de produção a cada mudança e falhar se ele trouxer endereço `http` ou `localhost`, sistemas no mesmo site do Hub, ConfigMaps do gateway e do admin com endereços diferentes, host do Ingress sem TLS, imagem `dev` ou `latest`, recursos de desenvolvimento, gateway sem a chave do OpenFGA ou sem PodDisruptionBudget.

#### Scenario: Sistemas no mesmo site do Hub
- **WHEN** alguém troca o endereço dos sistemas para `https://{rota}.sistemas.empresa.example`, sob o site do Hub
- **THEN** a verificação falha e diz que os sistemas precisam de outro site
