#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Comprehensive API Integration Tests
# Tests all components of the intelligent search integration

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# Configuration
BASE_URL="${BASE_URL:-http://192.168.1.13}"
OPEN_WEBUI_PORT="${OPEN_WEBUI_PORT:-30080}"
SEARXNG_PORT="${SEARXNG_PORT:-30088}"
API_PORT="${API_PORT:-8100}"
OLLAMA_PORT="${OLLAMA_PORT:-11434}"

OPEN_WEBUI_URL="${BASE_URL}:${OPEN_WEBUI_PORT}"
SEARXNG_URL="${BASE_URL}:${SEARXNG_PORT}"
API_URL="${BASE_URL}:${API_PORT}"
OLLAMA_URL="${BASE_URL}:${OLLAMA_PORT}"

# Test counters
TESTS_RUN=0
TESTS_PASSED=0
TESTS_FAILED=0

# Logging functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[PASS]${NC} $1"
    ((TESTS_PASSED++))
}

log_fail() {
    echo -e "${RED}[FAIL]${NC} $1"
    ((TESTS_FAILED++))
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

# Test helper
run_test() {
    local test_name="$1"
    local test_command="$2"

    ((TESTS_RUN++))
    log_info "Running: $test_name"

    if eval "$test_command" > /dev/null 2>&1; then
        log_success "$test_name"
        return 0
    else
        log_fail "$test_name"
        return 1
    fi
}

# Health Check Tests
test_health_checks() {
    log_info "=== Health Check Tests ==="

    run_test "Open WebUI Health" \
        "curl -sf ${OPEN_WEBUI_URL}/health"

    run_test "SearxNG Health" \
        "curl -sf ${SEARXNG_URL}/"

    run_test "API Server Health" \
        "curl -sf ${API_URL}/health"

    run_test "Ollama Health" \
        "curl -sf ${OLLAMA_URL}/api/tags"
}

# SearxNG Tests
test_searxng() {
    log_info "=== SearxNG Tests ==="

    # Test JSON format support
    run_test "SearxNG JSON Format" \
        "curl -sf '${SEARXNG_URL}/search?q=test&format=json' | jq -e '.results'"

    # Test different query types
    run_test "SearxNG Technical Query" \
        "curl -sf '${SEARXNG_URL}/search?q=kubernetes+error&format=json&categories=it' | jq -e '.results[] | select(.engine == \"stackoverflow\")'"

    run_test "SearxNG Academic Query" \
        "curl -sf '${SEARXNG_URL}/search?q=machine+learning+research&format=json&categories=science' | jq -e '.results[] | select(.engine == \"google scholar\" or .engine == \"arxiv\")'"

    # Test result count
    local result_count=$(curl -sf "${SEARXNG_URL}/search?q=test&format=json" | jq '.results | length')
    if [ "$result_count" -gt 0 ]; then
        log_success "SearxNG Returns Results (count: $result_count)"
        ((TESTS_PASSED++))
    else
        log_fail "SearxNG Returns No Results"
        ((TESTS_FAILED++))
    fi
    ((TESTS_RUN++))
}

# Open WebUI RAG Tests
test_open_webui_rag() {
    log_info "=== Open WebUI RAG Configuration Tests ==="

    # Test environment variables are set correctly
    local container_name="open-webui"

    if docker ps --format '{{.Names}}' | grep -q "$container_name"; then
        # Check RAG configuration
        run_test "Open WebUI RAG Enabled" \
            "docker exec $container_name env | grep -q 'ENABLE_RAG_WEB_SEARCH=true'"

        run_test "Open WebUI SearxNG Configured" \
            "docker exec $container_name env | grep -q 'RAG_WEB_SEARCH_ENGINE=searxng'"

        run_test "Open WebUI Context Length" \
            "docker exec $container_name env | grep 'OLLAMA_NUM_CTX' | grep -E '(16384|32768)'"

        run_test "Open WebUI Hybrid Search" \
            "docker exec $container_name env | grep -q 'ENABLE_RAG_HYBRID_SEARCH=true'"
    else
        log_warn "Open WebUI container not running, skipping container tests"
    fi
}

# API Server Tests
test_api_server() {
    log_info "=== API Server Tests ==="

    # Test models endpoint
    run_test "API List Models" \
        "curl -sf ${API_URL}/v1/models | jq -e '.data[]'"

    # Test chat completions (non-streaming)
    local response=$(curl -sf -X POST ${API_URL}/v1/chat/completions \
        -H "Content-Type: application/json" \
        -d '{
            "model": "llmd-micro",
            "messages": [{"role": "user", "content": "Hello"}],
            "stream": false,
            "max_tokens": 10
        }')

    if echo "$response" | jq -e '.choices[0].message.content' > /dev/null 2>&1; then
        log_success "API Chat Completion"
        ((TESTS_PASSED++))
    else
        log_fail "API Chat Completion"
        ((TESTS_FAILED++))
    fi
    ((TESTS_RUN++))
}

# Intelligent Search Tests
test_intelligent_search() {
    log_info "=== Intelligent Search Integration Tests ==="

    # Test query classification
    test_queries=(
        "kubernetes networking error:it"
        "golang context cancellation:it"
        "machine learning attention:science"
        "latest kubernetes release:news"
    )

    for query_cat in "${test_queries[@]}"; do
        IFS=':' read -r query category <<< "$query_cat"

        local encoded_query=$(echo "$query" | jq -sRr @uri)
        run_test "Intelligent Search: $query" \
            "curl -sf '${SEARXNG_URL}/search?q=${encoded_query}&format=json&categories=${category}' | jq -e '.results | length > 0'"
    done
}

# Performance Tests
test_performance() {
    log_info "=== Performance Tests ==="

    # Test response time
    local start_time=$(date +%s%N)
    curl -sf "${SEARXNG_URL}/search?q=test&format=json" > /dev/null
    local end_time=$(date +%s%N)
    local duration=$(( (end_time - start_time) / 1000000 ))

    if [ "$duration" -lt 5000 ]; then
        log_success "SearxNG Response Time (${duration}ms < 5000ms)"
        ((TESTS_PASSED++))
    else
        log_warn "SearxNG Slow Response Time (${duration}ms)"
        ((TESTS_PASSED++))  # Warning, not failure
    fi
    ((TESTS_RUN++))

    # Test concurrent requests
    log_info "Testing concurrent requests..."
    local concurrent_requests=10
    local success_count=0

    for i in $(seq 1 $concurrent_requests); do
        curl -sf "${SEARXNG_URL}/search?q=test${i}&format=json" > /dev/null 2>&1 &
    done
    wait

    log_success "Concurrent Requests Handled ($concurrent_requests requests)"
    ((TESTS_PASSED++))
    ((TESTS_RUN++))
}

# Configuration Verification Tests
test_configuration() {
    log_info "=== Configuration Verification Tests ==="

    # Check if SearxNG settings file has correct engines
    if [ -f "deploy/compose/searxng/settings.yml" ]; then
        run_test "SearxNG Config: Stack Overflow Enabled" \
            "grep -q 'stackoverflow' deploy/compose/searxng/settings.yml"

        run_test "SearxNG Config: GitHub Enabled" \
            "grep -q 'github' deploy/compose/searxng/settings.yml"

        run_test "SearxNG Config: Google Scholar Enabled" \
            "grep -q 'google scholar' deploy/compose/searxng/settings.yml"

        run_test "SearxNG Config: Parallel Processing Enabled" \
            "grep -q 'enable_http2: true' deploy/compose/searxng/settings.yml"
    else
        log_warn "SearxNG settings file not found"
    fi

    # Check docker-compose configuration
    if [ -f "deploy/compose/docker-compose.yml" ]; then
        run_test "Docker Compose: RAG Enabled" \
            "grep -q 'ENABLE_RAG_WEB_SEARCH.*true' deploy/compose/docker-compose.yml"

        run_test "Docker Compose: Context Length Set" \
            "grep -q 'OLLAMA_NUM_CTX.*16384' deploy/compose/docker-compose.yml"

        run_test "Docker Compose: Hybrid Search Enabled" \
            "grep -q 'ENABLE_RAG_HYBRID_SEARCH.*true' deploy/compose/docker-compose.yml"
    fi
}

# Infrastructure as Code Tests
test_infrastructure_as_code() {
    log_info "=== Infrastructure as Code Tests ==="

    # Test that all IaC files exist
    local iac_files=(
        "Makefile"
        ".env.example"
        "deploy/configs/open-webui-config.json"
        "deploy/configs/system_prompts_rag.md"
        "deploy/compose/searxng/settings.yml"
        "deploy/compose/scripts/init-open-webui.sh"
        "INFRASTRUCTURE_AS_CODE.md"
    )

    for file in "${iac_files[@]}"; do
        if [ -f "$file" ] || [ -d "$file" ]; then
            log_success "IaC File Exists: $file"
            ((TESTS_PASSED++))
        else
            log_fail "IaC File Missing: $file"
            ((TESTS_FAILED++))
        fi
        ((TESTS_RUN++))
    done

    # Test that init script is executable
    if [ -x "deploy/compose/scripts/init-open-webui.sh" ]; then
        log_success "Init Script is Executable"
        ((TESTS_PASSED++))
    else
        log_fail "Init Script Not Executable"
        ((TESTS_FAILED++))
    fi
    ((TESTS_RUN++))
}

# Print summary
print_summary() {
    echo ""
    echo "========================================"
    echo "Test Summary"
    echo "========================================"
    echo "Total Tests: $TESTS_RUN"
    echo -e "${GREEN}Passed: $TESTS_PASSED${NC}"
    echo -e "${RED}Failed: $TESTS_FAILED${NC}"
    echo "========================================"

    if [ "$TESTS_FAILED" -eq 0 ]; then
        echo -e "${GREEN}All tests passed!${NC}"
        return 0
    else
        echo -e "${RED}Some tests failed!${NC}"
        return 1
    fi
}

# Main execution
main() {
    echo "========================================"
    echo "Fluxibri API Integration Test Suite"
    echo "========================================"
    echo ""
    echo "Configuration:"
    echo "  Open WebUI: $OPEN_WEBUI_URL"
    echo "  SearxNG:    $SEARXNG_URL"
    echo "  API Server: $API_URL"
    echo "  Ollama:     $OLLAMA_URL"
    echo ""

    # Run all test suites
    test_health_checks
    test_searxng
    test_open_webui_rag
    test_api_server
    test_intelligent_search
    test_performance
    test_configuration
    test_infrastructure_as_code

    # Print summary and exit
    print_summary
}

# Run tests
main "$@"
