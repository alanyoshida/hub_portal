COMPOSE := docker compose -f deploy/local/compose.yaml
DEV_ENV := deploy/local/dev.env

.PHONY: up down reset build web test e2e migrate keys run-gateway run-admin

up: ## Sobe Postgres e Keycloak e espera ficarem saudáveis
	$(COMPOSE) up -d --wait

down: ## Para o ambiente local, mantendo os dados
	$(COMPOSE) down

reset: ## Para o ambiente local e apaga os dados
	$(COMPOSE) down -v

build: web ## Compila os dois serviços e a aplicação web
	go build -o bin/ ./cmd/...

web:
	cd web && npm ci && npm run build

test: ## Testes de unidade e integração (precisa de `make up`)
	go test ./...

e2e: ## Testes de ponta a ponta: sobe gateway e admin e roda os testes (precisa de `make up`)
	./scripts/e2e.sh

migrate: ## Aplica as migrações no banco local
	set -a && . ./$(DEV_ENV) && set +a && go run ./cmd/admin migrate up

keys: deploy/local/dev-signing-key.pem ## Gera a chave de assinatura de desenvolvimento

deploy/local/dev-signing-key.pem:
	umask 077 && go run ./cmd/gateway genkey > $@

run-gateway: keys
	set -a && . ./$(DEV_ENV) && set +a && go run ./cmd/gateway

run-admin:
	set -a && . ./$(DEV_ENV) && set +a && go run ./cmd/admin serve
