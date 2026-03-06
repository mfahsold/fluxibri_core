#!/bin/bash
#
# Cognee Smoke Tests
# ==================
# Quick validation that Cognee services are operational
#
# Usage:
#   ./test_cognee_smoke.sh
#
# Exit codes:
#   0 - All tests passed
#   1 - At least one test failed

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

TESTS_PASSED=0
TESTS_FAILED=0

# Helper functions
log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }

test_passed() {
    ((TESTS_PASSED++))
    log_info "✓ $1"
}

test_failed() {
    ((TESTS_FAILED++))
    log_error "✗ $1"
}

# =======================
# Test 1: Cognee MCP Health
# =======================
log_info "Test 1: Cognee MCP Health Check"
if curl -sf http://localhost:8000/health > /dev/null 2>&1; then
    RESPONSE=$(curl -s http://localhost:8000/health)
    if echo "$RESPONSE" | grep -q "ok\|healthy"; then
        test_passed "Cognee MCP is healthy"
    else
        test_failed "Cognee MCP returned unexpected response: $RESPONSE"
    fi
else
    test_failed "Cognee MCP health endpoint not reachable"
fi

# =======================
# Test 2: Graph Visualizer Health
# =======================
log_info "Test 2: Graph Visualizer Health Check"
if curl -sf http://localhost:8001/health > /dev/null 2>&1; then
    RESPONSE=$(curl -s http://localhost:8001/health)
    if echo "$RESPONSE" | grep -q "healthy"; then
        test_passed "Graph Visualizer is healthy"
    else
        test_failed "Graph Visualizer returned unexpected response: $RESPONSE"
    fi
else
    test_failed "Graph Visualizer health endpoint not reachable"
fi

# =======================
# Test 3: Docker Containers Running
# =======================
log_info "Test 3: Docker Containers Status"

# Check cognee-mcp
if docker ps --filter "name=fluxibri-cognee-mcp" --filter "status=running" | grep -q "cognee-mcp"; then
    test_passed "cognee-mcp container is running"
else
    test_failed "cognee-mcp container is not running"
fi

# Check cognee-graph-visualizer
if docker ps --filter "name=fluxibri-cognee-graph-visualizer" --filter "status=running" | grep -q "cognee-graph-visualizer"; then
    test_passed "cognee-graph-visualizer container is running"
else
    test_failed "cognee-graph-visualizer container is not running"
fi

# =======================
# Test 4: Multi-User Mode Enabled
# =======================
log_info "Test 4: Multi-User Mode Configuration"

# Check environment variable in cognee-mcp
if docker exec fluxibri-cognee-mcp printenv | grep -q "ENABLE_BACKEND_ACCESS_CONTROL=true"; then
    test_passed "Multi-User Mode is enabled (ENABLE_BACKEND_ACCESS_CONTROL=true)"
else
    test_failed "Multi-User Mode is NOT enabled"
fi

# =======================
# Test 5: LiteLLM Integration
# =======================
log_info "Test 5: LiteLLM MCP Server Configuration"

# Check if LiteLLM is running
if curl -sf http://localhost:4000/health > /dev/null 2>&1; then
    test_passed "LiteLLM proxy is reachable"
    
    # Check MCP_SERVERS environment variable
    if docker exec fluxibri-litellm printenv | grep -q "cognee"; then
        test_passed "LiteLLM has Cognee MCP configuration"
    else
        test_failed "LiteLLM missing Cognee MCP configuration"
    fi
else
    test_failed "LiteLLM health endpoint not reachable"
fi

# =======================
# Test 6: Data Persistence
# =======================
log_info "Test 6: Data Volume Persistence"

# Check if cognee-data volume exists
if docker volume ls | grep -q "cognee-data"; then
    test_passed "cognee-data volume exists"
    
    # Check if volume is mounted
    if docker inspect fluxibri-cognee-mcp | grep -q "cognee-data"; then
        test_passed "cognee-data volume is mounted"
    else
        test_failed "cognee-data volume is not mounted"
    fi
else
    test_failed "cognee-data volume does not exist"
fi

# =======================
# Test 7: Network Connectivity
# =======================
log_info "Test 7: Inter-Service Network Connectivity"

# Test if graph-visualizer can reach cognee-mcp
if docker exec fluxibri-cognee-graph-visualizer curl -sf http://cognee-mcp:8000/health > /dev/null 2>&1; then
    test_passed "Graph Visualizer can reach Cognee MCP via internal network"
else
    test_failed "Graph Visualizer cannot reach Cognee MCP"
fi

# =======================
# Summary
# =======================
echo ""
echo "======================================"
echo "Cognee Smoke Test Summary"
echo "======================================"
echo -e "${GREEN}Passed:${NC} $TESTS_PASSED"
echo -e "${RED}Failed:${NC} $TESTS_FAILED"
echo "======================================"

if [ $TESTS_FAILED -eq 0 ]; then
    log_info "All tests passed! ✓"
    exit 0
else
    log_error "Some tests failed. Check logs above."
    exit 1
fi
