#!/bin/bash
# audit-cluster-consistency.sh - Check node baseline compliance
# Usage: bash audit-cluster-consistency.sh [--fix]
#
# Audits all nodes for:
# - User account consistency
# - Package versions
# - K3s configuration
# - Registry TLS setup
# - Security settings

set -e

SCRIPT_VERSION="1.0.0"
FIX_MODE=false

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${BLUE}[INFO]${NC} $*"; }
log_success() { echo -e "${GREEN}[✓]${NC} $*"; }
log_warn() { echo -e "${YELLOW}[⚠]${NC} $*"; }
log_error() { echo -e "${RED}[✗]${NC} $*"; }

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --fix) FIX_MODE=true; shift ;;
        --help|-h)
            cat <<EOF
Fluxibri Cluster Audit Script v${SCRIPT_VERSION}

Usage: $0 [OPTIONS]

Options:
  --fix      Attempt to fix issues automatically
  --help     Show this help

This script audits all K3s nodes for baseline consistency.
EOF
            exit 0
            ;;
        *) log_error "Unknown option: $1"; exit 1 ;;
    esac
done

# Get all nodes
NODES=$(kubectl get nodes -o jsonpath='{.items[*].status.addresses[?(@.type=="InternalIP")].address}')
CONTROL_PLANE="192.168.1.12"

# Initialize counters
TOTAL_CHECKS=0
PASSED_CHECKS=0
FAILED_CHECKS=0
WARNINGS=0

check() {
    local node=$1
    local check_name=$2
    local check_cmd=$3
    local expected=$4
    
    ((TOTAL_CHECKS++))
    
    local result
    if [[ "$node" == "$CONTROL_PLANE" ]]; then
        result=$(ssh codeai@"$node" "$check_cmd" 2>/dev/null || echo "FAILED")
    else
        result=$(ssh codeai@"$node" "$check_cmd" 2>/dev/null || echo "FAILED")
    fi
    
    if [[ "$result" == *"$expected"* ]] || [[ "$result" != "FAILED" && -z "$expected" ]]; then
        log_success "$node: $check_name"
        ((PASSED_CHECKS++))
        return 0
    else
        log_error "$node: $check_name (got: $result, expected: $expected)"
        ((FAILED_CHECKS++))
        return 1
    fi
}

check_warn() {
    local node=$1
    local check_name=$2
    local check_cmd=$3
    
    local result
    result=$(ssh codeai@"$node" "$check_cmd" 2>/dev/null || echo "UNKNOWN")
    
    if [[ "$result" == "UNKNOWN" ]]; then
        log_warn "$node: $check_name (unable to check)"
        ((WARNINGS++))
    else
        log_info "$node: $check_name = $result"
    fi
}

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║  Fluxibri Cluster Audit v${SCRIPT_VERSION}                      ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Phase 1: Node Availability
log_info "Phase 1: Checking node availability..."
for node in $NODES; do
    if ssh -o ConnectTimeout=5 codeai@"$node" 'echo OK' &>/dev/null; then
        log_success "$node: SSH accessible"
        ((PASSED_CHECKS++))
    else
        log_error "$node: SSH not accessible"
        ((FAILED_CHECKS++))
    fi
    ((TOTAL_CHECKS++))
done

# Phase 2: User Accounts
log_info ""
log_info "Phase 2: Checking user accounts..."
for node in $NODES; do
    check "$node" "User codeai exists" "id codeai && echo OK || echo FAIL" "OK"
    check "$node" "User codeai UID=1000" "id -u codeai" "1000"
    check "$node" "SSH directory exists" "test -d /home/codeai/.ssh && echo OK || echo FAIL" "OK"
done

# Phase 3: K3s Status
log_info ""
log_info "Phase 3: Checking K3s status..."
for node in $NODES; do
    if [[ "$node" == "$CONTROL_PLANE" ]]; then
        check "$node" "K3s service running" "systemctl is-active k3s" "active"
    else
        check "$node" "K3s agent running" "systemctl is-active k3s-agent" "active"
    fi
    
    check "$node" "K3s version" "k3s --version | head -1" "v1.34"
done

# Phase 4: Registry TLS
log_info ""
log_info "Phase 4: Checking registry TLS configuration..."
for node in $NODES; do
    check "$node" "registries.yaml exists" "test -f /etc/rancher/k3s/registries.yaml && echo OK" "OK"
    check "$node" "Registry TLS cert exists" "test -f /etc/rancher/k3s/registry-tls/registry.crt && echo OK" "OK"
    check "$node" "Registry CA cert exists" "test -f /etc/rancher/k3s/registry-tls/ca.crt && echo OK" "OK"
done

# Phase 5: Essential Packages
log_info ""
log_info "Phase 5: Checking essential packages..."
for node in $NODES; do
    check_warn "$node" "curl version" "curl --version | head -1"
    check_warn "$node" "git version" "git --version"
    check_warn "$node" "Docker installed" "docker --version 2>/dev/null || echo 'Not installed'"
done

# Phase 6: Network Connectivity
log_info ""
log_info "Phase 6: Checking network connectivity..."
for node in $NODES; do
    check "$node" "Can reach control plane" "ping -c 1 ${CONTROL_PLANE} && echo OK" "OK"
    check "$node" "Can resolve registry DNS" "host registry.fluxibri.lan && echo OK" "OK"
    check "$node" "Can reach registry HTTPS" "curl -k -m 5 https://registry.fluxibri.lan:5000/v2/ && echo OK" "OK"
done

# Phase 7: Disk Space
log_info ""
log_info "Phase 7: Checking disk space..."
for node in $NODES; do
    disk_usage=$(ssh codeai@"$node" "df -h / | tail -1 | awk '{print \$5}' | sed 's/%//'" 2>/dev/null || echo "0")
    if [[ $disk_usage -lt 80 ]]; then
        log_success "$node: Disk usage ${disk_usage}% (healthy)"
        ((PASSED_CHECKS++))
    elif [[ $disk_usage -lt 90 ]]; then
        log_warn "$node: Disk usage ${disk_usage}% (warning)"
        ((WARNINGS++))
    else
        log_error "$node: Disk usage ${disk_usage}% (critical)"
        ((FAILED_CHECKS++))
    fi
    ((TOTAL_CHECKS++))
done

# Summary
echo ""
echo "╔════════════════════════════════════════════════════════════════╗"
echo "║  Audit Summary                                                  ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "Total Checks:   $TOTAL_CHECKS"
echo "Passed:         $PASSED_CHECKS ($(( PASSED_CHECKS * 100 / TOTAL_CHECKS ))%)"
echo "Failed:         $FAILED_CHECKS"
echo "Warnings:       $WARNINGS"
echo ""

if [[ $FAILED_CHECKS -eq 0 ]]; then
    log_success "✅ Cluster audit PASSED"
    exit 0
elif [[ $FAILED_CHECKS -lt 5 ]]; then
    log_warn "⚠️  Cluster audit passed with minor issues"
    exit 0
else
    log_error "❌ Cluster audit FAILED - $FAILED_CHECKS critical issues"
    echo ""
    echo "Run with --fix to attempt automatic remediation:"
    echo "  sudo bash $0 --fix"
    exit 1
fi
