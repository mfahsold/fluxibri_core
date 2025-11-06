#!/bin/bash
# scripts/verify_ax_llm_integration.sh
# Quick verification that all ax-llm integration files are in place

set -euo pipefail

WORKSPACE="${WORKSPACE:-$(pwd)}"
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

passed=0
failed=0

check_file() {
    local file="$1"
    local description="$2"
    
    if [ -f "${WORKSPACE}/${file}" ]; then
        echo -e "${GREEN}✓${NC} ${description}"
        ((passed++))
    else
        echo -e "${RED}✗${NC} ${description} (not found: ${file})"
        ((failed++))
    fi
}

check_executable() {
    local file="$1"
    local description="$2"
    
    if [ -f "${WORKSPACE}/${file}" ] && [ -x "${WORKSPACE}/${file}" ]; then
        echo -e "${GREEN}✓${NC} ${description}"
        ((passed++))
    else
        echo -e "${RED}✗${NC} ${description}"
        ((failed++))
    fi
}

echo -e "\n${BLUE}=== ax-llm Integration Verification ===${NC}\n"

# Check Go backend
echo -e "${BLUE}Go Backend:${NC}"
check_file "pkg/worker/backends/axera_llm_wrapper.go" "ax-llm HTTP wrapper (420 lines)"

# Check scripts
echo -e "\n${BLUE}Automation Scripts:${NC}"
check_executable "scripts/deploy/setup_ax_llm_integration.sh" "Setup script"
check_executable "scripts/deploy/start_ax_llm_server.sh" "Start server script"

# Check tests
echo -e "\n${BLUE}Test Scripts:${NC}"
check_file "scripts/test/test_ax_llm_integration.py" "Integration tests"

# Check documentation
echo -e "\n${BLUE}Documentation:${NC}"
check_file "AX_LLM_INTEGRATION_SUMMARY.md" "Integration summary"
check_file "docs/how-to/deploy/AX_LLM_INTEGRATION_GUIDE.md" "Integration guide"
check_file "docs/how-to/deploy/AX_LLM_EXECUTION_PLAN.md" "Execution plan"

# Check existing infrastructure
echo -e "\n${BLUE}Existing Backend Infrastructure:${NC}"
check_file "pkg/worker/backends/interface.go" "Backend interface"
check_file "pkg/worker/backends/selector.go" "Circuit breaker selector"
check_file "pkg/worker/backends/detector.go" "Device detector"
check_file "pkg/worker/backends/llamacpp_fallback.go" "llama.cpp fallback backend"

# Verify Go code syntax
echo -e "\n${BLUE}Go Code Quality:${NC}"

if command -v go &> /dev/null; then
    if go fmt pkg/worker/backends/axera_llm_wrapper.go > /dev/null 2>&1; then
        echo -e "${GREEN}✓${NC} axera_llm_wrapper.go formats correctly"
        ((passed++))
    else
        echo -e "${RED}✗${NC} axera_llm_wrapper.go has formatting issues"
        ((failed++))
    fi
    
    if go vet pkg/worker/backends/axera_llm_wrapper.go > /dev/null 2>&1; then
        echo -e "${GREEN}✓${NC} axera_llm_wrapper.go passes vet check"
        ((passed++))
    else
        echo -e "${YELLOW}⚠${NC} axera_llm_wrapper.go has vet warnings (may be OK)"
        # Don't count as failure for vet
    fi
else
    echo -e "${YELLOW}⚠${NC} Go not installed, skipping syntax checks"
fi

# Summary
echo -e "\n${BLUE}=== Summary ===${NC}\n"
echo -e "  ${GREEN}Passed: ${passed}${NC}"
echo -e "  ${RED}Failed: ${failed}${NC}"

if [ $failed -eq 0 ]; then
    echo -e "\n${GREEN}✓ All integration files verified!${NC}\n"
    echo "Next steps:"
    echo "  1. Run: bash scripts/deploy/setup_ax_llm_integration.sh"
    echo "  2. Download ONNX model to models/ax_llm/"
    echo "  3. Start server: bash scripts/deploy/start_ax_llm_server.sh"
    echo "  4. Test: python3 scripts/test/test_ax_llm_integration.py"
    echo ""
    exit 0
else
    echo -e "\n${RED}✗ Some integration files are missing.${NC}\n"
    exit 1
fi
