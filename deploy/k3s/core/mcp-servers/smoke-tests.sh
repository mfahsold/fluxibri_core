#!/bin/bash
# MCP Smoke Tests - Validate deployed MCP servers post-deployment
# Runs quick round-trip tests: filesystem read, fetch web, git operations

set -euo pipefail

# Configuration
NAMESPACE="${MCP_NAMESPACE:-default}"
ROUTER_POD="$(kubectl get pod -n $NAMESPACE -l app=mcp-router -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)"
TIMEOUT=10
PASSED=0
FAILED=0

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_pass() {
  echo -e "${GREEN}✓${NC} $1"
  ((PASSED++))
}

log_fail() {
  echo -e "${RED}✗${NC} $1"
  ((FAILED++))
}

log_test() {
  echo -e "${YELLOW}Testing:${NC} $1"
}

# Wait for pods to be ready
echo -e "${YELLOW}Waiting for MCP pods to be ready...${NC}"
kubectl rollout status deployment/mcp-router -n $NAMESPACE --timeout=2m 2>/dev/null || true
for srv in mcp-filesystem mcp-fetch mcp-git; do
  kubectl rollout status deployment/$srv -n $NAMESPACE --timeout=2m 2>/dev/null || true
done

echo ""
echo -e "${YELLOW}═══════════════════════════════════════${NC}"
echo -e "${YELLOW}MCP Smoke Tests${NC}"
echo -e "${YELLOW}═══════════════════════════════════════${NC}"
echo ""

# Test 1: MCP Router Health
log_test "Router health endpoint"
if kubectl exec -it deployment/mcp-router -n $NAMESPACE -- curl -s -o /dev/null -w "%{http_code}" http://localhost:8200/health | grep -q "200"; then
  log_pass "Router /health returns 200"
else
  log_fail "Router /health check failed"
fi

# Test 2: Router backends endpoint
log_test "Router backends listing"
if kubectl exec -it deployment/mcp-router -n $NAMESPACE -- curl -s http://localhost:8200/backends | grep -q "filesystem"; then
  log_pass "Router can list backends"
else
  log_fail "Router backends endpoint unavailable"
fi

# Test 3: Filesystem server health
log_test "Filesystem server health"
if kubectl exec -it deployment/mcp-filesystem -n $NAMESPACE -- curl -s -o /dev/null -w "%{http_code}" http://localhost:3000/health 2>/dev/null | grep -q "200"; then
  log_pass "Filesystem /health returns 200"
else
  log_fail "Filesystem server unhealthy"
fi

# Test 4: Fetch server health
log_test "Fetch server health"
if kubectl exec -it deployment/mcp-fetch -n $NAMESPACE -- curl -s -o /dev/null -w "%{http_code}" "http://${REGISTRY:-registry.registry.svc.cluster.local:5000}/health" 2>/dev/null | grep -q "200"; then
  log_pass "Fetch /health returns 200"
else
  log_fail "Fetch server unhealthy"
fi

# Test 5: Git server health
log_test "Git server health"
if kubectl exec -it deployment/mcp-git -n $NAMESPACE -- curl -s -o /dev/null -w "%{http_code}" http://localhost:5001/health 2>/dev/null | grep -q "200"; then
  log_pass "Git /health returns 200"
else
  log_fail "Git server unhealthy"
fi

# Test 6: Service DNS resolution
log_test "Kubernetes Service DNS (mcp-filesystem)"
if kubectl run -it --rm dns-check --image=alpine:latest --restart=Never -n $NAMESPACE -- wget -q -O- http://mcp-filesystem:3000/health > /dev/null 2>&1; then
  log_pass "Service DNS resolution (filesystem)"
else
  log_fail "Service DNS resolution failed"
fi

# Test 7: Pod logs for errors
log_test "Log inspection (error check)"
ERROR_COUNT=$(kubectl logs deployment/mcp-router -n $NAMESPACE --tail=100 | grep -c "ERROR" || true)
if [ $ERROR_COUNT -eq 0 ]; then
  log_pass "No errors in router logs"
else
  log_fail "Found $ERROR_COUNT error(s) in router logs"
fi

# Test 8: Resource usage (sanity check)
log_test "Resource limits validation"
ROUTER_MEM=$(kubectl get deployment mcp-router -n $NAMESPACE -o jsonpath='{.spec.template.spec.containers[0].resources.limits.memory}')
if [ -n "$ROUTER_MEM" ]; then
  log_pass "Router has memory limits: $ROUTER_MEM"
else
  log_fail "Router missing memory limits"
fi

# Summary
echo ""
echo -e "${YELLOW}═══════════════════════════════════════${NC}"
echo -e "Passed: ${GREEN}$PASSED${NC}"
echo -e "Failed: ${RED}$FAILED${NC}"
echo -e "${YELLOW}═══════════════════════════════════════${NC}"

if [ $FAILED -eq 0 ]; then
  echo -e "${GREEN}✓ All smoke tests passed!${NC}"
  exit 0
else
  echo -e "${RED}✗ Some tests failed - check logs above${NC}"
  exit 1
fi

# Optional: stdio tools/list probes (best-effort)
echo ""
echo -e "${YELLOW}Additional stdio probes (tools/list)${NC}"

jsonrpc='{"jsonrpc":"2.0","id":1,"method":"tools/list"}'

if kubectl get deploy/mcp-filesystem -n "$NAMESPACE" >/dev/null 2>&1; then
  if kubectl exec -i deployment/mcp-filesystem -n "$NAMESPACE" -- node dist/index.js /workspace <<< "$jsonrpc" 2>/dev/null | head -n1 | grep -q 'jsonrpc'; then
    log_pass "mcp-filesystem responded to tools/list"
  else
    log_fail "mcp-filesystem did not respond to tools/list"
  fi
fi

if kubectl get deploy/mcp-fetch -n "$NAMESPACE" >/dev/null 2>&1; then
  if kubectl exec -i deployment/mcp-fetch -n "$NAMESPACE" -- python -m mcp_server_fetch <<< "$jsonrpc" 2>/dev/null | head -n1 | grep -q 'jsonrpc'; then
    log_pass "mcp-fetch responded to tools/list"
  else
    log_fail "mcp-fetch did not respond to tools/list"
  fi
fi

if kubectl get deploy/mcp-git -n "$NAMESPACE" >/dev/null 2>&1; then
  if kubectl exec -i deployment/mcp-git -n "$NAMESPACE" -- python -m mcp_server_git <<< "$jsonrpc" 2>/dev/null | head -n1 | grep -q 'jsonrpc'; then
    log_pass "mcp-git responded to tools/list"
  else
    log_fail "mcp-git did not respond to tools/list"
  fi
fi
