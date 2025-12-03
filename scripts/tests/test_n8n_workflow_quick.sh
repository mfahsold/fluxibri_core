#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# n8n Workflow Quick Test Script
# ==============================================================================
# Purpose: Fast manual testing of n8n Smart Router workflow
# Usage: ./scripts/test_n8n_workflow_quick.sh [simple|code|complex]
# ==============================================================================

# DNS-first pattern: Load from .env if available
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
if [ -f "${SCRIPT_DIR}/../../.env" ]; then
    source "${SCRIPT_DIR}/../../.env" 2>/dev/null || true
fi

# Configuration
# Use DNS names first, IP-based nip.io as fallback
N8N_URL="${N8N_URL:-http://n8n.${K3S_CONTROL_PLANE_HOST:-fluxibri.lan}}"
WORKFLOW_ENDPOINT="${N8N_URL}/webhook/smart-llm"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
RED='\033[0;31m'
NC='\033[0m'

# Test queries
declare -A QUERIES=(
    ["simple"]="What is Kubernetes?"
    ["code"]="Write a Python function to reverse a string"
    ["complex"]="Explain the philosophical implications of artificial general intelligence and compare different ethical frameworks for AI alignment"
)

declare -A EXPECTED_MODELS=(
    ["simple"]="qwen2.5:7b-instruct"
    ["code"]="qwen2.5-coder:7b-instruct"
    ["complex"]="qwen2.5:14b-instruct"
)

# ==============================================================================
# Helper Functions
# ==============================================================================

show_usage() {
    cat << EOF
╔═══════════════════════════════════════════════════════════════╗
║           n8n Smart Router - Quick Test                      ║
╚═══════════════════════════════════════════════════════════════╝

Usage: $0 [TYPE]

Test Types:
  simple   - Test simple query routing (expects qwen2.5:7b)
  code     - Test code query routing (expects qwen2.5-coder:7b)
  complex  - Test complex query routing (expects qwen2.5:14b)
  all      - Run all three tests sequentially

Examples:
  $0 simple
  $0 code
  $0 all

EOF
    exit 1
}

log_info() {
    echo -e "${BLUE}[INFO]${NC} $*"
}

log_success() {
    echo -e "${GREEN}[✓]${NC} $*"
}

log_error() {
    echo -e "${RED}[✗]${NC} $*"
}

log_warn() {
    echo -e "${YELLOW}[!]${NC} $*"
}

# ==============================================================================
# Test Execution
# ==============================================================================

run_test() {
    local test_type="$1"
    local query="${QUERIES[$test_type]}"
    local expected_model="${EXPECTED_MODELS[$test_type]}"
    
    echo ""
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    log_info "Testing: ${test_type^^} Query"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo ""
    echo "Query: \"${query}\""
    echo "Expected Model: ${expected_model}"
    echo ""
    
    # Measure start time
    local start_time=$(date +%s.%N)
    
    # Execute request
    log_info "Sending request to ${WORKFLOW_ENDPOINT}..."
    
    local response
    local http_code
    
    response=$(curl -s -w "\n%{http_code}" -X POST "${WORKFLOW_ENDPOINT}" \
        -H "Content-Type: application/json" \
        -d "{\"query\": $(jq -Rs . <<< "$query")}" 2>&1)
    
    http_code=$(echo "$response" | tail -n1)
    response=$(echo "$response" | head -n-1)
    
    # Measure end time
    local end_time=$(date +%s.%N)
    local duration=$(echo "$end_time - $start_time" | bc)
    
    echo ""
    
    # Check HTTP status
    if [[ "$http_code" != "200" ]]; then
        log_error "HTTP Error: ${http_code}"
        echo "Response: ${response}"
        return 1
    fi
    
    log_success "HTTP ${http_code} OK"
    
    # Parse response
    local selected_model=$(echo "$response" | jq -r '.selected_model // .model // "unknown"' 2>/dev/null || echo "unknown")
    local complexity=$(echo "$response" | jq -r '.complexity // "unknown"' 2>/dev/null || echo "unknown")
    local tokens_used=$(echo "$response" | jq -r '.tokens_used // .usage.total_tokens // 0' 2>/dev/null || echo "0")
    local answer=$(echo "$response" | jq -r '.answer // .choices[0].message.content // "N/A"' 2>/dev/null || echo "N/A")
    
    echo ""
    echo "Results:"
    echo "  Complexity: ${complexity}"
    echo "  Selected Model: ${selected_model}"
    echo "  Tokens Used: ${tokens_used}"
    echo "  Duration: ${duration}s"
    
    # Validate routing
    echo ""
    if [[ "$selected_model" == "$expected_model" ]]; then
        log_success "Routing CORRECT! ✓ Got expected model: ${expected_model}"
    else
        log_warn "Routing MISMATCH! Expected ${expected_model}, got ${selected_model}"
    fi
    
    # Show answer preview
    echo ""
    echo "Answer Preview:"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo "$answer" | head -c 500
    if [[ ${#answer} -gt 500 ]]; then
        echo ""
        echo "[... truncated, ${#answer} chars total]"
    fi
    echo ""
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo ""
}

# ==============================================================================
# Main
# ==============================================================================

main() {
    local test_type="${1:-}"
    
    if [[ -z "$test_type" ]]; then
        show_usage
    fi
    
    # Check if n8n is reachable
    log_info "Checking n8n availability at ${N8N_URL}..."
    if ! curl -s -f "${N8N_URL}" > /dev/null 2>&1; then
        log_error "Cannot reach n8n at ${N8N_URL}"
        log_info "Verify n8n is running: kubectl get pods -n kubeai-system | grep n8n"
        exit 1
    fi
    log_success "n8n is reachable!"
    
    # Run test(s)
    case "$test_type" in
        simple|code|complex)
            run_test "$test_type"
            ;;
        all)
            run_test "simple"
            sleep 2
            run_test "code"
            sleep 2
            run_test "complex"
            ;;
        *)
            log_error "Invalid test type: $test_type"
            show_usage
            ;;
    esac
    
    echo ""
    log_success "Test complete!"
    echo ""
}

main "$@"
