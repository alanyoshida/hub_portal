# Contract with the Hub. hub-dev-gateway and hub-conformance come from the Hub
# repository (make tools) or its images; point to them if not in PATH.
HUB_DEV_GATEWAY ?= hub-dev-gateway
HUB_CONFORMANCE ?= hub-conformance

.PHONY: dev conformance model-test pipeline

dev: ## Hub local na frente do sistema (http://localhost:18400)
	$(HUB_DEV_GATEWAY) -config hub/hub-dev.yaml

conformance: ## Verifica o contrato com o sistema rodando
	HUB_CONFORMANCE=$(HUB_CONFORMANCE) ./hub/pipeline.sh conformance

model-test: ## Testa o modelo de permissões
	./hub/pipeline.sh model-test

pipeline: ## Passo de pipeline completo: testes, conformidade, registro e publicação
	HUB_CONFORMANCE=$(HUB_CONFORMANCE) ./hub/pipeline.sh all
