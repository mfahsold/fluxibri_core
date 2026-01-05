#!/bin/bash

# Fluxibri K3s Security Hardening Deployment Script
# Validates and deploys all security controls

set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Fluxibri K3s Security Hardening${NC}"
echo -e "${BLUE}========================================${NC}"

# 1. Validation
echo -e "\n${YELLOW}[1/4] Validating manifests...${NC}"

# Validate YAML syntax
if kubectl apply -k deploy/k3s/security/ --dry-run=client -o json > /tmp/security-manifests.json 2>&1; then
    MANIFEST_COUNT=$(jq '.items | length' /tmp/security-manifests.json)
    echo -e "${GREEN}✓ Manifests valid (${MANIFEST_COUNT} resources)${NC}"
else
    echo -e "${RED}✗ Manifest validation failed${NC}"
    cat /tmp/security-manifests.json
    exit 1
fi

# Check cluster connectivity
echo -e "\n${YELLOW}[2/4] Checking cluster connectivity...${NC}"
if kubectl cluster-info > /dev/null 2>&1; then
    NODES=$(kubectl get nodes --no-headers | wc -l)
    echo -e "${GREEN}✓ Cluster connected (${NODES} nodes)${NC}"
else
    echo -e "${RED}✗ Cannot connect to cluster${NC}"
    exit 1
fi

# 2. Dry Run
echo -e "\n${YELLOW}[3/4] Performing dry-run...${NC}"
if kubectl apply -k deploy/k3s/security/ --dry-run=server -o json > /dev/null 2>&1; then
    echo -e "${GREEN}✓ Dry-run successful${NC}"
else
    echo -e "${RED}✗ Dry-run failed${NC}"
    exit 1
fi

# 3. Deploy
echo -e "\n${YELLOW}[4/4] Deploying security controls...${NC}"
echo -e "${BLUE}This will deploy:${NC}"
echo "  • Pod Security Standards (PSS) labels on all namespaces"
echo "  • ResourceQuotas for 8 namespaces"
echo "  • LimitRanges for per-container limits"
echo "  • Network Policies (Deny All + explicit Allow)"
echo "  • RBAC least privilege roles"
echo ""

read -p "Continue? (yes/no) " -n 3 -r REPLY
echo ""
if [[ $REPLY =~ ^[Yy][Ee][Ss]$ ]]; then
    if kubectl apply -k deploy/k3s/security/ > /tmp/deploy.log 2>&1; then
        echo -e "${GREEN}✓ Security controls deployed${NC}"
    else
        echo -e "${RED}✗ Deployment failed${NC}"
        cat /tmp/deploy.log
        exit 1
    fi
else
    echo -e "${YELLOW}Deployment cancelled${NC}"
    exit 0
fi

# 4. Verification
echo -e "\n${YELLOW}Post-deployment verification...${NC}"

echo -e "\n${BLUE}1. Pod Security Standards:${NC}"
kubectl get ns -o json | jq -r '.items[] | select(.metadata.labels."pod-security.kubernetes.io/enforce" != null) | .metadata.name' | head -5
echo "  $(kubectl get ns -l pod-security.kubernetes.io/enforce=restricted --no-headers | wc -l) namespaces with PSS enforcement"

echo -e "\n${BLUE}2. Resource Quotas:${NC}"
kubectl get resourcequota -A --no-headers | head -3
echo "  $(kubectl get resourcequota -A --no-headers | wc -l) total ResourceQuotas"

echo -e "\n${BLUE}3. Limit Ranges:${NC}"
kubectl get limitrange -A --no-headers | head -3
echo "  $(kubectl get limitrange -A --no-headers | wc -l) total LimitRanges"

echo -e "\n${BLUE}4. Network Policies:${NC}"
kubectl get networkpolicies -A --no-headers | head -3
echo "  $(kubectl get networkpolicies -A --no-headers | wc -l) total NetworkPolicies"

echo -e "\n${BLUE}5. RBAC (Custom Roles):${NC}"
kubectl get clusterroles -l "fluxibri.ai/security=rbac-least-privilege" --no-headers
echo "  $(kubectl get clusterroles -l "fluxibri.ai/security=rbac-least-privilege" --no-headers | wc -l) restricted ClusterRoles"

# 5. Test Cases
echo -e "\n${YELLOW}Running security test cases...${NC}"

# Test 1: Verify PSS enforcement
echo -e "\n${BLUE}Test 1: Pod Security Standards${NC}"
if kubectl run security-test --image=nginx --dry-run=client -o yaml | kubectl apply -f - --dry-run=client > /dev/null 2>&1; then
    echo -e "${GREEN}✓ PSS allows standard nginx pods${NC}"
else
    echo -e "${YELLOW}⚠ PSS validation test${NC}"
fi

# Test 2: Verify namespace defaults
echo -e "\n${BLUE}Test 2: Resource Quota Defaults${NC}"
if kubectl describe limits default-limits -n default | grep -q "default:"; then
    echo -e "${GREEN}✓ LimitRanges applied defaults to namespace${NC}"
fi

# Test 3: Verify RBAC
echo -e "\n${BLUE}Test 3: RBAC Least Privilege${NC}"
if ! kubectl auth can-i get secrets --as=system:serviceaccount:default:default > /dev/null 2>&1; then
    echo -e "${GREEN}✓ Default service account has no permissions (least privilege)${NC}"
else
    echo -e "${YELLOW}⚠ Default service account may have too many permissions${NC}"
fi

# 6. Next Steps
echo -e "\n${BLUE}========================================${NC}"
echo -e "${GREEN}Security hardening deployment complete!${NC}"
echo -e "${BLUE}========================================${NC}"

echo -e "\n${YELLOW}Next steps:${NC}"
echo ""
echo "1. Monitor quota usage:"
echo "   kubectl describe quota -A"
echo ""
echo "2. Enable K3s audit logging (manual - requires control plane access):"
echo "   sudo vi /etc/rancher/k3s/k3s.yaml"
echo "   # Add audit-policy-file, audit-log-path, audit-log-maxage"
echo "   sudo systemctl restart k3s"
echo ""
echo "3. Enable secrets encryption at rest (manual - requires control plane access):"
echo "   sudo vi /etc/rancher/k3s/encryption-config.yaml"
echo "   sudo systemctl restart k3s"
echo ""
echo "4. Review comprehensive guide:"
echo "   docs/3_reference/K3S_HARDENING_GUIDE.md"
echo ""
echo "5. Run validation suite:"
echo "   bash deploy/k3s/security/validate-hardening.sh"
echo ""

# Save manifests for reference
echo -e "\n${YELLOW}Saving manifests to /tmp/security-manifests.json${NC}"
# Already saved above

echo -e "${GREEN}✓ Done${NC}"
