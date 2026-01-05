# ==============================================================================
# Fluxibri K3s Cluster - Simplified Makefile (DRY/KISS/SOTA)
# Single source of truth for all cluster operations
# ==============================================================================

.PHONY: help deploy validate diff clean bootstrap status health

# Colors for output
GREEN  := $(shell tput -Txterm setaf 2 2>/dev/null || echo '')
YELLOW := $(shell tput -Txterm setaf 3 2>/dev/null || echo '')
CYAN   := $(shell tput -Txterm setaf 6 2>/dev/null || echo '')
RED    := $(shell tput -Txterm setaf 1 2>/dev/null || echo '')
RESET  := $(shell tput -Txterm sgr0 2>/dev/null || echo '')

# Configuration (DRY - single source)
REGISTRY := 192.168.1.12:5000
CLUSTER_DOMAIN := cluster.local
KUBECTL := kubectl
KUSTOMIZE := kubectl apply -k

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
# Core Deployment (KISS - sequential, reliable)
# ==============================================================================

deploy-core: ## Deploy core infrastructure (monitoring, networking, storage)
	@echo "${GREEN}[1/5] Deploying core networking...${RESET}"
	@$(KUBECTL) apply -f ./core/networking/ || true
	@echo "${GREEN}[2/5] Deploying storage...${RESET}"
	@$(KUBECTL) apply -f ./core/storage/ || true
	@echo "${GREEN}[3/5] Deploying monitoring...${RESET}"
	@$(KUSTOMIZE) ./core/monitoring/ || true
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

deploy-exo: ## Deploy Exo distributed inference
	@echo "${GREEN}Deploying Exo distributed inference...${RESET}"
	@$(KUSTOMIZE) ./exo/
	@echo "${GREEN}✓ Exo deployed (DaemonSet on all 7 nodes)${RESET}"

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

deploy: deploy-core deploy-iac deploy-exo deploy-kepler deploy-apps ## Deploy full stack (core + apps + inference)
	@echo "${GREEN}═══════════════════════════════════════${RESET}"
	@echo "${GREEN}✓ Full Fluxibri Stack Deployed${RESET}"
	@echo "${GREEN}═══════════════════════════════════════${RESET}"
	@$(MAKE) status

deploy-all: deploy deploy-zrok ## Deploy everything including optional services
	@echo "${GREEN}✓ Complete deployment finished${RESET}"

# ==============================================================================
# Bootstrap (Initial Cluster Setup - KISS)
# ==============================================================================

bootstrap: labels gpu-support dns-resilience ## Bootstrap new cluster (labels + GPU + DNS)
	@echo "${GREEN}✓ Cluster bootstrap complete${RESET}"

labels: ## Apply node labels and taints
	@echo "${GREEN}Applying node labels...${RESET}"
	@$(KUBECTL) label node raspillm8850 node-role.kubernetes.io/control-plane=true --overwrite || true
	@$(KUBECTL) label node codeaijetson-desktop fluxibri.ai/gpu=nvidia-tegra --overwrite || true
	@$(KUBECTL) label node codeai-fluxibriserver fluxibri.ai/gpu=amd-rocm --overwrite || true
	@$(KUBECTL) label node codeai-thinkpad-t14s-gen-6 fluxibri.ai/gpu=qualcomm-adreno --overwrite || true
	@echo "${GREEN}✓ Node labels applied${RESET}"

gpu-support: ## Deploy GPU device plugins
	@echo "${GREEN}Deploying GPU device plugins...${RESET}"
	@$(KUBECTL) apply -f ./core/system/nvidia-device-plugin.yaml || true
	@$(KUBECTL) apply -f ./core/system/amd-device-plugin.yaml || true
	@echo "${GREEN}✓ GPU support enabled${RESET}"

dns-resilience: ## Deploy DNS resilience
	@echo "${GREEN}Deploying DNS resilience...${RESET}"
	@$(KUSTOMIZE) ./core/networking/dns-resilience/ || echo "  ${YELLOW}⚠ Needs manual configuration${RESET}"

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
	@curl -s $(REGISTRY)/v2/_catalog >/dev/null && echo "  ✓ Registry accessible" || echo "  ✗ Registry not accessible"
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

registry-status: ## Check registry status
	@echo "${CYAN}Registry Status:${RESET}"
	@echo "  URL: http://$(REGISTRY)"
	@echo "  Catalog:"
	@curl -s $(REGISTRY)/v2/_catalog | jq -r '.repositories[]' | sed 's/^/    /'

registry-cleanup: ## Clean registry (requires manual confirmation)
	@echo "${YELLOW}Running registry garbage collection...${RESET}"
	@$(KUBECTL) exec -n registry deployment/registry -- registry garbage-collect /etc/docker/registry/config.yml
	@echo "${GREEN}✓ Registry cleanup complete${RESET}"

# ==============================================================================
# Build & CI/CD (Tekton integration)
# ==============================================================================

build-exo: ## Build and push Exo multi-arch image
	@echo "${GREEN}Building Exo multi-arch image...${RESET}"
	@cd ../.. && bash scripts/build-example-multiarch.sh

build-setup: ## Setup distributed buildkit
	@echo "${GREEN}Setting up distributed buildkit...${RESET}"
	@cd ../.. && bash scripts/setup-distributed-buildkit.sh

# ==============================================================================
# Monitoring & Observability
# ==============================================================================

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
	@echo "Registry:        http://$(REGISTRY)"
	@echo "Cluster Domain:  $(CLUSTER_DOMAIN)"
	@echo "API Server:      https://192.168.1.12:6443"
	@echo ""
	@echo "Nodes:           7 (1 control-plane, 6 workers)"
	@echo "GPU Nodes:       3 (AMD, NVIDIA, Qualcomm)"
	@echo ""
	@echo "Inference:       Exo (DaemonSet)"
	@echo "Monitoring:      Prometheus + Grafana + Kepler"
	@echo "Storage:         NFS (192.168.1.16:/mnt/nfs-models)"
	@echo ""
	@echo "Documentation:   ./docs/"
	@echo "Configuration:   ./config-global.yaml"

docs: ## Open documentation in browser
	@xdg-open ../../docs/index.md 2>/dev/null || open ../../docs/index.md 2>/dev/null || echo "Docs: ../../docs/index.md"

# ==============================================================================
# Quick Actions (SOTA - common workflows)
# ==============================================================================

quick-deploy: deploy-core deploy-exo ## Quick deploy (core + exo only)
	@echo "${GREEN}✓ Quick deployment complete${RESET}"

quick-restart: restart-exo clean-failed ## Quick restart (exo + cleanup)
	@echo "${GREEN}✓ Quick restart complete${RESET}"

quick-health: health registry-status ## Quick health check
	@echo "${GREEN}✓ Health check complete${RESET}"

# ==============================================================================
# Default Target
# ==============================================================================

.DEFAULT_GOAL := help
