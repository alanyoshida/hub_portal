COMPOSE := docker compose -f deploy/local/compose.yaml
DEV_ENV := deploy/local/dev.env

.PHONY: up down reset build web test e2e migrate run-gateway run-admin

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

e2e: ## Testes de ponta a ponta (precisa de `make up`)
	go test -tags e2e -count=1 ./e2e/...

migrate: ## Aplica as migrações no banco local
	set -a && . ./$(DEV_ENV) && set +a && go run ./cmd/admin migrate up

run-gateway:
	set -a && . ./$(DEV_ENV) && set +a && go run ./cmd/gateway

run-admin:
	set -a && . ./$(DEV_ENV) && set +a && go run ./cmd/admin serve
