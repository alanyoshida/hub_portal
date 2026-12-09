COMPOSE := docker compose -f deploy/local/compose.yaml
DEV_ENV := deploy/local/dev.env

.PHONY: up down reset build web tools tool-images lint test e2e migrate keys run-gateway run-admin kind-up kind-down example-test kind-example

ACTIONLINT_IMAGE := rhysd/actionlint:1.7.12
OPENSPEC := $(shell command -v openspec 2>/dev/null || echo npx -y @fission-ai/openspec@1.15.0)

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

tools: ## Compila o emulador local (hub-dev-gateway) e a suíte de conformidade (hub-conformance) em bin/
	go build -o bin/ ./cmd/hub-dev-gateway ./cmd/hub-conformance

tool-images: ## Constrói as imagens hub-dev-gateway:dev e hub-conformance:dev
	docker build --target hub-dev-gateway -t hub-dev-gateway:dev .
	docker build --target hub-conformance -t hub-conformance:dev .

lint: ## Verificações estáticas da CI: gofmt, go vet, actionlint (Hub e template) e specs do OpenSpec
	@unformatted="$$(gofmt -l $$(git ls-files '*.go'))"; \
	  if [ -n "$$unformatted" ]; then echo "arquivos Go sem gofmt:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
	go vet -tags e2e ./e2e/...
	docker run --rm -v "$(CURDIR):/repo" -w /repo $(ACTIONLINT_IMAGE) -no-color
	docker run --rm -v "$(CURDIR):/repo" -w /repo $(ACTIONLINT_IMAGE) -no-color templates/hub-system/.github/workflows/hub.yml
	$(OPENSPEC) validate --specs --no-interactive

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

kind-up: ## Sobe o Hub num cluster kind local (hub-portal) e abre http://localhost:18300
	./scripts/kind-up.sh

kind-down: ## Remove o cluster kind local
	kind delete cluster --name hub-portal

example-test: ## Testes do sistema de exemplo, do seu modelo de permissões e do template com ele
	go test ./examples/...
	./examples/cadastro-pets/hub/pipeline.sh model-test
	./scripts/template-check.sh

kind-example: ## Constrói o sistema de exemplo e o implanta no cluster kind local
	docker build -f examples/cadastro-pets/Dockerfile -t cadastro-pets:dev .
	kind load docker-image --name hub-portal cadastro-pets:dev
	kubectl --context kind-hub-portal apply -f examples/cadastro-pets/deploy/k8s.yaml
	kubectl --context kind-hub-portal -n pets rollout restart deploy/cadastro-pets
	@if kubectl --context kind-hub-portal -n pets get secret cadastro-pets-hub >/dev/null 2>&1; then \
	  kubectl --context kind-hub-portal -n pets rollout status deploy/cadastro-pets --timeout=120s; \
	else \
	  echo "o pod espera a credencial de execução (Secret cadastro-pets-hub): ./scripts/kind-check.sh a emite"; \
	fi
