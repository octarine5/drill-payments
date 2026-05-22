# Local kind deploy for payments.
# Brings up Postgres + Redis, runs migrations, then starts the app.
# Quick start: make all && make port-forward → curl http://localhost:8080/health

PROJECT     := payments
IMAGE       := payments:dev
CLUSTER     ?= sysdesign
NAMESPACE   ?= default
K8S         := k8s
KUBECTL     := kubectl -n $(NAMESPACE)

.PHONY: help cluster build load apply wait status logs port-forward clean teardown all

help: ## Show targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

cluster: ## Create local kind cluster (idempotent)
	@kind get clusters 2>/dev/null | grep -qx $(CLUSTER) || kind create cluster --name $(CLUSTER)

build: ## docker build the app image
	docker build -t $(IMAGE) .

load: build ## Load image into kind nodes
	kind load docker-image $(IMAGE) --name $(CLUSTER)

apply: ## Apply manifests in dep order (config → deps → migrations → app)
	kubectl apply -f $(K8S)/configmap.yaml
	kubectl apply -f $(K8S)/secret.yaml
	kubectl apply -f $(K8S)/postgres.yaml
	kubectl apply -f $(K8S)/redis.yaml
	$(KUBECTL) rollout status statefulset/postgres --timeout=300s
	$(KUBECTL) rollout status statefulset/redis --timeout=180s
	kubectl apply -f $(K8S)/migrations-job.yaml
	$(KUBECTL) wait --for=condition=complete --timeout=300s job/payments-migrate
	kubectl apply -f $(K8S)/service.yaml
	kubectl apply -f $(K8S)/deployment.yaml

wait: ## Wait for the app rollout
	$(KUBECTL) rollout status deployment/$(PROJECT) --timeout=180s

status: ## Show all resources
	$(KUBECTL) get all,pvc,job

logs: ## Tail app logs
	$(KUBECTL) logs deployment/$(PROJECT) --tail=200 -f

port-forward: ## Forward Service to localhost:8080
	$(KUBECTL) port-forward svc/$(PROJECT) 8080:80

clean: ## Delete project resources (incl. the migrations Job)
	kubectl delete -f $(K8S)/ --ignore-not-found

teardown: ## Destroy the kind cluster
	kind delete cluster --name $(CLUSTER)

all: cluster load apply wait ## End-to-end: cluster + image + apply + wait
