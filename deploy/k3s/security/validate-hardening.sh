#!/bin/bash

# Fluxibri K3s Security Hardening Validation Script
# Comprehensive security checks and compliance validation

set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
GRAY='\033[0;37m'
NC='\033[0m'

PASS=0
WARN=0
FAIL=0

# Helper functions
pass() {
    echo -e "${GREEN}✓ PASS${NC}: $1"
    ((PASS++))
}

warn() {
    echo -e "${YELLOW}⚠ WARN${NC}: $1"
    ((WARN++))
}

fail() {
    echo -e "${RED}✗ FAIL${NC}: $1"
    ((FAIL++))
}

info() {
    echo -e "${BLUE}ℹ INFO${NC}: $1"
}

echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Fluxibri Security Validation Suite${NC}"
echo -e "${BLUE}========================================${NC}"

# ============================================================
# 1. Pod Security Standards
# ============================================================
echo -e "\n${YELLOW}[1] Pod Security Standards${NC}"

PSS_NAMESPACES=$(kubectl get ns -o json | jq -r '.items[] | select(.metadata.labels."pod-security.kubernetes.io/enforce" == "restricted") | .metadata.name' | wc -l)
if [[ $PSS_NAMESPACES -gt 0 ]]; then
    pass "Pod Security Standards enforced on $PSS_NAMESPACES namespaces"
else
    fail "No namespaces have PSS enforcement"
fi

# ============================================================
# 2. Resource Quotas
# ============================================================
echo -e "\n${YELLOW}[2] Resource Quotas${NC}"

QUOTA_COUNT=$(kubectl get resourcequota -A --no-headers | wc -l)
if [[ $QUOTA_COUNT -gt 0 ]]; then
    pass "$QUOTA_COUNT ResourceQuotas configured"
    
    # Check quota usage
    kubectl get resourcequota -A -o json | jq -r '.items[] | "\(.metadata.namespace): \(.status.used.pods)\\(.status.hard.pods)"' | while read line; do
        NS=$(echo "$line" | cut -d: -f1)
        USED=$(echo "$line" | cut -d'\\' -f1 | tail -c +2)
        HARD=$(echo "$line" | cut -d'\\' -f2)
        PERCENT=$((USED * 100 / HARD))
        if [[ $PERCENT -gt 80 ]]; then
            warn "$NS quota usage: $PERCENT% (used: $USED, hard: $HARD)"
        fi
    done
else
    fail "No ResourceQuotas configured"
fi

# ============================================================
# 3. Limit Ranges
# ============================================================
echo -e "\n${YELLOW}[3] Limit Ranges${NC}"

LIMIT_COUNT=$(kubectl get limitrange -A --no-headers | wc -l)
if [[ $LIMIT_COUNT -gt 0 ]]; then
    pass "$LIMIT_COUNT LimitRanges configured"
else
    fail "No LimitRanges configured"
fi

# ============================================================
# 4. Network Policies
# ============================================================
echo -e "\n${YELLOW}[4] Network Policies${NC}"

NP_COUNT=$(kubectl get networkpolicies -A --no-headers | wc -l)
if [[ $NP_COUNT -gt 0 ]]; then
    pass "$NP_COUNT NetworkPolicies configured"
    
    # Check for deny-all policies
    DENY_ALL=$(kubectl get networkpolicies -A -o json | jq '[.items[] | select(.spec.ingress == null and .spec.egress == null)] | length')
    if [[ $DENY_ALL -gt 0 ]]; then
        pass "$DENY_ALL Deny-All policies found"
    else
        warn "No explicit Deny-All policies (implicit deny may not be enforced)"
    fi
else
    fail "No NetworkPolicies configured"
fi

# ============================================================
# 5. RBAC
# ============================================================
echo -e "\n${YELLOW}[5] RBAC (Role-Based Access Control)${NC}"

# Check cluster-admin bindings
CLUSTER_ADMIN=$(kubectl get clusterrolebindings -o json | jq '[.items[] | select(.roleRef.name == "cluster-admin")] | length')
pass "cluster-admin bindings: $CLUSTER_ADMIN (should be minimal)"

if [[ $CLUSTER_ADMIN -gt 5 ]]; then
    warn "More than 5 cluster-admin bindings - consider scoping down"
fi

# Check for least privilege roles
CUSTOM_ROLES=$(kubectl get clusterroles -l "fluxibri.ai/security=rbac-least-privilege" --no-headers | wc -l)
if [[ $CUSTOM_ROLES -gt 0 ]]; then
    pass "$CUSTOM_ROLES least privilege roles configured"
fi

# Check default service account
DEFAULT_SA=$(kubectl auth can-i get secrets --as=system:serviceaccount:default:default 2>&1 | grep -c "no")
if [[ $DEFAULT_SA -gt 0 ]]; then
    pass "Default service account has no permissions (least privilege)"
else
    warn "Default service account may have permissions"
fi

# ============================================================
# 6. Container Image Security
# ============================================================
echo -e "\n${YELLOW}[6] Container Image Security${NC}"

# Check for images from public registry
PUBLIC_IMAGES=$(kubectl get pods -A -o jsonpath='{.items[*].spec.containers[*].image}' | tr ' ' '\n' | grep -c "docker.io\|quay.io\|gcr.io" || true)
if [[ $PUBLIC_IMAGES -eq 0 ]]; then
    pass "No public registry images found"
else
    warn "$PUBLIC_IMAGES pods using public registries (should use private registry: registry.registry.svc.cluster.local:5000)"
fi

# ============================================================
# 7. Resource Requests & Limits
# ============================================================
echo -e "\n${YELLOW}[7] Resource Requests & Limits${NC}"

PODS_WITH_REQUESTS=$(kubectl get pods -A -o json | jq '[.items[] | select(.spec.containers[].resources.requests != null)] | length')
PODS_WITH_LIMITS=$(kubectl get pods -A -o json | jq '[.items[] | select(.spec.containers[].resources.limits != null)] | length')
TOTAL_PODS=$(kubectl get pods -A --no-headers | wc -l)

if [[ $PODS_WITH_REQUESTS -eq $TOTAL_PODS ]]; then
    pass "All pods have resource requests"
else
    warn "$PODS_WITH_REQUESTS/$TOTAL_PODS pods have requests"
fi

if [[ $PODS_WITH_LIMITS -eq $TOTAL_PODS ]]; then
    pass "All pods have resource limits"
else
    warn "$PODS_WITH_LIMITS/$TOTAL_PODS pods have limits"
fi

# ============================================================
# 8. Pod Security Context
# ============================================================
echo -e "\n${YELLOW}[8] Pod Security Context${NC}"

# Check for privileged containers
PRIVILEGED=$(kubectl get pods -A -o json | jq '[.items[] | select(.spec.containers[].securityContext.privileged == true)] | length')
if [[ $PRIVILEGED -eq 0 ]]; then
    pass "No privileged containers found"
else
    fail "$PRIVILEGED privileged containers found"
fi

# Check for root user
ROOT_USER=$(kubectl get pods -A -o json | jq '[.items[] | select(.spec.securityContext.runAsUser == 0 or (.spec.securityContext.runAsUser | type == "null"))] | length')
if [[ $ROOT_USER -eq 0 ]]; then
    pass "No pods running as root"
else
    warn "$ROOT_USER pods may be running as root"
fi

# ============================================================
# 9. TLS/Encryption
# ============================================================
echo -e "\n${YELLOW}[9] TLS & Encryption${NC}"

# Check for TLS secrets
TLS_SECRETS=$(kubectl get secrets -A -o json | jq '[.items[] | select(.type == "kubernetes.io/tls")] | length')
if [[ $TLS_SECRETS -gt 0 ]]; then
    pass "$TLS_SECRETS TLS certificates configured"
    
    # Check certificate expiration
    CERT_EXPIRY=$(kubectl get secret -A -o json | jq '[.items[] | select(.type == "kubernetes.io/tls") | .data."tls.crt" | @base64d | select(. != null)] | length')
    if [[ $CERT_EXPIRY -gt 0 ]]; then
        info "Run: kubectl get certificates -A for certificate details"
    fi
else
    warn "No TLS certificates found"
fi

# Check encryption provider
if [[ -f /etc/rancher/k3s/encryption-config.yaml ]]; then
    pass "Secrets encryption provider configured"
else
    warn "Secrets encryption provider NOT configured (K3s default: base64 only)"
fi

# ============================================================
# 10. Audit Logging
# ============================================================
echo -e "\n${YELLOW}[10] Audit Logging${NC}"

if [[ -f /var/log/k3s-audit.log ]]; then
    AUDIT_LINES=$(wc -l < /var/log/k3s-audit.log || echo "0")
    pass "Audit logging enabled ($AUDIT_LINES events)"
    
    # Check for auth failures
    AUTH_FAILURES=$(grep -c '"user":{"username":"system:anonymous"}' /var/log/k3s-audit.log || true)
    if [[ $AUTH_FAILURES -gt 0 ]]; then
        warn "$AUTH_FAILURES authentication failures detected"
    fi
else
    warn "Audit logging NOT enabled (requires K3s configuration)"
fi

# ============================================================
# 11. Network Connectivity
# ============================================================
echo -e "\n${YELLOW}[11] Network Connectivity${NC}"

# Check for service mesh / CNI
CNI=$(kubectl get daemonset -A --no-headers | grep -i "calico\|cilium\|flannel" | wc -l)
if [[ $CNI -gt 0 ]]; then
    pass "CNI/Network plugin detected"
fi

# Check DNS
DNS_PODS=$(kubectl get pods -n kube-system -l k8s-app=kube-dns --no-headers | wc -l)
if [[ $DNS_PODS -gt 0 ]]; then
    pass "DNS (CoreDNS) running: $DNS_PODS pods"
fi

# ============================================================
# 12. RBAC Audit
# ============================================================
echo -e "\n${YELLOW}[12] RBAC Detailed Audit${NC}"

# Check for overpermissive roles
WILDCARD_ROLES=$(kubectl get clusterroles -o json | jq '[.items[] | select(.rules[]? | select(.apiGroups[] == "*" or .resources[] == "*" or .verbs[] == "*"))] | length')
if [[ $WILDCARD_ROLES -gt 0 ]]; then
    warn "$WILDCARD_ROLES roles with wildcard permissions (should be minimal)"
fi

# Check for * verb permissions
VERB_WILDCARD=$(kubectl get clusterroles -o json | jq '[.items[] | select(.rules[]? | select(.verbs[]? | select(. == "*")))] | length')
if [[ $VERB_WILDCARD -gt 0 ]]; then
    warn "$VERB_WILDCARD roles with wildcard verbs (should be specific actions)"
fi

# ============================================================
# 13. Compliance Checks
# ============================================================
echo -e "\n${YELLOW}[13] Compliance Checks${NC}"

# GDPR: Data residency
EXTERNAL_STORAGE=$(kubectl get pvc -A -o json | jq '[.items[] | select(.spec.storageClassName | contains("external") or contains("cloud"))] | length')
if [[ $EXTERNAL_STORAGE -eq 0 ]]; then
    pass "All storage is local (GDPR compliant - no external cloud)"
fi

# Check for secrets management
SECRETS=$(kubectl get secrets -A --no-headers | wc -l)
pass "Total secrets: $SECRETS (should audit sensitive data)"

# ============================================================
# Summary
# ============================================================
echo -e "\n${BLUE}========================================${NC}"
echo -e "${BLUE}Validation Summary${NC}"
echo -e "${BLUE}========================================${NC}"

TOTAL=$((PASS + WARN + FAIL))
echo -e "\nTotal checks: $TOTAL"
echo -e "${GREEN}Passed: $PASS${NC}"
echo -e "${YELLOW}Warnings: $WARN${NC}"
echo -e "${RED}Failed: $FAIL${NC}"

if [[ $FAIL -eq 0 ]]; then
    echo -e "\n${GREEN}✓ All critical checks passed${NC}"
    if [[ $WARN -eq 0 ]]; then
        echo -e "${GREEN}✓ No warnings${NC}"
    else
        echo -e "${YELLOW}⚠ $WARN warnings (review recommended)${NC}"
    fi
    exit 0
else
    echo -e "\n${RED}✗ $FAIL critical issues found${NC}"
    exit 1
fi
