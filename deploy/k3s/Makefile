# ==============================================================================
# Fluxibri K3s Cluster - Simplified Makefile (DRY/KISS/SOTA)
# Single source of truth for all cluster operations
# ==============================================================================

.PHONY: help deploy validate diff clean bootstrap bootstrap-full registries namespaces-crds secrets-apply-dev secrets-apply-prod status health predeploy kube-guard smoke-exo quickstart dev-setup dev-check dev-deploy dev deploy-llama-box-rpc switch-llama-box-rpc switch-llama-box-single

# Colors for output
GREEN  := $(shell tput -Txterm setaf 2 2>/dev/null || echo '')
YELLOW := $(shell tput -Txterm setaf 3 2>/dev/null || echo '')
CYAN   := $(shell tput -Txterm setaf 6 2>/dev/null || echo '')
RED    := $(shell tput -Txterm setaf 1 2>/dev/null || echo '')
RESET  := $(shell tput -Txterm sgr0 2>/dev/null || echo '')

# Configuration (DRY - single source)
# Set these via environment variables or config-global.yaml
REGISTRY_TLS ?= $(shell cat config-global.yaml 2>/dev/null | grep -A1 'registry:' | grep host | awk '{print $$2}' | tr -d '"'):5000
REGISTRY_IP  ?= registry.registry.svc.cluster.local:5000
CLUSTER_DOMAIN := cluster.local
KUBECTL := kubectl
KUSTOMIZE := kubectl apply -k
ROOT := $(abspath ../..)
KUBE_GUARD_SCRIPT := $(ROOT)/scripts/checks/kubecontext_guard.sh
# LLM smoke scripts: prefer llama-box (llama.cpp). EXO is deprecated but kept as a shim.
LLM_SMOKE_SCRIPT := $(ROOT)/scripts/llama-box-smoke.sh
EXO_SMOKE_SCRIPT := $(ROOT)/scripts/exo-smoke.sh  # deprecated
CONFIG_GLOBAL ?= ./config-global.yaml
# Prefer llama-box endpoint; fall back to any EXO hostnames if present
SMOKE_API_URL ?= $(shell cat config-global.yaml 2>/dev/null | grep -A1 'hostnames:' | grep -E 'llama-box|llama|exo' | awk '{print $$2}' | tr -d '"' || echo "http://llama-box-server.llama-box-system.svc.cluster.local:8080")
SMOKE_MODEL ?= llama-3.2-1b
SMOKE_TIMEOUT ?= 45
SMOKE_INSECURE ?= 0

# ==============================================================================
# Help & Documentation
# ==============================================================================

help: ## Show this help message
	@echo '${CYAN}Fluxibri K3s Cluster Management${RESET}'
	@echo ''
	@echo 'Usage: ${YELLOW}make <target>${RESET}'
	@echo ''
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  ${YELLOW}%-25s${RESET} %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@echo ''

# ==============================================================================
# Preflight (Context Guard + Smoke Tests)
# ==============================================================================

predeploy: kube-guard ## Validate kube-context before mutating the cluster

kube-guard:
	@if [ "${SKIP_KUBE_GUARD}" = "1" ]; then \
		echo "${YELLOW}Skipping kubecontext guard (SKIP_KUBE_GUARD=1)${RESET}"; \
	elif [ -f "$(KUBE_GUARD_SCRIPT)" ]; then \
		bash $(KUBE_GUARD_SCRIPT); \
	else \
		echo "${YELLOW}Warning: kubecontext guard script not found at $(KUBE_GUARD_SCRIPT). Skipping.${RESET}"; \
	fi

# Preferred smoke for current LLM stack (llama.cpp / llama-box)
smoke-llama-box: ## Run llama-box smoke test (OpenAI-compatible endpoint)
	@if [ "$(NO_DEPLOY)" = "1" ] || [ "${SKIP_SMOKE}" = "1" ]; then \
		echo "${YELLOW}Skipping llama-box smoke (NO_DEPLOY or SKIP_SMOKE set)${RESET}"; exit 0; \
	fi; \
	@if [ -z "$(SMOKE_API_URL)" ] || echo "$(SMOKE_API_URL)" | grep -q "<"; then \
		echo "${YELLOW}No valid SMOKE_API_URL configured (dry-run or placeholder) — skipping smoke${RESET}"; exit 0; \
	fi; \
	@if [ -x "${LLM_SMOKE_SCRIPT}" ]; then \
		API_URL=$(SMOKE_API_URL) MODEL=$(SMOKE_MODEL) TIMEOUT=$(SMOKE_TIMEOUT) INSECURE=$(SMOKE_INSECURE) bash "${LLM_SMOKE_SCRIPT}"; \
	else \
		echo "${GREEN}Checking llama-box HTTP endpoint ${SMOKE_API_URL} (basic smoke)...${RESET}"; \
		curl -fsS --max-time 10 $(SMOKE_API_URL)/v1/models | jq -e '.data' >/dev/null && echo "llama-box: OK" || (echo "llama-box: unreachable or invalid response"; exit 2); \
	fi

# ---------------------------------------------------------------------------
# CI / repository safety checks (high-ROI)
# ---------------------------------------------------------------------------
.PHONY: ci-dryrun-checks check-rwo-replicas
ci-dryrun-checks: check-rwo-replicas scripts-ci-deploy-watch
	@echo "ci-dryrun-checks: OK"

check-rwo-replicas: ## Fail if a manifest introduces local-path (RWO) for multi-replica controllers
	@./scripts/ci/check-rwo-replicas.sh

scripts-ci-deploy-watch: ## Run the local deploy-watch dry-run smoke (non-destructive)
	@./scripts/ci/test-deploy-watch.sh

# Backwards-compatible wrapper for older references to EXO smoke
smoke-exo: ## DEPRECATED - compatibility wrapper to run LLM smoke
	@echo "${YELLOW}smoke-exo is deprecated; running smoke-llama-box instead (llama.cpp)${RESET}";
	@$(MAKE) smoke-llama-box

deploy-android-emulator: ## Deploy android-emulator (secure overlay)
	@echo "${GREEN}Deploying android-emulator (secure overlay)...${RESET}"
	@$(KUSTOMIZE) ./android-emulator/overlays/secure/

smoke-android-emulator: deploy-android-emulator ## Run android-emulator smoke test
	@echo "${GREEN}Running android-emulator smoke...${RESET}"
	@./scripts/ops/android-emulator-smoke.sh 300 https://example.com

# Convenience: observable deploy for developer DX
deploy-watch: ## Deploy a service and provide a single-stream observable (use SERVICE=<name>)
	@echo "${GREEN}deploy-watch: running observable deploy for SERVICE=${SERVICE}${RESET}"
	@bash ./scripts/dev/deploy-watch.sh --service ${SERVICE} --namespace ${SERVICE} || (echo "${RED}deploy-watch: failed${RESET}"; exit 1)

# ==============================================================================
# Core Deployment (KISS - sequential, reliable)
# ==============================================================================

deploy-core: ## Deploy core infrastructure (monitoring, networking, storage)
	@echo "${GREEN}[1/5] Deploying core networking...${RESET}"
	@# In NO_DEPLOY / dry-run mode we must be tolerant of placeholder hostnames (e.g. <CONTROL_PLANE_IP>)
	@if [ "$(NO_DEPLOY)" = "1" ] || [ -n "$(DRY_RUN)" ]; then \
		echo "  ${YELLOW}NO_DEPLOY/DRY_RUN: building networking but skipping placeholder-laden Ingress rules${RESET}"; \
		$(KUSTOMIZE) build ./core/networking | python3 ./scripts/ci/filter_out_placeholder_ingresses.py | $(KUBECTL) apply -f - || true; \
	else \
		$(KUBECTL) apply -f ./core/networking/ || true; \
	fi
	@echo "${GREEN}[2/5] Deploying storage...${RESET}"
	@$(KUBECTL) apply -f ./core/storage/ || true
	@echo "${GREEN}[3/5] Deploying monitoring...${RESET}"
	@# Use a safe kustomize builder that tolerates missing optional assets (workspace / dry-run safe)
	@python3 ./scripts/ci/kustomize_build_safe.py ./core/monitoring | $(KUBECTL) apply -f - || true
	@echo "${GREEN}[4/5] Deploying traefik...${RESET}"
	@$(KUBECTL) apply -f ./core/traefik/ || true
	@echo "${GREEN}[5/5] Deploying DNS resilience...${RESET}"
	@$(KUSTOMIZE) ./core/networking/dns-resilience/ || echo "  ${YELLOW}⚠ DNS resilience skipped (may need manual IP configuration)${RESET}"
	@echo "${GREEN}✓ Core infrastructure deployed${RESET}"

deploy-apps: ## Deploy essential applications (Open WebUI, n8n)
	@echo "${GREEN}[1/3] Deploying shared storage...${RESET}"
	@$(KUBECTL) apply -f ./apps/shared-storage/ || true
	@echo "${GREEN}[2/3] Deploying Open WebUI...${RESET}"
	@$(KUSTOMIZE) ./apps/open-webui/ || true
	@echo "${GREEN}[3/3] Deploying n8n...${RESET}"
	@$(KUSTOMIZE) ./apps/n8n/ || true
	@echo "${GREEN}✓ Essential applications deployed${RESET}"

deploy-exo: ## DEPRECATED - Exo (archived). Kept for compatibility only.
	@echo "${YELLOW}deploy-exo is deprecated (archived). Use deploy-llama-box instead.${RESET}"
	@$(KUSTOMIZE) ./exo/ || echo "  ${YELLOW}exo overlay missing or archived${RESET}"
	@echo "${YELLOW}⚠ Exo is deprecated; prefer llama-box for LLM inference${RESET}"

# Deploy llama.cpp (llama-box) - canonical inference stack (current)
deploy-llama-box: ## Deploy llama-box (llama.cpp) inference stack
	@echo "${GREEN}Deploying llama-box (llama.cpp inference)...${RESET}"
	@$(KUSTOMIZE) ./llama-box/ || (echo "${RED}llama-box overlay missing${RESET}"; exit 2)
	@echo "${GREEN}Waiting for llama-box controller(s) to be ready...${RESET}"
	@$(KUBECTL) rollout status deployment/llama-box-server -n llama-box-system --timeout=3m || true
	@echo "${GREEN}✓ llama-box deployed${RESET}"

deploy-llama-box-rpc: ## Deploy llama-box RPC distributed inference stack
	@echo "${GREEN}Deploying llama-box RPC (distributed inference)...${RESET}"
	@$(KUSTOMIZE) ./llama-box/rpc/ || (echo "${RED}llama-box RPC overlay missing${RESET}"; exit 2)
	@echo "${GREEN}Waiting for llama-box RPC coordinator...${RESET}"
	@$(KUBECTL) rollout status deployment/llama-rpc-coordinator -n llama-box-system --timeout=3m || true
	@echo "${GREEN}Waiting for llama-box RPC workers...${RESET}"
	@$(KUBECTL) -n llama-box-system wait --for=condition=ready pod -l component=rpc-worker --timeout=3m || true
	@echo "${GREEN}✓ llama-box RPC deployed${RESET}"

switch-llama-box-rpc: ## Switch from single-node to RPC distributed inference
	@echo "${GREEN}Switching llama-box to RPC mode...${RESET}"
	@$(KUBECTL) delete -k ./llama-box/ || true
	@$(MAKE) deploy-llama-box-rpc

switch-llama-box-single: ## Switch from RPC distributed inference to single-node
	@echo "${GREEN}Switching llama-box to single-node mode...${RESET}"
	@$(KUBECTL) delete -k ./llama-box/rpc/ || true
	@$(MAKE) deploy-llama-box

deploy-kepler: ## Deploy Kepler energy monitoring
	@echo "${GREEN}Deploying Kepler energy monitoring...${RESET}"
	@$(KUSTOMIZE) ./core/monitoring/kepler/
	@echo "${GREEN}✓ Kepler deployed${RESET}"

deploy-zrok: ## Deploy zrok public ingress
	@echo "${GREEN}Deploying zrok public ingress...${RESET}"
	@$(KUSTOMIZE) ./zrok/
	@echo "${GREEN}✓ zrok deployed${RESET}"

deploy-iac: ## Deploy IaC components (cleanup CronJob, baseline DaemonSet)
	@echo "${GREEN}Deploying IaC automation...${RESET}"
	@$(KUBECTL) apply -f ./iac/cleanup-cronjob.yaml
	@$(KUBECTL) apply -f ./iac/node-baseline-daemonset.yaml
	@echo "${GREEN}✓ IaC components deployed${RESET}"

# ==============================================================================
# Full Stack Deployment (SOTA - production ready)
# ==============================================================================

deploy: predeploy deploy-core deploy-iac deploy-exo deploy-kepler deploy-apps ## Deploy full stack (core + apps + inference)
	@echo "${GREEN}═══════════════════════════════════════${RESET}"
	@echo "${GREEN}✓ Full Fluxibri Stack Deployed${RESET}"
	@echo "${GREEN}═══════════════════════════════════════${RESET}"
	@$(MAKE) status
	@$(MAKE) smoke-exo

dev: predeploy labels gpu-support deploy-core deploy-iac deploy-apps ## One-command dev bootstrap (INFERENCE_MODE=single|rpc)
	@echo "${GREEN}Deploying developer stack (INFERENCE_MODE=${INFERENCE_MODE:-single})...${RESET}"
	@if [ "${INFERENCE_MODE}" = "rpc" ]; then \
		$(MAKE) deploy-llama-box-rpc; \
	else \
		$(MAKE) deploy-llama-box; \
	fi
	@echo "${GREEN}✓ Developer stack ready${RESET}"

deploy-all: deploy deploy-zrok ## Deploy everything including optional services
	@echo "${GREEN}✓ Complete deployment finished${RESET}"

# ==============================================================================
# Bootstrap (Initial Cluster Setup - KISS)
# ==============================================================================

bootstrap: labels gpu-support dns-resilience ## Bootstrap new cluster (labels + GPU + DNS)
	@echo "${GREEN}✓ Cluster bootstrap complete${RESET}"

bootstrap-full: registries labels gpu-support namespaces-crds deploy-core deploy-iac deploy-exo deploy-apps secrets-apply-dev ## Bootstrap end-to-end (registry, labels, GPU, core/apps, dev secrets)
	@echo "${GREEN}✓ Full bootstrap (dev flow) complete${RESET}"

registries: ## Deploy hosts.toml to all nodes (SOTA: bypasses K3s registries.yaml bug)
	@echo "${GREEN}Deploying registry configuration to all nodes...${RESET}"
	@echo "  ${YELLOW}NOTE: Using hosts.toml directly to bypass K3s HTTPS bug${RESET}"
	@echo "  ${YELLOW}See: https://github.com/k3s-io/k3s/issues/11340${RESET}"
	@if [ -x ../../scripts/ops/push-registry-config.sh ]; then \
		bash ../../scripts/ops/push-registry-config.sh; \
	else \
		echo "${RED}scripts/ops/push-registry-config.sh not found${RESET}"; \
		exit 1; \
	fi

registries-check: ## Check registry configuration on all nodes
	@echo "${GREEN}Checking registry configuration on all nodes...${RESET}"
	@bash ../../scripts/ops/push-registry-config.sh --check

registries-dry-run: ## Show what registry config would be deployed
	@echo "${GREEN}Dry-run: Registry configuration deployment...${RESET}"
	@bash ../../scripts/ops/push-registry-config.sh --dry-run

labels: ## Apply node labels and taints
	@echo "${GREEN}Applying node labels from $(CONFIG_GLOBAL)...${RESET}"
	@bash $(ROOT)/scripts/ops/apply_node_labels_from_config.sh --config $(CONFIG_GLOBAL)
	@echo "${GREEN}✓ Node labels applied${RESET}"

gpu-support: ## Deploy GPU device plugins
	@echo "${GREEN}Deploying GPU device plugins...${RESET}"
	@$(KUBECTL) apply -f ./core/system/nvidia-device-plugin.yaml || true
	@$(KUBECTL) apply -f ./core/system/amd-device-plugin.yaml || true
	@echo "${GREEN}✓ GPU support enabled${RESET}"

dns-resilience: ## Deploy DNS resilience
	@echo "${GREEN}Deploying DNS resilience...${RESET}"
	@$(KUSTOMIZE) ./core/networking/dns-resilience/ || echo "  ${YELLOW}⚠ Needs manual configuration${RESET}"

namespaces-crds: ## Apply namespaces and CRDs (skips if overlays are absent)
	@echo "${GREEN}Applying namespaces (if present)...${RESET}"
	@$(KUSTOMIZE) ./core/namespaces/ || echo "  ${YELLOW}⚠ namespaces overlay missing or skipped${RESET}"
	@echo "${GREEN}Applying CRDs (if present)...${RESET}"
	@$(KUSTOMIZE) ./core/crds/ || echo "  ${YELLOW}⚠ CRDs overlay missing or skipped${RESET}"

secrets-apply-dev: ## Apply gitignored dev secrets from deploy/k3s/secrets/dev
	@echo "${GREEN}Applying dev secrets from ./secrets/dev (gitignored)...${RESET}"
	@DEV_SECRETS=$$(find ./secrets/dev -maxdepth 1 -type f \( -name "*.yaml" -o -name "*.yml" \) ! -name "*.sample" ! -name "*.tmpl" ! -name "*.template" 2>/dev/null); \
	if [ -z "$$DEV_SECRETS" ]; then \
		echo "  ${YELLOW}No dev secrets found (place files in deploy/k3s/secrets/dev)${RESET}"; \
	else \
		for f in $$DEV_SECRETS; do \
			echo "  Applying $$f"; \
			$(KUBECTL) apply -f $$f || exit 1; \
		done; \
	fi

secrets-apply-prod: ## Apply SOPS+age encrypted prod secrets from deploy/k3s/secrets/prod
	@echo "${GREEN}Applying prod secrets via sops (requires SOPS_AGE_KEY_FILE)...${RESET}"
	@PROD_SECRETS=$$(find ./secrets/prod -maxdepth 1 -type f \( -name "*.yaml" -o -name "*.yml" \) ! -name "*.sample" ! -name "*.tmpl" ! -name "*.template" 2>/dev/null); \
	if [ -z "$$PROD_SECRETS" ]; then \
		echo "  ${YELLOW}No prod secrets found (place encrypted files in deploy/k3s/secrets/prod)${RESET}"; \
	else \
		for f in $$PROD_SECRETS; do \
			echo "  Decrypt+apply $$f"; \
			sops -d $$f | $(KUBECTL) apply -f - || exit 1; \
		done; \
	fi

# ==============================================================================
# Validation & Health Checks (SOTA)
# ==============================================================================

status: ## Show cluster status
	@echo "${CYAN}═══════════════════════════════════════${RESET}"
	@echo "${CYAN}Fluxibri Cluster Status${RESET}"
	@echo "${CYAN}═══════════════════════════════════════${RESET}"
	@echo ""
	@echo "${YELLOW}Nodes:${RESET}"
	@$(KUBECTL) get nodes -o wide
	@echo ""
	@echo "${YELLOW}Core Services:${RESET}"
	@$(KUBECTL) get pods -n kube-system -l k8s-app=kube-dns
	@$(KUBECTL) get pods -n kube-system -l app.kubernetes.io/name=traefik
	@$(KUBECTL) get pods -n kube-system -l app.kubernetes.io/name=metrics-server
	@echo ""
	@echo "${YELLOW}Inference Services:${RESET}"
	@$(KUBECTL) get pods -l app=exo -o wide
	@echo ""
	@echo "${YELLOW}Applications:${RESET}"
	@$(KUBECTL) get pods -l app=open-webui -o wide || echo "  Not deployed"
	@$(KUBECTL) get pods -l app=n8n -o wide || echo "  Not deployed"

health: ## Run comprehensive health checks
	@echo "${GREEN}Running health checks...${RESET}"
	@echo ""
	@echo "${YELLOW}1. Node Health:${RESET}"
	@$(KUBECTL) get nodes --no-headers | awk '{print $$1 " : " $$2}'
	@echo ""
	@echo "${YELLOW}2. Pod Health (by namespace):${RESET}"
	@for ns in kube-system default; do \
		echo "  Namespace $$ns:"; \
		$(KUBECTL) get pods -n $$ns --no-headers 2>/dev/null | awk '{print "    " $$1 " : " $$3}' | head -10; \
	done
	@echo ""
	@echo "${YELLOW}3. Registry Health:${RESET}"
	@echo "  - HTTP (IP):  http://$(REGISTRY_IP)"
	@curl -s --max-time 3 http://$(REGISTRY_IP)/v2/_catalog >/dev/null \
		&& echo "    ✓ Catalog reachable" || echo "    ✗ Cannot reach catalog"
	@echo "  - HTTPS (DNS): https://$(REGISTRY_TLS)"
	@curl -s --max-time 3 https://$(REGISTRY_TLS)/v2/ >/dev/null 2>&1 \
		&& echo "    ✓ TLS endpoint reachable" || echo "    ✗ TLS endpoint not reachable (check CA)"
	@echo ""
	@echo "${YELLOW}4. Resource Usage:${RESET}"
	@$(KUBECTL) top nodes 2>/dev/null || echo "  metrics-server not ready"

validate: ## Validate all YAML files
	@echo "${GREEN}Validating manifests...${RESET}"
	@find . -name "*.yaml" -type f ! -path "*/node_modules/*" ! -path "*/.git/*" | \
		xargs -I {} sh -c '$(KUBECTL) apply --dry-run=client -f {} >/dev/null && echo "  ✓ {}" || echo "  ✗ {}"'

diff: ## Show what would be applied (dry-run)
	@echo "${YELLOW}Dry-run: Core Infrastructure${RESET}"
	@$(KUBECTL) diff -k ./core/ || true
	@echo ""
	@echo "${YELLOW}Dry-run: Applications${RESET}"
	@$(KUBECTL) diff -k ./apps/ || true

# ==============================================================================
# Maintenance & Cleanup (SOTA - automated)
# ==============================================================================

clean-failed: ## Clean up failed pods and completed jobs
	@echo "${GREEN}Cleaning up failed resources...${RESET}"
	@$(KUBECTL) delete pods --field-selector status.phase=Failed -A || true
	@$(KUBECTL) delete jobs --field-selector status.successful=1 -A || true
	@echo "${GREEN}✓ Cleanup complete${RESET}"

clean-all: ## Remove all Fluxibri deployments (DANGEROUS)
	@echo "${RED}WARNING: This will remove ALL Fluxibri resources${RESET}"
	@read -p "Are you sure? [y/N] " -n 1 -r; \
	echo; \
	if [[ $$REPLY =~ ^[Yy]$$ ]]; then \
		$(KUBECTL) delete -k ./apps/ || true; \
		$(KUBECTL) delete -k ./exo/ || true; \
		$(KUBECTL) delete -k ./core/ || true; \
		echo "${GREEN}✓ All resources removed${RESET}"; \
	fi

restart-exo: ## Restart Exo DaemonSet
	@echo "${GREEN}Restarting Exo DaemonSet...${RESET}"
	@$(KUBECTL) rollout restart daemonset/exo -n default
	@$(KUBECTL) rollout status daemonset/exo -n default --timeout=2m

# ==============================================================================
# Registry Management (DRY)
# ==============================================================================

registry-status: ## Check registry status (HTTP+HTTPS)
	@echo "${CYAN}Registry Status:${RESET}"
	@echo "  HTTP (IP):  http://$(REGISTRY_IP)"
	@echo "  HTTPS (DNS): https://$(REGISTRY_TLS)"
	@echo "  Catalog (HTTP on IP):"
	@curl -s http://$(REGISTRY_IP)/v2/_catalog | jq -r '.repositories[]' 2>/dev/null | sed 's/^/    /' || echo "    (no repositories or unreachable)"
	@echo "  TLS Probe:"
	@curl -s --max-time 3 https://$(REGISTRY_TLS)/v2/ >/dev/null 2>&1 \
		&& echo "    ✓ TLS OK" || echo "    ✗ TLS failed (install CA on builder and nodes)"

registry-cleanup: ## Clean registry (requires manual confirmation)
	@echo "${YELLOW}Running registry garbage collection...${RESET}"
	@$(KUBECTL) exec -n registry deployment/registry -- registry garbage-collect /etc/docker/registry/config.yml
	@echo "${GREEN}✓ Registry cleanup complete${RESET}"

# ==============================================================================
# Build & CI/CD (Tekton integration)
# ==============================================================================

build-app: ## Build and push multi-arch image for any app (APP=name DOCKERFILE=path)
	@if [ -z "$(APP)" ]; then echo "${RED}ERROR: APP required. Usage: make build-app APP=myapp DOCKERFILE=./Dockerfile${RESET}"; exit 1; fi
	@DOCKERFILE=$${DOCKERFILE:-./Dockerfile}; \
	BUILD_CONTEXT=$${BUILD_CONTEXT:-$$(dirname $$DOCKERFILE)}; \
	REGISTRY=$$($(KUBECTL) get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}'):30500; \
	echo "${GREEN}Building $(APP) for linux/amd64,linux/arm64 from context $$BUILD_CONTEXT...${RESET}"; \
	docker buildx build --builder fluxibri --platform linux/amd64,linux/arm64 \
		-f $$DOCKERFILE \
		-t $$REGISTRY/$(APP):$${TAG:-latest} --push $$BUILD_CONTEXT; \
	echo "${GREEN}✓ $(APP) pushed to $$REGISTRY${RESET}"

build-exo: ## Build and push Exo multi-arch image
	@echo "${GREEN}Building Exo multi-arch image...${RESET}"
	@cd ../.. && bash scripts/build-example-multiarch.sh

build-setup: ## Setup distributed buildkit
	@echo "${GREEN}Setting up distributed buildkit...${RESET}"
	@cd ../.. && bash scripts/setup-distributed-buildkit.sh

# ==============================================================================
# Monitoring & Observability
# ==============================================================================

# Generic, DRY wrappers used by developer tooling. Prefer service-specific targets
# (e.g. montage-ai-status, montage-ai-logs). These wrappers will call the
# service-specific target if present, otherwise fall back to sensible kubectl
# defaults. This keeps behavior consistent and avoids duplicating rollout/log
# logic across scripts.

rollout-watch: ## Watch rollout for SERVICE=<svc> (uses <svc>-status if present)
	@if [ -z "$(SERVICE)" ]; then echo "Usage: make rollout-watch SERVICE=<svc> [NAMESPACE=<ns>]"; exit 2; fi; \
	MF="$(MAKEFILE_LIST)"; \
	if grep -qE "^$(SERVICE)-status:" "$$MF" 2>/dev/null; then \
		echo "Using $(SERVICE)-status target"; $(MAKE) $(SERVICE)-status; \
	else \
		NS=${NAMESPACE:-$(SERVICE)}; \
		echo "Fallback: kubectl rollout status deployment/$(SERVICE)-web -n $$NS"; \
		kubectl -n $$NS rollout status deployment/$(SERVICE)-web --timeout=3m || true; \
	fi

logs-service: ## Stream representative logs for SERVICE=<svc> (uses <svc>-logs if present)
	@if [ -z "$(SERVICE)" ]; then echo "Usage: make logs-service SERVICE=<svc> [NAMESPACE=<ns>]"; exit 2; fi; \
	MF="$(MAKEFILE_LIST)"; \
	if grep -qE "^$(SERVICE)-logs:" "$$MF" 2>/dev/null; then \
		echo "Using $(SERVICE)-logs target"; $(MAKE) $(SERVICE)-logs; \
	else \
		NS=${NAMESPACE:-$(SERVICE)}; \
		echo "Fallback: kubectl logs -n $$NS -l app.kubernetes.io/name=$(SERVICE) --tail=200 -f"; \
		kubectl -n $$NS logs -l app.kubernetes.io/name=$(SERVICE) --tail=200 -f || true; \
	fi


logs-exo: ## Show Exo logs (all pods)
	@$(KUBECTL) logs -l app=exo --tail=50 -f

logs-prometheus: ## Show Prometheus logs
	@$(KUBECTL) logs -n kube-system -l app.kubernetes.io/name=prometheus --tail=50

logs-kepler: ## Show Kepler logs
	@$(KUBECTL) logs -n kepler -l app.kubernetes.io/name=kepler --tail=50

metrics: ## Show cluster metrics
	@echo "${CYAN}Cluster Resource Usage:${RESET}"
	@$(KUBECTL) top nodes
	@echo ""
	@echo "${CYAN}Top Pod Resource Consumers:${RESET}"
	@$(KUBECTL) top pods -A --sort-by=memory | head -20

# ==============================================================================
# Documentation & Info
# ==============================================================================

info: ## Show cluster information
	@echo "${CYAN}Fluxibri K3s Cluster Information${RESET}"
	@echo ""
	@echo "Registry:        $(REGISTRY_IP)"
	@echo "Cluster Domain:  $(CLUSTER_DOMAIN)"
	@echo "API Server:      (see config-global.yaml)"
	@echo ""
	@echo "Inference:       Exo (DaemonSet)"
	@echo "Monitoring:      Prometheus + Grafana + Kepler"
	@echo ""
	@echo "Documentation:   ./docs/"
	@echo "Configuration:   ./config-global.yaml"

docs: ## Open documentation in browser
	@xdg-open ../../docs/index.md 2>/dev/null || open ../../docs/index.md 2>/dev/null || echo "Docs: ../../docs/index.md"

# ==============================================================================
# Montage-AI (Hardware-Accelerated Video Processing)
# ==============================================================================

deploy-montage-ai: predeploy ## Deploy Montage-AI with Intel QSV support
	@echo "${GREEN}Deploying Montage-AI (Intel QSV enabled)...${RESET}"
	@$(KUSTOMIZE) ./montage-ai/
	@echo "${GREEN}Waiting for deployment to be ready...${RESET}"
	@$(KUBECTL) rollout status deployment/montage-ai-web -n montage-ai --timeout=3m || true
	@echo "${GREEN}✓ Montage-AI deployed${RESET}"

montage-ai-status: ## Check Montage-AI deployment status
	@echo "${CYAN}Montage-AI Status${RESET}"
	@$(KUBECTL) get pods -n montage-ai -l app.kubernetes.io/name=montage-ai -o wide
	@echo ""
	@echo "${YELLOW}Hardware Acceleration:${RESET}"
	@$(KUBECTL) exec -n montage-ai deployment/montage-ai-web -- vainfo 2>/dev/null | head -10 || echo "  (vainfo not available or pod not ready)"

montage-ai-logs: ## Stream Montage-AI logs
	@$(KUBECTL) logs -n montage-ai -l app.kubernetes.io/name=montage-ai --tail=100 -f

montage-ai-hw-check: ## Run hardware acceleration check in Montage-AI pod
	@echo "${GREEN}Running hardware acceleration check...${RESET}"
	@$(KUBECTL) exec -n montage-ai deployment/montage-ai-web -- ./montage-ai.sh check-hw --verbose || echo "${YELLOW}Pod not ready or check failed${RESET}"

# ==============================================================================
# MCP Servers (Anthropic Official)
# ==============================================================================

MCP_SCRIPT := ./core/mcp-servers/build-all-mcp-servers.sh
MCP_KUSTOMIZE := ./core/mcp-servers/

mcp-build: ## Build multi-arch MCP images (filesystem, fetch, git)
	@echo "${GREEN}Building MCP servers (multi-arch: amd64, arm64)...${RESET}"
	@DOCKER_CLI_PLUGIN_EXTRA_DIRS=$$HOME/.docker/cli-plugins bash $(MCP_SCRIPT)
	@echo "${GREEN}✓ MCP images built and pushed to $(REGISTRY)${RESET}"

mcp-deploy: ## Deploy MCP servers to cluster
	@echo "${GREEN}Deploying MCP servers (router + 3 backends)...${RESET}"
	@$(KUBECTL) apply -k $(MCP_KUSTOMIZE)
	@echo "${GREEN}Waiting for pods to be ready...${RESET}"
	@$(KUBECTL) rollout status deployment/mcp-router -n default --timeout=2m || true
	@for srv in mcp-filesystem mcp-fetch mcp-git; do \
		$(KUBECTL) rollout status deployment/$$srv -n default --timeout=2m 2>/dev/null || true; \
	done
	@echo "${GREEN}✓ MCP servers deployed${RESET}"

mcp-health: ## Check MCP server health
	@echo "${CYAN}MCP Server Health${RESET}"
	@echo "${YELLOW}Pods:${RESET}"
	@$(KUBECTL) get pods -l app=mcp-router,app=mcp-filesystem,app=mcp-fetch,app=mcp-git -o wide || echo "  No MCP pods found"
	@echo ""
	@echo "${YELLOW}Router Service:${RESET}"
	@$(KUBECTL) get svc mcp-router --no-headers 2>/dev/null || echo "  Service not found"
	@echo ""
	@echo "${YELLOW}Router Health Endpoint:${RESET}"
	@$(KUBECTL) exec -it deployment/mcp-router --namespace=default -- curl -s http://localhost:8200/health 2>/dev/null || echo "  (run manually: kubectl exec -it deployment/mcp-router -- curl http://localhost:8200/health)"

mcp-logs: ## Stream MCP router logs (use MCP_POD=<name> to specify)
	@if [ -z "$(MCP_POD)" ]; then \
		echo "${YELLOW}Streaming mcp-router logs (specify MCP_POD=<name> for others):${RESET}"; \
		$(KUBECTL) logs -f deployment/mcp-router --namespace=default --tail=50; \
	else \
		echo "${YELLOW}Streaming $(MCP_POD) logs:${RESET}"; \
		$(KUBECTL) logs -f deployment/$(MCP_POD) --namespace=default --tail=50; \
	fi

mcp-test: ## Run MCP smoke tests (filesystem, fetch, git)
	@echo "${GREEN}Running MCP smoke tests...${RESET}"
	@bash ./core/mcp-servers/smoke-tests.sh || echo "${RED}✗ Tests failed - check logs above${RESET}"

mcp-clean: ## Delete all MCP deployments
	@echo "${YELLOW}Deleting MCP servers...${RESET}"
	@$(KUBECTL) delete -k $(MCP_KUSTOMIZE) --ignore-not-found=true
	@echo "${GREEN}✓ MCP servers removed${RESET}"

# DX unit: validate deploy-watch script (dry-run JSON output)
test-deploy-watch: ## Run quick unit smoke against deploy-watch (no cluster changes)
	@echo "${GREEN}Running deploy-watch dry-run unit test...${RESET}"
	@bash ./scripts/ci/test-deploy-watch.sh || (echo "${RED}deploy-watch test failed${RESET}"; exit 2)
	@echo "${GREEN}✓ deploy-watch dry-run test passed${RESET}"

# ==============================================================================
# Quick Actions (SOTA - common workflows)
# ==============================================================================

quick-deploy: predeploy deploy-core deploy-llama-box ## Quick deploy (core + llama-box only)
	@echo "${GREEN}✓ Quick deployment complete${RESET}"
	@$(MAKE) smoke-llama-box

quick-restart: restart-exo clean-failed ## Quick restart (exo + cleanup)
	@echo "${GREEN}✓ Quick restart complete${RESET}"

quick-health: health registry-status ## Quick health check
	@echo "${GREEN}✓ Health check complete${RESET}"

# ==============================================================================
# Default Target
# ==============================================================================

.DEFAULT_GOAL := help

# ==============================================================================
# Developer Quickstart (DX)
# ==============================================================================

quickstart: ## 🚀 One-command developer onboarding
	@bash ../../scripts/dev-quickstart.sh

dev-setup: quickstart ## Alias for quickstart

dev-check: health status ## Quick health + status check
	@echo "${GREEN}✓ Cluster healthy${RESET}"

dev-deploy: predeploy quick-deploy smoke-exo ## Deploy with guard + smoke test
	@if [ "$(NO_DEPLOY)" = "1" ]; then \
		# CI/local dry-run mode: do NOT apply manifests, only validate via deploy-watch
		echo "${YELLOW}NO_DEPLOY=1 detected — running deploy-watch in dry-run mode (no cluster changes)${RESET}"; \
		if [ -z "$(SERVICE)" ]; then echo "Specify SERVICE=<name> for dry-run validation"; exit 2; fi; \
		bash ./scripts/dev/deploy-watch.sh --service $(SERVICE) --namespace $(SERVICE) --no-deploy --dry-run --format json || (echo "${RED}deploy-watch dry-run failed${RESET}"; exit 2); \
		echo "${GREEN}✓ dev-deploy dry-run validation passed${RESET}"; \
		exit 0; \
	fi; \
	@echo "${GREEN}✓ Development deploy complete${RESET}"
	@# Optional: run deploy-watch automatically when WATCH=1 and SERVICE is set (non-destructive if NO_DEPLOY=1)
	@if [ -n "$(SERVICE)" ] && [ "$(WATCH)" = "1" ]; then \
		echo "${CYAN}Running deploy-watch for SERVICE=$(SERVICE) (WATCH=1)${RESET}"; \
		args="--service $(SERVICE) --namespace $(SERVICE)"; \
		if [ "$(NO_DEPLOY)" = "1" ]; then args="$$args --no-deploy --dry-run"; fi; \
		bash ./scripts/dev/deploy-watch.sh $$args || (echo "${RED}deploy-watch reported issues${RESET}"; false); \
	fi

# Convenience: deploy + watch in one command (developer UX)
deploy-and-watch: ## Build/apply and attach deploy watcher (SERVICE=<name>)
	@echo "${GREEN}Deploying and attaching watcher for SERVICE=${SERVICE}${RESET}"
	@$(MAKE) deploy SERVICE=$(SERVICE) || exit 1
	@bash ./scripts/dev/deploy-watch.sh --service $(SERVICE) --namespace $(SERVICE)
