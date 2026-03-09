#!/bin/bash
# Cluster Doctor - Quick health diagnosis for developers
# Usage: ./scripts/ops/cluster-doctor.sh [--fix]
#
# Shows all cluster issues at a glance and optionally fixes them

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m'
BOLD='\033[1m'

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CONFIG_GLOBAL_LIB="${SCRIPT_DIR}/lib/config_global.sh"

FIX_MODE="${1:-}"
ISSUES_FOUND=0

if [[ -f "$CONFIG_GLOBAL_LIB" ]]; then
    # shellcheck source=/dev/null
    source "$CONFIG_GLOBAL_LIB"
fi

header() {
    echo ""
    echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    echo -e "${CYAN}  🩺 Cluster Doctor - Developer Health Check${NC}"
    echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    echo ""
}

section() {
    echo -e "${BLUE}▶ $1${NC}"
}

ok() {
    echo -e "  ${GREEN}✓${NC} $1"
}

warn() {
    echo -e "  ${YELLOW}⚠${NC} $1"
    ((ISSUES_FOUND++)) || true
}

error() {
    echo -e "  ${RED}✗${NC} $1"
    ((ISSUES_FOUND++)) || true
}

info() {
    echo -e "  ${CYAN}ℹ${NC} $1"
}

load_config_global() {
    if ! declare -F config_global_export >/dev/null 2>&1; then
        return 0
    fi

    eval "$(config_global_export 2>/dev/null || true)"
}

# Check node health
check_nodes() {
    section "Node Health"

    local total=$(kubectl get nodes --no-headers | wc -l)
    local ready=$(kubectl get nodes --no-headers | grep -c " Ready" || echo 0)
    local not_ready=$((total - ready))

    if [ "$not_ready" -eq 0 ]; then
        ok "All $total nodes are Ready"
    else
        error "$not_ready of $total nodes are NOT Ready"
        kubectl get nodes | grep -v " Ready" | tail -n +2
    fi
}

# Check for failing pods
check_pods() {
    section "Pod Health"

    local total
    total=$(kubectl get pods -A --no-headers 2>/dev/null | wc -l)
    total=${total:-0}
    local failing
    failing=$(kubectl get pods -A --no-headers 2>/dev/null | grep -cvE "Running|Completed|Succeeded" || true)
    failing=${failing:-0}

    if [ "$failing" -eq 0 ]; then
        ok "All $total pods are healthy"
    else
        error "$failing pods are failing:"
        echo ""
        kubectl get pods -A | grep -vE "Running|Completed|Succeeded|STATUS" | head -15
        echo ""

        if [ "$FIX_MODE" == "--fix" ]; then
            info "Attempting to fix failing pods..."
            # Delete pods in ImagePullBackOff (they'll be recreated)
            kubectl get pods -A -o json | jq -r '.items[] | select(.status.phase != "Running" and .status.phase != "Succeeded") | "\(.metadata.namespace) \(.metadata.name)"' | while read ns pod; do
                if kubectl get pod -n "$ns" "$pod" -o jsonpath='{.status.containerStatuses[0].state.waiting.reason}' 2>/dev/null | grep -q "ImagePullBackOff"; then
                    echo "  Deleting pod $ns/$pod (ImagePullBackOff)..."
                    kubectl delete pod -n "$ns" "$pod" --grace-period=0 --force 2>/dev/null || true
                fi
            done
        fi
    fi
}

# Check registry connectivity
check_registry() {
    load_config_global

    local detected_ip
    detected_ip="$(kubectl get nodes -l node-role.kubernetes.io/control-plane -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)"
    if [[ -z "$detected_ip" ]]; then
        detected_ip="$(kubectl get nodes -l node-role.kubernetes.io/master -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)"
    fi

    local registry_host="${REGISTRY_EXTERNAL_IP:-${CONTROL_PLANE_IP:-${CONTROL_PLANE_HOST:-$detected_ip}}}"
    local registry_port="${REGISTRY_NODEPORT:-${REGISTRY_EXTERNAL_PORT:-30500}}"

    if [[ -z "$registry_host" ]]; then
        warn "Could not resolve registry NodePort host from config-global.yaml or cluster state."
        return
    fi

    if curl -s --max-time 3 "http://${registry_host}:${registry_port}/v2/_catalog" >/dev/null 2>&1; then
        ok "Registry reachable via NodePort (${registry_host}:${registry_port})"
        local images
        images=$(curl -s "http://${registry_host}:${registry_port}/v2/_catalog" 2>/dev/null | jq -r '.repositories | length' 2>/dev/null || echo "?")
        info "$images images in registry"
    else
        error "Registry NOT reachable via NodePort"
        info "Try: kubectl port-forward -n registry svc/registry 5000:5000"
    fi
}

# Check storage
check_storage() {
    section "Storage Health"

    local orphaned
    orphaned=$(kubectl get pv --no-headers 2>/dev/null | grep -c "Released" || true)
    orphaned=${orphaned:-0}
    local pending_wait=0
    local actionable=0
    local standby_pvcs=""
    local failing_pvcs=""
    local ns name phase storage_class mode

    while IFS=$'\t' read -r ns name phase storage_class; do
        [[ -z "$ns" ]] && continue

        case "$phase" in
            Lost)
                actionable=$((actionable + 1))
                failing_pvcs+="    ${ns}/${name} (Lost)\n"
                ;;
            Pending)
                mode=""
                if [[ -n "$storage_class" ]]; then
                    mode="$(kubectl get storageclass "$storage_class" -o jsonpath='{.volumeBindingMode}' 2>/dev/null || true)"
                fi
                if [[ "$mode" == "WaitForFirstConsumer" ]]; then
                    pending_wait=$((pending_wait + 1))
                    standby_pvcs+="    ${ns}/${name} (${storage_class})\n"
                else
                    actionable=$((actionable + 1))
                    if [[ -n "$storage_class" ]]; then
                        failing_pvcs+="    ${ns}/${name} (${storage_class})\n"
                    else
                        failing_pvcs+="    ${ns}/${name}\n"
                    fi
                fi
                ;;
        esac
    done < <(kubectl get pvc -A -o jsonpath='{range .items[*]}{.metadata.namespace}{"\t"}{.metadata.name}{"\t"}{.status.phase}{"\t"}{.spec.storageClassName}{"\n"}{end}' 2>/dev/null)

    if [ "$orphaned" -eq 0 ]; then
        ok "No orphaned PersistentVolumes"
    else
        warn "$orphaned PVs in Released state (orphaned)"
        kubectl get pv | grep Released | awk '{print "    " $1 " (" $2 ")"}'

        if [ "$FIX_MODE" == "--fix" ]; then
            info "Retain volumes require manual reclaim: verify data, delete the stale PV object, clean or re-register the backing storage, then create a fresh PV if you want to reuse it."
        fi
    fi

    if [ "$pending_wait" -gt 0 ]; then
        info "$pending_wait PVCs are Pending with WaitForFirstConsumer (standby until a consumer Pod is scheduled)"
        printf "%b" "$standby_pvcs"
    fi

    if [ "$actionable" -eq 0 ]; then
        ok "No actionable PVC binding failures"
    else
        error "$actionable PVCs are Pending or Lost for actionable reasons"
        printf "%b" "$failing_pvcs"
    fi
}

# Check CI/CD
check_cicd() {
    section "CI/CD Health (Tekton)"

    if ! kubectl get ns tekton-pipelines >/dev/null 2>&1; then
        info "Tekton not installed (optional / not part of the current baseline)"
        return
    fi

    local recent_runs
    recent_runs=$(kubectl get pipelineruns -n ci --no-headers 2>/dev/null | wc -l || true)
    recent_runs=${recent_runs:-0}
    local failed_runs
    failed_runs=$(kubectl get pipelineruns -n ci --no-headers 2>/dev/null | grep -c "False" || true)
    failed_runs=${failed_runs:-0}

    if [ "$recent_runs" -eq 0 ]; then
        info "No recent pipeline runs"
    elif [ "$failed_runs" -gt 0 ]; then
        warn "$failed_runs of $recent_runs recent pipelines failed"
        kubectl get pipelineruns -n ci 2>/dev/null | grep False | tail -3 | awk '{print "    " $1 " - " $2}'
    else
        ok "All $recent_runs recent pipelines succeeded"
    fi
}

# Check resource usage
check_resources() {
    section "Resource Usage"

    if ! kubectl top nodes >/dev/null 2>&1; then
        warn "Metrics server not available"
        return
    fi

    # Check for high CPU/memory nodes
    local high_cpu=$(kubectl top nodes --no-headers 2>/dev/null | awk '$3 > 80 {print $1}' | wc -l)
    local high_mem=$(kubectl top nodes --no-headers 2>/dev/null | awk '$5 > 80 {print $1}' | wc -l)

    if [ "$high_cpu" -gt 0 ]; then
        warn "$high_cpu nodes have >80% CPU usage"
    else
        ok "CPU usage normal across all nodes"
    fi

    if [ "$high_mem" -gt 0 ]; then
        warn "$high_mem nodes have >80% memory usage"
    else
        ok "Memory usage normal across all nodes"
    fi
}

# Check key services
check_services() {
    section "Key Services"

    # Traefik
    if kubectl rollout status deployment/traefik -n kube-system --timeout=30s >/dev/null 2>&1; then
        ok "Traefik ingress controller running"
    else
        error "Traefik ingress controller rollout unhealthy"
    fi

    # CoreDNS
    if kubectl get pods -n kube-system -l k8s-app=kube-dns --no-headers 2>/dev/null | grep -q Running; then
        ok "CoreDNS running"
    else
        error "CoreDNS NOT running"
    fi

    # Registry
    if kubectl get pods -n registry -l app=registry --no-headers 2>/dev/null | grep -q Running; then
        ok "Container registry running"
    else
        error "Container registry NOT running"
    fi
}

# Summary
summary() {
    echo ""
    echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    if [ "$ISSUES_FOUND" -eq 0 ]; then
        echo -e "${GREEN}${BOLD}  ✓ Cluster is healthy! No issues found.${NC}"
    else
        echo -e "${YELLOW}${BOLD}  ⚠ Found $ISSUES_FOUND issue(s) requiring attention${NC}"
        if [ "$FIX_MODE" != "--fix" ]; then
            echo -e "${CYAN}  Run with --fix to attempt automatic repairs${NC}"
        fi
    fi
    echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    echo ""
}

# Main
header
check_nodes
check_pods
check_registry
check_storage
check_cicd
check_resources
check_services
summary

exit $ISSUES_FOUND
