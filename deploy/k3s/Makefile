# ==============================================================================
# Fluxibri K3s Cluster - Simplified Makefile (DRY/KISS/SOTA)
# Single source of truth for all cluster operations
# ==============================================================================

# --- .PHONY declarations (grouped by function) ---
.PHONY: help info docs
.PHONY: predeploy kube-guard labels gpu-support dns-resilience
.PHONY: deploy deploy-all deploy-core deploy-apps deploy-iac
.PHONY: deploy-monitoring monitoring-node-exporter-harden monitoring-node-exporter-harden-check
.PHONY: deploy-llama deploy-llama-eco deploy-llama-perf deploy-llama-dist deploy-llama-box
.PHONY: deploy-llama-box-rpc switch-llama-box-rpc switch-llama-box-single
.PHONY: deploy-kepler deploy-zrok deploy-and-watch deploy-watch
.PHONY: bootstrap bootstrap-full registries registries-check registries-dry-run
.PHONY: namespaces-crds install-keda install-jobset
.PHONY: secrets-apply-dev secrets-apply-prod
.PHONY: status health ai-health cluster-doctor get-url audit benchmark validate diff metrics
.PHONY: smoke-llama-box smoke-android-emulator test-deploy-watch
.PHONY: clean-failed clean-all restart-llama-box
.PHONY: registry-status registry-cleanup
.PHONY: build-app build-setup rollout-watch logs-service logs-prometheus logs-kepler
.PHONY: mcp-build mcp-deploy mcp-health mcp-logs mcp-test mcp-clean
.PHONY: quick-deploy quick-restart quick-health quickstart dev dev-setup dev-check dev-deploy
.PHONY: reconcile-config onboard-node storage-optimize storage-optimize-check
.PHONY: deploy-cognee undeploy-cognee
.PHONY: openwebui-ux-check openwebui-ux-sync

# Colors for output
GREEN  := $(shell tput -Txterm setaf 2 2>/dev/null || echo '')
YELLOW := $(shell tput -Txterm setaf 3 2>/dev/null || echo '')
CYAN   := $(shell tput -Txterm setaf 6 2>/dev/null || echo '')
RED    := $(shell tput -Txterm setaf 1 2>/dev/null || echo '')
RESET  := $(shell tput -Txterm sgr0 2>/dev/null || echo '')

# Configuration (DRY - single source)
# Set these via environment variables or config-global.yaml
REGISTRY_HOST ?= $(shell cat config-global.yaml 2>/dev/null | grep -A1 'registry:' | grep 'host:' | awk '{print $$2}' | tr -d '"')
REGISTRY_PORT ?= $(shell cat config-global.yaml 2>/dev/null | grep -A2 'registry:' | grep 'port:' | awk '{print $$2}' | tr -d '"' || echo "30500")
REGISTRY_URL  ?= $(shell cat config-global.yaml 2>/dev/null | grep -A3 'registry:' | grep 'url:' | awk '{print $$2}' | tr -d '"' || echo "registry.registry.svc.cluster.local:5000")
REGISTRY_TLS ?= $(REGISTRY_HOST):$(REGISTRY_PORT)
REGISTRY_IP  ?= $(REGISTRY_URL)
NFS_SERVER ?= $(shell cat config-global.yaml 2>/dev/null | grep -A2 'nfs:' | grep -A1 'main:' | grep server | awk '{print $$2}' | tr -d '"')
CONTROL_PLANE_IP ?= $(shell cat config-global.yaml 2>/dev/null | grep -A1 'controlPlane:' | grep host | awk '{print $$2}' | tr -d '"')
CLUSTER_DOMAIN := cluster.local
KUBECTL := kubectl
KUSTOMIZE := kubectl apply -k
ROOT := $(abspath ../..)
KUBE_GUARD_SCRIPT := $(ROOT)/scripts/checks/kubecontext_guard.sh
LLM_SMOKE_SCRIPT := $(ROOT)/scripts/llama-box-smoke.sh
CONFIG_GLOBAL ?= ./config-global.yaml
SMOKE_API_URL ?= $(shell cat config-global.yaml 2>/dev/null | grep -A1 'hostnames:' | grep -E 'llama-box|llama' | awk '{print $$2}' | tr -d '"' || echo "http://llama-box-server.llama-box-system.svc.cluster.local:8080")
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
	@echo "${GREEN}[1/7] Deploying security hardening...${RESET}"
	@$(KUSTOMIZE) ./security/ || true
	@echo "${GREEN}[2/7] Deploying core networking...${RESET}"
	@# In NO_DEPLOY / dry-run mode we must be tolerant of placeholder hostnames (e.g. <CONTROL_PLANE_IP>)
	@if [ "$(NO_DEPLOY)" = "1" ] || [ -n "$(DRY_RUN)" ]; then \
		echo "  ${YELLOW}NO_DEPLOY/DRY_RUN: building networking but skipping placeholder-laden Ingress rules${RESET}"; \
		kubectl kustomize ./core/networking | python3 $(ROOT)/scripts/ci/filter_out_placeholder_ingresses.py | $(KUBECTL) apply -f - || true; \
	else \
		$(KUBECTL) apply -f ./core/networking/ || true; \
	fi
	@echo "${GREEN}[3/7] Deploying storage...${RESET}"
	@$(KUSTOMIZE) ./core/storage/ || true
	@echo "${GREEN}[4/7] Deploying monitoring...${RESET}"
	@$(MAKE) deploy-monitoring
	@echo "${GREEN}[5/7] Deploying traefik...${RESET}"
	@$(KUBECTL) apply -f ./core/traefik/ || true
	@echo "${GREEN}[6/7] Deploying DNS resilience...${RESET}"
	@$(KUBECTL) kustomize ./core/networking/dns-resilience/ | $(KUBECTL) apply -f - || echo "  ${YELLOW}⚠ DNS resilience skipped (may need manual IP configuration)${RESET}"
	@echo "${GREEN}[7/7] Deploying energy steering...${RESET}"
	@$(KUBECTL) kustomize ./core/energy/ | $(KUBECTL) apply -f - || true
	@echo "${GREEN}✓ Core infrastructure deployed${RESET}"

deploy-monitoring: ## Deploy monitoring manifests and apply node-exporter probe hardening
	@echo "${GREEN}Deploying monitoring manifests...${RESET}"
	@# Use a safe kustomize builder that tolerates missing optional assets (workspace / dry-run safe)
	@python3 $(ROOT)/scripts/ci/kustomize_build_safe.py ./core/monitoring | $(KUBECTL) apply -f - || true
	@$(MAKE) monitoring-node-exporter-harden
	@echo "${GREEN}✓ Monitoring deployed${RESET}"

monitoring-node-exporter-harden: ## Apply low-risk probe hardening for monitoring-prometheus-node-exporter
	@echo "${GREEN}Hardening node-exporter probes (timeout/period/failureThreshold)...${RESET}"
	@$(KUBECTL) -n monitoring patch ds monitoring-prometheus-node-exporter --type='strategic' -p '{"spec":{"template":{"spec":{"containers":[{"name":"node-exporter","livenessProbe":{"timeoutSeconds":3,"periodSeconds":15,"failureThreshold":5},"readinessProbe":{"timeoutSeconds":3,"periodSeconds":15,"failureThreshold":5}}]}}}}' || true
	@$(KUBECTL) -n monitoring rollout status ds/monitoring-prometheus-node-exporter --timeout=180s || true

monitoring-node-exporter-harden-check: ## Show effective node-exporter probe settings
	@$(KUBECTL) -n monitoring get ds monitoring-prometheus-node-exporter -o jsonpath='{.spec.template.spec.containers[0].livenessProbe.timeoutSeconds}{" "}{.spec.template.spec.containers[0].livenessProbe.periodSeconds}{" "}{.spec.template.spec.containers[0].livenessProbe.failureThreshold}{" | "}{.spec.template.spec.containers[0].readinessProbe.timeoutSeconds}{" "}{.spec.template.spec.containers[0].readinessProbe.periodSeconds}{" "}{.spec.template.spec.containers[0].readinessProbe.failureThreshold}{"\n"}'

deploy-apps: ## Deploy all applications via unified kustomization
	@echo "${GREEN}▶ Deploying all apps via unified kustomization...${RESET}"
	@$(KUSTOMIZE) ./apps/ || true
	@echo "${GREEN}✓ Applications deployed${RESET}"

bootstrap-openwebui: ## Automated organization setup (admin, users, groups)
	@echo "${GREEN}▶ Bootstrapping Open WebUI organization...${RESET}"
	@python3 ../../scripts/api/bootstrap_org.py
	@echo "${GREEN}✓ Organization bootstrapped${RESET}"

openwebui-ux-check: ## Check OpenWebUI custom UX version drift (repo vs cluster)
	@bash $(ROOT)/scripts/ops/openwebui-ux-sync.sh --check --namespace default --deployment open-webui --kustomize-dir $(CURDIR)/apps/open-webui

openwebui-ux-sync: predeploy ## Sync OpenWebUI custom UX assets and verify rollout
	@bash $(ROOT)/scripts/ops/openwebui-ux-sync.sh --sync --namespace default --deployment open-webui --kustomize-dir $(CURDIR)/apps/open-webui

deploy-cognee: ## Deploy Cognee GraphRAG AI stack (MCP, user proxy, embedding, ingest pipeline)
	@echo "${GREEN}▶ Deploying Cognee AI stack...${RESET}"
	@$(KUSTOMIZE) ./core/cognee/
	@echo "${GREEN}✓ Cognee deployed — verify with: kubectl get pods -n default -l app.kubernetes.io/part-of=cognee${RESET}"

undeploy-cognee: ## Remove Cognee GraphRAG AI stack
	@echo "${YELLOW}▶ Removing Cognee AI stack...${RESET}"
	@kubectl delete -k ./core/cognee/ || true
	@echo "${YELLOW}✓ Cognee removed${RESET}"

# Deploy llama.cpp (llama-box) - canonical inference stack (current)
deploy-llama: ## Deploy full llama-box model fleet (Eco, Performance, Distributed)
	@echo "${GREEN}Deploying llama-box model fleet...${RESET}"
	@$(KUSTOMIZE) ./llama-box/ || (echo "${RED}llama-box overlay missing${RESET}"; exit 2)
	@echo "${GREEN}Waiting for fleet deployments...${RESET}"
	@$(KUBECTL) rollout status deployment/llama-box-eco -n llama-box-system --timeout=3m || true
	@$(KUBECTL) rollout status deployment/llama-box-performance -n llama-box-system --timeout=3m || true
	@$(KUBECTL) rollout status deployment/llama-box-distributed -n llama-box-system --timeout=3m || true
	@echo "${GREEN}✓ llama-box fleet deployed${RESET}"
deploy-llama-eco: ## Deploy only the Eco tier (0.5B CPU)
	@echo "${GREEN}Deploying llama-box Eco tier...${RESET}"
	@$(KUBECTL) apply -k ./llama-box/ -f ./llama-box/server-eco.yaml -f ./llama-box/services.yaml

deploy-llama-perf: ## Deploy only the Performance tier (2B-VL Vision)
	@echo "${GREEN}Deploying llama-box Performance tier...${RESET}"
	@$(KUBECTL) apply -k ./llama-box/ -f ./llama-box/server-performance.yaml -f ./llama-box/services.yaml

deploy-llama-dist: ## Deploy only the Distributed tier (32B RPC)
	@echo "${GREEN}Deploying llama-box Distributed tier...${RESET}"
	@$(KUBECTL) apply -k ./llama-box/ -f ./llama-box/server-distributed.yaml -f ./llama-box/worker.yaml -f ./llama-box/services.yaml

deploy-llama-box: deploy-llama ## Alias for backward compatibility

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

deploy: predeploy deploy-core deploy-iac deploy-llama-box deploy-kepler deploy-apps mcp-deploy deploy-cognee ## Deploy full stack (core + apps + inference)
	@echo "${GREEN}═══════════════════════════════════════${RESET}"
	@echo "${GREEN}✓ Full Fluxibri Stack Deployed${RESET}"
	@echo "${GREEN}═══════════════════════════════════════${RESET}"
	@$(MAKE) status
	@$(MAKE) smoke-llama-box

dev: predeploy labels gpu-support deploy-core deploy-iac deploy-apps mcp-deploy deploy-cognee ## One-command dev bootstrap (INFERENCE_MODE=single|rpc)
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

bootstrap: reconcile-config gpu-support dns-resilience ## Bootstrap new cluster baseline (labels + KEDA + GPU + DNS)
	@echo "${GREEN}✓ Cluster bootstrap complete${RESET}"

bootstrap-full: registries reconcile-config gpu-support namespaces-crds deploy-core deploy-iac deploy-llama-box deploy-apps mcp-deploy deploy-cognee secrets-apply-dev ## Bootstrap end-to-end (registry, baseline, GPU, core/apps, dev secrets)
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

reconcile-config: ## Reconcile cluster baseline idempotently (labels, KEDA, stateless placement, drift checks)
	@echo "${GREEN}Reconciling cluster baseline...${RESET}"
	@bash $(ROOT)/scripts/ops/reconcile_cluster_baseline.sh --apply --config $(CONFIG_GLOBAL)
	@echo "${GREEN}✓ Cluster baseline reconciled${RESET}"

onboard-node: ## Onboard a worker node via SSH (usage: make onboard-node NODE=<name|ip> [USER=<ssh-user>] [CONTROL_PLANE=<name|ip>])
	@if [ -z "$(NODE)" ]; then \
		echo "${RED}NODE is required. Example: make onboard-node NODE=codeai-thinkpad-t14s-gen-6${RESET}"; \
		exit 1; \
	fi
	@EXTRA_ARGS=""; \
	if [ -n "$(USER)" ]; then EXTRA_ARGS="$$EXTRA_ARGS --user $(USER)"; fi; \
	if [ -n "$(CONTROL_PLANE)" ]; then EXTRA_ARGS="$$EXTRA_ARGS --control-plane $(CONTROL_PLANE)"; fi; \
	bash $(ROOT)/scripts/ops/onboard-k3s-worker.sh --node $(NODE) --config $(CONFIG_GLOBAL) $$EXTRA_ARGS

storage-optimize-check: ## Check dynamic kubelet storage/GC hardening status on nodes (option: NODE=<name|ip>)
	@EXTRA_ARGS=""; \
	if [ -n "$(NODE)" ]; then EXTRA_ARGS="$$EXTRA_ARGS --node $(NODE)"; fi; \
	bash $(ROOT)/scripts/ops/harden-nodes.sh --check --config $(CONFIG_GLOBAL) $$EXTRA_ARGS

storage-optimize: ## Apply dynamic kubelet storage/GC hardening on nodes (option: NODE=<name|ip>)
	@EXTRA_ARGS=""; \
	if [ -n "$(NODE)" ]; then EXTRA_ARGS="$$EXTRA_ARGS --node $(NODE)"; fi; \
	bash $(ROOT)/scripts/ops/harden-nodes.sh --apply --config $(CONFIG_GLOBAL) $$EXTRA_ARGS

gpu-support: ## Deploy GPU device plugins
	@echo "${GREEN}Deploying GPU device plugins...${RESET}"
	@$(KUBECTL) apply -f ./core/device-plugins/nvidia-device-plugin.yaml || true
	@$(KUBECTL) apply -f ./core/device-plugins/amd-gpu-device-plugin.yaml || true
	@$(KUBECTL) apply -f ./core/device-plugins/intel-gpu-device-plugin.yaml || true
	@$(KUBECTL) apply -f ./core/device-plugins/qualcomm-device-plugin.yaml || true
	@$(KUBECTL) apply -f ./core/device-plugins/axera-device-plugin.yaml || true
	@$(KUBECTL) apply -f ./core/device-plugins/nvidia-runtimeclass.yaml || true
	@echo "${GREEN}✓ GPU support enabled${RESET}"

dns-resilience: ## Deploy DNS resilience
	@echo "${GREEN}Deploying DNS resilience...${RESET}"
	@$(KUSTOMIZE) ./core/networking/dns-resilience/ || echo "  ${YELLOW}⚠ Needs manual configuration${RESET}"

namespaces-crds: ## Apply namespaces and CRDs (skips if overlays are absent)
	@echo "${GREEN}Applying namespaces (if present)...${RESET}"
	@$(KUSTOMIZE) ./core/namespaces/ || echo "  ${YELLOW}⚠ namespaces overlay missing or skipped${RESET}"
	@echo "${GREEN}Applying CRDs (if present)...${RESET}"
	@$(KUSTOMIZE) ./core/crds/ || echo "  ${YELLOW}⚠ CRDs overlay missing or skipped${RESET}"

install-keda: ## Install KEDA via Helm (pinned to 2.19.0 for K8s 1.31+ compat)
	@echo "${GREEN}Installing KEDA (Helm chart v2.19.0)...${RESET}"
	@helm repo add kedacore https://kedacore.github.io/charts 2>/dev/null || true
	@helm repo update
	@helm upgrade --install keda kedacore/keda \
		--namespace keda --create-namespace \
		--version 2.19.0 \
		--set-json 'operator.affinity={"nodeAffinity":{"requiredDuringSchedulingIgnoredDuringExecution":{"nodeSelectorTerms":[{"matchExpressions":[{"key":"fluxibri.ai/workstation","operator":"DoesNotExist"}]}]}}}' \
		--set-json 'metricsServer.affinity={"nodeAffinity":{"requiredDuringSchedulingIgnoredDuringExecution":{"nodeSelectorTerms":[{"matchExpressions":[{"key":"fluxibri.ai/workstation","operator":"DoesNotExist"}]}]}}}' \
		--set-json 'webhooks.affinity={"nodeAffinity":{"requiredDuringSchedulingIgnoredDuringExecution":{"nodeSelectorTerms":[{"matchExpressions":[{"key":"fluxibri.ai/workstation","operator":"DoesNotExist"}]}]}}}' \
		--wait --timeout 5m
	@echo "${GREEN}✓ KEDA installed (v2.19.0, compatible with K8s 1.28-1.33)${RESET}"

install-jobset: ## Install JobSet CRD (optional, needed for montage-ai cluster mode)
	@echo "${GREEN}Installing JobSet CRD...${RESET}"
	@$(KUBECTL) apply --server-side -f https://github.com/kubernetes-sigs/jobset/releases/download/v0.7.3/manifests.yaml
	@echo "${GREEN}✓ JobSet CRD installed${RESET}"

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
	@$(KUBECTL) get pods -n llama-box-system -o wide

get-url: ## Get the external URL for a service (use SERVICE=<name> [NS=<namespace>])
	@bash $(ROOT)/scripts/ops/get-service-url.sh $(SERVICE) $(NS)
	@echo ""
	@echo "${YELLOW}Applications:${RESET}"

audit: ## Run cluster drift audit (v2026)
	@bash $(ROOT)/scripts/ops/cluster-audit.sh
	@$(KUBECTL) get pods -l app=open-webui -o wide || echo "  Not deployed"
	@$(KUBECTL) get pods -l app=n8n -o wide || echo "  Not deployed"

benchmark: ## Run extensive cluster/inference benchmarks (CPU, RAM, Disk, GPU, Net)
	@echo "${GREEN}▶ Starting extensive cluster benchmarking...${RESET}"
	@python3 $(ROOT)/scripts/bench/llm_inference_benchmark.py --tier eco --iterations 1

ingest-benchmark: ## Run E2E ingest benchmark
	@echo "${GREEN}▶ Starting E2E ingest benchmark...${RESET}"
	@python3 $(ROOT)/scripts/bench/e2e_ingest_benchmark.py --runs 3

health: ## Run comprehensive health checks (via cluster-doctor.sh)
	@echo "${GREEN}Running health checks...${RESET}"
	@if [ -f "$(ROOT)/scripts/ops/cluster-doctor.sh" ]; then \
		bash "$(ROOT)/scripts/ops/cluster-doctor.sh"; \
	else \
		$(KUBECTL) cluster-info; \
		$(KUBECTL) get nodes; \
		echo ""; \
		$(KUBECTL) get pods -A | grep -v "Running\|Completed" || echo "${GREEN}✓ All pods healthy${RESET}"; \
	fi

ai-health: ## Run AI stack health snapshot (Open WebUI, Docling, Cognee, ingest pipeline)
	@echo "${GREEN}Running AI stack health checks...${RESET}"
	@bash "$(ROOT)/scripts/ops/check-ai-stack-health.sh"

cluster-doctor: health ## Alias for health check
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

validate: ## Validate all YAML files (skipping templates and placeholders)
	@echo "${GREEN}Validating manifests...${RESET}"
	@set -u; \
	failed=0; \
	kustomize_targets=$$(mktemp); \
	manifest_files=$$(mktemp); \
	trap 'rm -f "$$kustomize_targets" "$$manifest_files"' EXIT HUP INT TERM; \
	find . -name "kustomization.yaml" -exec dirname {} \; | sort -u | grep -v "/archive" > "$$kustomize_targets" || true; \
	while IFS= read -r dir; do \
		case "$$dir" in \
			./apps) \
				echo "  ⏩ skipping kustomize $$dir (soft-deprecated all-app aggregate)" ;; \
			./apps/immich) \
				echo "  ⏩ skipping kustomize $$dir (requires Helm chart rendering; not offline)" ;; \
			./apps/optional) \
				echo "  ⏩ skipping kustomize $$dir (contains the Helm-backed Immich app)" ;; \
			*) \
				if grep -q "<[A-Z_]*>" "$$dir"/* 2>/dev/null; then \
					echo "  ⏩ skipping kustomize $$dir (contains placeholders)"; \
				elif $(KUBECTL) kustomize "$$dir" --load-restrictor=LoadRestrictionsNone > /dev/null 2>&1; then \
					echo "  ✓ (kustomize) $$dir"; \
				else \
					echo "  ✗ (kustomize) $$dir"; \
					failed=1; \
				fi ;; \
		esac; \
	done < "$$kustomize_targets"; \
	find . -name "*.yaml" -type f ! -path "*/templates/*" ! -path "*/archive/*" ! -name "kustomization.yaml" ! -name "*.config.yaml" ! -name "*.patch.yaml" ! -name "*.crd.yaml" ! -path "*/node_modules/*" ! -path "*/.git/*" > "$$manifest_files"; \
	while IFS= read -r file; do \
		if grep -q "<[A-Z_]*>" "$$file"; then \
			echo "  ⏩ skipping $$file (contains placeholders)"; \
		elif python3 $(ROOT)/scripts/checks/lint_k8s_manifests.py --syntax-only "$$file" >/dev/null 2>&1; then \
			echo "  ✓ $$file"; \
		else \
			echo "  ✗ $$file"; \
			failed=1; \
		fi; \
	done < "$$manifest_files"; \
	exit "$$failed"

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
		$(KUBECTL) delete -k ./core/ || true; \
		echo "${GREEN}✓ All resources removed${RESET}"; \
	fi

restart-llama-box: ## Restart llama-box server and workers
	@echo "${GREEN}Restarting llama-box-server...${RESET}"
	@$(KUBECTL) rollout restart deployment/llama-box-server -n llama-box-system
	@$(KUBECTL) rollout status deployment/llama-box-server -n llama-box-system --timeout=2m
	@echo "${GREEN}Restarting llama-box-worker...${RESET}"
	@$(KUBECTL) rollout restart daemonset/llama-box-worker -n llama-box-system
	@$(KUBECTL) rollout status daemonset/llama-box-worker -n llama-box-system --timeout=2m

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

build-setup: ## Setup distributed buildkit
	@echo "${GREEN}Setting up distributed buildkit...${RESET}"
	@cd ../.. && bash scripts/setup-distributed-buildkit.sh

# ==============================================================================
# Monitoring & Observability
# ==============================================================================

# Generic, DRY wrappers used by developer tooling. These wrappers will call the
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
	@echo "Inference:       llama-box (llama.cpp)"
	@echo "Monitoring:      Prometheus + Grafana + Kepler"
	@echo ""
	@echo "Documentation:   ./docs/"
	@echo "Configuration:   ./config-global.yaml"

docs: ## Open documentation in browser
	@xdg-open ../../docs/index.md 2>/dev/null || open ../../docs/index.md 2>/dev/null || echo "Docs: ../../docs/index.md"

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

agent-context: ## Show machine-readable cluster context for AI agents
	@cat ./core/mcp-servers/mcp-fleet.json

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

quick-restart: restart-llama-box clean-failed ## Quick restart (llama-box + cleanup)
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

dev-deploy: predeploy quick-deploy smoke-llama-box ## Deploy with guard + smoke test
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
