# Contract with the Hub. The tools are used from PATH when installed
# (go install github.com/alanyoshida/hub_portal/cmd/hub-dev-gateway@main and
# .../cmd/hub-conformance@main); otherwise from the published images.
HUB_TOOLS_VERSION ?= main
HUB_TOOLS_IMAGES ?= ghcr.io/alanyoshida/
HUB_DEV_GATEWAY ?=
HUB_CONFORMANCE ?=
export HUB_TOOLS_VERSION HUB_TOOLS_IMAGES HUB_CONFORMANCE

.PHONY: dev conformance model-test pipeline

dev: ## Hub local na frente do sistema (http://localhost:18400)
	@if [ -n "$(HUB_DEV_GATEWAY)" ]; then \
	  $(HUB_DEV_GATEWAY) -config hub/hub-dev.yaml; \
	elif command -v hub-dev-gateway >/dev/null; then \
	  hub-dev-gateway -config hub/hub-dev.yaml; \
	else \
	  docker run --rm --init --name hub-dev-gateway-$(notdir $(CURDIR)) --network host -v "$(CURDIR)/hub:$(CURDIR)/hub:ro" \
	    $(HUB_TOOLS_IMAGES)hub-dev-gateway:$(HUB_TOOLS_VERSION) -config "$(CURDIR)/hub/hub-dev.yaml"; \
	fi

conformance: ## Verifica o contrato com o sistema rodando
	./hub/pipeline.sh conformance

model-test: ## Testa o modelo de permissões
	./hub/pipeline.sh model-test

pipeline: ## Passo de pipeline completo: testes, conformidade, registro e publicação
	./hub/pipeline.sh all
