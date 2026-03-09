#!/bin/bash
# Verify developer environment setup
# Run after quickstart to ensure everything is working
#
# Usage: ./scripts/bootstrap/verify-setup.sh

set -uo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'
BOLD='\033[1m'
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
CONFIG_GLOBAL_LIB="${REPO_ROOT}/scripts/ops/lib/config_global.sh"

CHECKS_PASSED=0
CHECKS_FAILED=0

if [[ -f "$CONFIG_GLOBAL_LIB" ]]; then
    # shellcheck source=/dev/null
    source "$CONFIG_GLOBAL_LIB"
    eval "$(config_global_export 2>/dev/null || true)"
fi

header() {
    echo ""
    echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    echo -e "${CYAN}  🔍 Developer Environment Verification${NC}"
    echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    echo ""
}

check() {
    local name="$1"
    local cmd="$2"

    if eval "$cmd" >/dev/null 2>&1; then
        echo -e "  ${GREEN}✓${NC} $name"
        CHECKS_PASSED=$((CHECKS_PASSED + 1))
    else
        echo -e "  ${RED}✗${NC} $name"
        CHECKS_FAILED=$((CHECKS_FAILED + 1))
    fi
}

section() {
    echo ""
    echo -e "${YELLOW}$1${NC}"
}

distributed_tier_ready() {
    if kubectl get pods -n llama-box-system -l tier=distributed --no-headers 2>/dev/null | grep -q Running; then
        return 0
    fi

    kubectl get scaledobject llama-box-distributed-scaler -n llama-box-system -o json 2>/dev/null | \
        jq -e '
            .spec.minReplicaCount == 0 and
            any(.status.conditions[]?; .type == "Ready" and .status == "True")
        ' >/dev/null
}

# Prerequisites
section "Prerequisites"
check "kubectl installed" "command -v kubectl"
check "docker installed" "command -v docker"
check "git installed" "command -v git"
check "make installed" "command -v make"
check "jq installed" "command -v jq"

# Cluster Access
section "Cluster Access"
check "kubeconfig exists" "test -f ~/.kube/config"
check "kubectl can connect" "kubectl cluster-info"
check "kubectl get nodes works" "kubectl get nodes"

# Cluster Health
section "Cluster Health"
check "All nodes Ready" "test \$(kubectl get nodes --no-headers | grep -c ' Ready') -eq \$(kubectl get nodes --no-headers | wc -l)"
check "CoreDNS running" "kubectl get pods -n kube-system -l k8s-app=kube-dns --no-headers | grep -q Running"
check "Traefik rollout healthy" "kubectl rollout status deployment/traefik -n kube-system --timeout=30s >/dev/null"

# Registry Access
section "Registry Access"
check "Registry service exists" "kubectl get svc -n registry registry"
REGISTRY_HOST="${REGISTRY_EXTERNAL_IP:-${CONTROL_PLANE_IP:-${CONTROL_PLANE_HOST:-}}}"
REGISTRY_PORT="${REGISTRY_NODEPORT:-${REGISTRY_EXTERNAL_PORT:-30500}}"
if [[ -n "${REGISTRY_HOST}" ]] && curl -s --max-time 5 "http://${REGISTRY_HOST}:${REGISTRY_PORT}/v2/_catalog" >/dev/null 2>&1; then
    echo -e "  ${GREEN}✓${NC} Registry reachable via NodePort"
    ((CHECKS_PASSED++))
else
    echo -e "  ${YELLOW}⚠${NC} Registry NodePort check skipped or failed (config/global host missing or port-forward needed)"
fi

# Development Tools
section "Development Tools (Optional)"
check "pre-commit installed" "command -v pre-commit" || true
check "go installed" "command -v go" || true
check "python3 installed" "command -v python3" || true

# Namespaces
section "Project Namespaces"
for ns in ci monitoring registry llama-box-system; do
    check "Namespace $ns exists" "kubectl get ns $ns"
done

# Inference Fleet
section "Inference Fleet (llama-box)"
check "Eco tier (0.5B) running" "kubectl get pods -n llama-box-system -l tier=eco --no-headers | grep -q Running"
check "Performance tier (2B-VL) running" "kubectl get pods -n llama-box-system -l tier=performance --no-headers | grep -q Running"
check "Distributed tier (32B) running or standby-ready" "distributed_tier_ready"
check "LiteLLM gateway running" "kubectl get pods -n llama-box-system -l app=litellm --no-headers | grep -q Running"

# Summary
echo ""
echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
if [ "$CHECKS_FAILED" -eq 0 ]; then
    echo -e "${GREEN}${BOLD}  ✓ All $CHECKS_PASSED checks passed! Environment is ready.${NC}"
    echo ""
    echo -e "${CYAN}  Quick Start Commands:${NC}"
    echo -e "    cd deploy/k3s"
    echo -e "    make help              # See all available commands"
    echo -e "    make cluster-doctor    # Check cluster health"
    echo -e "    make ns                # See namespace overview"
else
    echo -e "${YELLOW}${BOLD}  ⚠ $CHECKS_PASSED passed, $CHECKS_FAILED failed${NC}"
    echo ""
    echo -e "${CYAN}  Troubleshooting:${NC}"
    echo -e "    - Run: make cluster-doctor"
    echo -e "    - Check: docs/2_how-to/dev/Environment_Setup.md"
fi
echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
echo ""

exit $CHECKS_FAILED
