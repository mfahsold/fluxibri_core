.PHONY: help deploy validate diff clean bootstrap gpu-setup labels status

# Colors for output
GREEN  := $(shell tput -Txterm setaf 2)
YELLOW := $(shell tput -Txterm setaf 3)
WHITE  := $(shell tput -Txterm setaf 7)
CYAN   := $(shell tput -Txterm setaf 6)
RESET  := $(shell tput -Txterm sgr0)

help: ## Show this help
	@echo ''
	@echo '${CYAN}Fluxibri Cluster Management${RESET}'
	@echo ''
	@echo 'Usage:'
	@echo '  ${YELLOW}make${RESET} ${GREEN}<target>${RESET}'
	@echo ''
	@echo 'Targets:'
	@awk 'BEGIN {FS = ":.*?## "} { \
		if (/^[a-zA-Z_-]+:.*?##.*$$/) {printf "  ${YELLOW}%-20s${GREEN}%s${RESET}\n", $$1, $$2} \
		else if (/^## .*$$/) {printf "  ${CYAN}%s${RESET}\n", substr($$1,4)} \
		}' $(MAKEFILE_LIST)

## Deployment Commands

deploy-core: ## Deploy core infrastructure (monitoring, networking, storage)
	@echo "${GREEN}Deploying core infrastructure...${RESET}"
	kubectl apply -k ./core/monitoring/
	kubectl apply -k ./core/networking/dns-resilience/ || echo "DNS resilience: skipping (may need cluster DNS IP substitution)"
	kubectl apply -f ./core/networking/
	kubectl apply -f ./core/storage/
	kubectl apply -f ./core/traefik/
	@echo "${GREEN}✓ Core infrastructure deployed${RESET}"

deploy-apps: deploy-apps-core ## Deploy core applications only
	@echo "${GREEN}✓ Core applications deployed${RESET}"

deploy-apps-core: ## Deploy core applications (open-webui, n8n, qdrant, shared-storage)
	@echo "${GREEN}Deploying core applications...${RESET}"
	kubectl apply -f ./apps/shared-storage/
	kubectl apply -f ./apps/qdrant/
	kubectl apply -k ./apps/open-webui/
	kubectl apply -k ./apps/n8n/

deploy-apps-optional: ## Deploy optional applications (comfyui, searxng, dashboard, etc.)
	@echo "${GREEN}Deploying optional applications...${RESET}"
	kubectl apply -f ./apps/comfyui/
	kubectl apply -f ./apps/searxng/
	kubectl apply -f ./apps/dashboard/
	kubectl apply -f ./apps/depth-anything/
	kubectl apply -f ./apps/immich/
	kubectl apply -f ./apps/minio/
	kubectl apply -f ./apps/portainer/
	kubectl apply -f ./apps/voice/
	@echo "${GREEN}✓ Optional applications deployed${RESET}"

deploy-kubeai: ## Deploy KubeAI (Helm-based; models applied separately)
	@echo "${GREEN}Deploying KubeAI...${RESET}"
	@../../scripts/ops/deploy_kubeai.sh
	@echo "${GREEN}✓ KubeAI deployed${RESET}"

deploy-exo: ## Deploy Exo (primary inference stack)
	@echo "${GREEN}Deploying Exo...${RESET}"
	kubectl apply -k ./exo/
	@echo "${GREEN}✓ Exo deployed${RESET}"

deploy-kepler: ## Deploy Kepler (energy monitoring)
	@echo "${GREEN}Deploying Kepler...${RESET}"
	kubectl apply -k ./core/monitoring/kepler/
	@echo "${GREEN}✓ Kepler deployed${RESET}"

deploy-zrok: ## Deploy zrok (public ingress)
	@echo "${GREEN}Deploying zrok...${RESET}"
	kubectl apply -k ./zrok/
	@echo "${GREEN}✓ zrok deployed${RESET}"

deploy-all: deploy-core deploy-apps-core deploy-exo deploy-kepler deploy-zrok ## Deploy everything (core only)
	@echo "${GREEN}✓ Full deployment complete${RESET}"

## GPU Commands

gpu-setup: ## Deploy GPU device plugins (NVIDIA and AMD)
	@echo "${GREEN}Deploying GPU device plugins...${RESET}"
	kubectl apply -f ./core/system/nvidia-device-plugin.yaml
	kubectl apply -f ./core/system/amd-gpu-device-plugin.yaml
	@echo "${GREEN}✓ GPU device plugins deployed${RESET}"
	@echo ""
	@echo "Waiting for pods to start..."
	@sleep 10
	@make gpu-status

gpu-status: ## Show GPU availability
	@echo "${CYAN}GPU Device Plugins:${RESET}"
	@kubectl get pods -n kube-system | grep -E "gpu|nvidia|amd" || echo "No GPU device plugins found"
	@echo ""
	@echo "${CYAN}GPU Resources:${RESET}"
	@kubectl get nodes -o custom-columns=NAME:.metadata.name,AMD_GPU:.status.capacity.'amd\.com/gpu',NVIDIA_GPU:.status.capacity.'nvidia\.com/gpu'

labels: ## Apply node labels for GPU scheduling
	@echo "${GREEN}Applying node labels...${RESET}"
	@./core/system/node-labels.sh

## Validation Commands

validate: ## Validate all manifests (syntax check + dry-run)
	@echo "${GREEN}Validating Kubernetes manifests...${RESET}"
	@echo "Checking YAML syntax..."
	@find . -name "*.yaml" -type f ! -path "./_backups/*" -exec echo "  Checking {}" \; -exec kubectl apply --dry-run=client -f {} \; > /dev/null
	@echo "${GREEN}✓ All manifests are valid${RESET}"

diff: ## Show diff between local manifests and cluster
	@echo "${CYAN}Diffing manifests with cluster state...${RESET}"
	@kubectl diff -f ./core/ 2>/dev/null || echo "Core: No differences"
	@kubectl diff -f ./apps/ 2>/dev/null || echo "Apps: No differences"
	@kubectl diff -f ./exo/ 2>/dev/null || echo "Exo: No differences"
	@kubectl diff -f ./kubeai/ 2>/dev/null || echo "KubeAI: No differences"

## Cluster Management

bootstrap: labels gpu-setup dns-resilience ## Bootstrap a new cluster (labels + GPU + DNS)
	@echo "${GREEN}Cluster bootstrap complete${RESET}"
	@echo ""
	@echo "Next steps:"
	@echo "  1. make deploy-core"
	@echo "  2. make deploy-apps"
	@echo "  3. make deploy-exo"

dns-resilience: ## Deploy DNS resilience (fallback resolv.conf + NodeLocal DNSCache)
	@echo "${GREEN}Deploying DNS resilience...${RESET}"
	@./core/networking/dns-resilience/deploy-dns-resilience.sh resolv
	@echo "${GREEN}✓ DNS resilience deployed${RESET}"

dns-check: ## Check DNS health on all nodes
	@echo "${GREEN}Checking DNS on all nodes...${RESET}"
	@./core/networking/dns-resilience/deploy-dns-resilience.sh verify

status: ## Show cluster status
	@echo "${CYAN}=========================================${RESET}"
	@echo "${CYAN}Fluxibri Cluster Status${RESET}"
	@echo "${CYAN}=========================================${RESET}"
	@echo ""
	@echo "${YELLOW}Nodes:${RESET}"
	@kubectl get nodes -o wide
	@echo ""
	@echo "${YELLOW}GPU Resources:${RESET}"
	@make gpu-status
	@echo ""
	@echo "${YELLOW}Namespaces:${RESET}"
	@kubectl get namespaces
	@echo ""
	@echo "${YELLOW}Workloads:${RESET}"
	@kubectl get pods --all-namespaces | grep -v "Running\|Completed" || echo "All pods healthy"

health: ## Run health checks
	@echo "${GREEN}Running health checks...${RESET}"
	@echo ""
	@echo "${YELLOW}1. CoreDNS:${RESET}"
	@kubectl get pods -n kube-system -l k8s-app=kube-dns --no-headers | awk '{print "   " $$1 ": " $$3}'
	@echo ""
	@echo "${YELLOW}2. DNS Resilience:${RESET}"
	@./core/networking/dns-resilience/deploy-dns-resilience.sh verify 2>/dev/null || echo "   Run 'make dns-resilience' to deploy"
	@echo ""
	@echo "${YELLOW}3. GPU Device Plugins:${RESET}"
	@kubectl get pods -n kube-system | grep -E "gpu|nvidia|amd" --no-headers | awk '{print "   " $$1 ": " $$3}' || echo "   No GPU plugins found"
	@echo ""
	@echo "${YELLOW}4. Ingress Controller (Traefik):${RESET}"
	@kubectl get pods -n kube-system -l app.kubernetes.io/name=traefik --no-headers | awk '{print "   " $$1 ": " $$3}'
	@echo ""
	@echo "${YELLOW}5. Monitoring:${RESET}"
	@kubectl get pods -n monitoring --no-headers | awk '{print "   " $$1 ": " $$3}'

## Cleanup Commands

clean-apps: ## Delete all applications
	@echo "${YELLOW}Deleting applications...${RESET}"
	kubectl delete -f ./apps/ --ignore-not-found
	@echo "${GREEN}✓ Applications deleted${RESET}"

clean-kubeai: ## Delete KubeAI
	@echo "${YELLOW}Deleting KubeAI...${RESET}"
	kubectl delete -f ./kubeai/ --ignore-not-found
	@echo "${GREEN}✓ KubeAI deleted${RESET}"

clean-exo: ## Delete Exo
	@echo "${YELLOW}Deleting Exo...${RESET}"
	kubectl delete -f ./exo/ --ignore-not-found
	@echo "${GREEN}✓ Exo deleted${RESET}"

clean-all: clean-exo clean-kubeai clean-apps ## Delete everything (except core)
	@echo "${GREEN}✓ Cleanup complete${RESET}"

## Documentation

docs: ## Open documentation
	@echo "${CYAN}Documentation:${RESET}"
	@echo "  - Cluster State:       ./CLUSTER_STATE.md"
	@echo "  - IaC Improvements:    ./IAC_IMPROVEMENTS.md"
	@echo "  - Bootstrap Guide:     ./BOOTSTRAP.md (TODO)"
	@echo ""
	@echo "Opening CLUSTER_STATE.md..."
	@cat ./CLUSTER_STATE.md | less

## Backup

backup: ## Create cluster state backup
	@echo "${GREEN}Creating cluster backup...${RESET}"
	@mkdir -p _backups/$(shell date +%Y%m%d_%H%M%S)
	@kubectl get all --all-namespaces -o yaml > _backups/$(shell date +%Y%m%d_%H%M%S)/cluster-snapshot.yaml
	@kubectl get configmaps --all-namespaces -o yaml > _backups/$(shell date +%Y%m%d_%H%M%S)/configmaps.yaml
	@kubectl get secrets --all-namespaces -o yaml > _backups/$(shell date +%Y%m%d_%H%M%S)/secrets.yaml
	@kubectl get pv,pvc --all-namespaces -o yaml > _backups/$(shell date +%Y%m%d_%H%M%S)/storage.yaml
	@echo "${GREEN}✓ Backup created in _backups/$(shell date +%Y%m%d_%H%M%S)/${RESET}"
