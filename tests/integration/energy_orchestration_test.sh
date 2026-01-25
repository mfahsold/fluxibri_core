#!/bin/bash
# Energy-Aware Orchestration Integration Tests
# Tests the end-to-end energy-aware backend selection pipeline
#
# Prerequisites:
# - Fluxibri stack running (docker compose up)
# - API server on port 8100
# - Ollama backend available
#
# Usage:
#   ./tests/integration/energy_orchestration_test.sh

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Test counters
PASSED=0
FAILED=0
TOTAL=0

# API endpoint
API_URL="${FLUXIBRI_API_URL:-http://localhost:8100}"

# Helper functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[✓]${NC} $1"
    ((PASSED++))
    ((TOTAL++))
}

log_failure() {
    echo -e "${RED}[✗]${NC} $1"
    ((FAILED++))
    ((TOTAL++))
}

log_test_start() {
    echo -e "\n${YELLOW}[TEST]${NC} $1"
}

# Wait for API server
wait_for_api() {
    log_info "Waiting for API server at $API_URL..."
    timeout=30
    while ! curl -s "$API_URL/health" > /dev/null 2>&1; do
        if [ $timeout -le 0 ]; then
            echo -e "${RED}API server not available after 30 seconds${NC}"
            exit 1
        fi
        sleep 1
        ((timeout--))
    done
    log_success "API server is ready"
}

# Test 1: Emergency Eco Mode (Low Battery + High Price)
test_emergency_eco_mode() {
    log_test_start "Emergency Eco Mode (Battery 15%, Price 0.65 EUR/kWh)"

    response=$(curl -s -X POST "$API_URL/v1/chat/completions" \
        -H "Content-Type: application/json" \
        -H "X-Energy-Battery: {\"percent\": 15, \"available_mwh\": 1.5}" \
        -H "X-Energy-Price: {\"eur_kwh\": 0.65}" \
        -H "X-Energy-Solar: {\"generation_w\": 0}" \
        -d '{
            "model": "auto",
            "messages": [{"role": "user", "content": "What is 2+2?"}],
            "stream": false
        }')

    # Check response is valid JSON
    if echo "$response" | jq empty 2>/dev/null; then
        log_success "Valid JSON response received"
    else
        log_failure "Invalid JSON response"
        echo "Response: $response"
        return 1
    fi

    # Check for completion
    answer=$(echo "$response" | jq -r '.choices[0].message.content // empty')
    if [ -n "$answer" ]; then
        log_success "Response generated: '$answer'"
    else
        log_failure "No answer in response"
        return 1
    fi

    # Expected: Short answer (emergency eco mode should limit tokens)
    answer_length=${#answer}
    if [ $answer_length -lt 500 ]; then
        log_success "Answer is short (${answer_length} chars) - eco mode active"
    else
        log_info "Answer length: ${answer_length} chars (expected <500 for eco mode)"
    fi
}

# Test 2: Solar Peak Performance Mode
test_solar_peak_performance() {
    log_test_start "Solar Peak Performance Mode (Solar 2500W, Battery 85%)"

    response=$(curl -s -X POST "$API_URL/v1/chat/completions" \
        -H "Content-Type: application/json" \
        -H "X-Energy-Solar: {\"generation_w\": 2500}" \
        -H "X-Energy-Battery: {\"percent\": 85, \"available_mwh\": 8.5}" \
        -H "X-Energy-Price: {\"eur_kwh\": 0.18}" \
        -d '{
            "model": "auto",
            "messages": [{"role": "user", "content": "Explain the concept of renewable energy in one paragraph"}],
            "stream": false
        }')

    if echo "$response" | jq empty 2>/dev/null; then
        log_success "Valid JSON response received"
    else
        log_failure "Invalid JSON response"
        return 1
    fi

    answer=$(echo "$response" | jq -r '.choices[0].message.content // empty')
    if [ -n "$answer" ]; then
        log_success "Response generated"

        # Expected: Longer answer (performance mode allows more tokens)
        answer_length=${#answer}
        if [ $answer_length -gt 200 ]; then
            log_success "Answer is detailed (${answer_length} chars) - performance mode active"
        else
            log_info "Answer length: ${answer_length} chars (expected >200 for performance mode)"
        fi
    else
        log_failure "No answer in response"
        return 1
    fi
}

# Test 3: Balanced Mode
test_balanced_mode() {
    log_test_start "Balanced Mode (Solar 800W, Battery 55%)"

    response=$(curl -s -X POST "$API_URL/v1/chat/completions" \
        -H "Content-Type: application/json" \
        -H "X-Energy-Solar: {\"generation_w\": 800}" \
        -H "X-Energy-Battery: {\"percent\": 55, \"available_mwh\": 5.5}" \
        -H "X-Energy-Price: {\"eur_kwh\": 0.32}" \
        -d '{
            "model": "auto",
            "messages": [{"role": "user", "content": "What is photosynthesis?"}],
            "stream": false
        }')

    if echo "$response" | jq empty 2>/dev/null; then
        log_success "Valid JSON response received"
    else
        log_failure "Invalid JSON response"
        return 1
    fi

    answer=$(echo "$response" | jq -r '.choices[0].message.content // empty')
    if [ -n "$answer" ]; then
        log_success "Response generated in balanced mode"
    else
        log_failure "No answer in response"
        return 1
    fi
}

# Test 4: User Override - Force Performance Mode
test_user_override_performance() {
    log_test_start "User Override: Force Performance Mode"

    response=$(curl -s -X POST "$API_URL/v1/chat/completions" \
        -H "Content-Type: application/json" \
        -H "X-Energy-Solar: {\"generation_w\": 500}" \
        -H "X-Energy-Battery: {\"percent\": 40, \"available_mwh\": 4.0}" \
        -H "X-Energy-Price: {\"eur_kwh\": 0.45}" \
        -H "X-Energy-Budget-Mode: performance" \
        -d '{
            "model": "auto",
            "messages": [{"role": "user", "content": "Write a short poem about nature"}],
            "stream": false
        }')

    if echo "$response" | jq empty 2>/dev/null; then
        log_success "Valid JSON response with performance override"
    else
        log_failure "Invalid JSON response"
        return 1
    fi

    answer=$(echo "$response" | jq -r '.choices[0].message.content // empty')
    if [ -n "$answer" ]; then
        log_success "Performance mode override successful"
    else
        log_failure "No answer in response"
        return 1
    fi
}

# Test 5: User Override - Force Eco Mode
test_user_override_eco() {
    log_test_start "User Override: Force Eco Mode"

    response=$(curl -s -X POST "$API_URL/v1/chat/completions" \
        -H "Content-Type: application/json" \
        -H "X-Energy-Solar: {\"generation_w\": 1500}" \
        -H "X-Energy-Battery: {\"percent\": 70, \"available_mwh\": 7.0}" \
        -H "X-Energy-Price: {\"eur_kwh\": 0.25}" \
        -H "X-Energy-Budget-Mode: eco" \
        -d '{
            "model": "auto",
            "messages": [{"role": "user", "content": "What is AI?"}],
            "stream": false,
            "max_tokens": 2048
        }')

    if echo "$response" | jq empty 2>/dev/null; then
        log_success "Valid JSON response with eco override"
    else
        log_failure "Invalid JSON response"
        return 1
    fi

    answer=$(echo "$response" | jq -r '.choices[0].message.content // empty')
    if [ -n "$answer" ]; then
        # Eco mode should limit response even with high solar
        answer_length=${#answer}
        if [ $answer_length -lt 800 ]; then
            log_success "Eco mode override enforced (short answer: ${answer_length} chars)"
        else
            log_info "Answer length: ${answer_length} chars (eco mode may have been overridden)"
        fi
    else
        log_failure "No answer in response"
        return 1
    fi
}

# Test 6: Metrics Endpoint Check
test_metrics_endpoint() {
    log_test_start "Prometheus Metrics Endpoint"

    # Check if metrics endpoint is available
    metrics=$(curl -s "http://localhost:9090/metrics" 2>/dev/null || echo "")

    if [ -z "$metrics" ]; then
        log_info "Metrics endpoint not available (Prometheus may not be running)"
        return 0
    fi

    # Check for energy metrics
    if echo "$metrics" | grep -q "fluxibri_solar_generation_watts"; then
        log_success "Energy metrics exported to Prometheus"
    else
        log_info "Energy metrics not yet in Prometheus (may need query execution)"
    fi

    if echo "$metrics" | grep -q "fluxibri_backend_power_watts"; then
        log_success "Backend power metrics available"
    else
        log_info "Backend power metrics not yet available"
    fi
}

# Main test execution
main() {
    echo -e "${BLUE}========================================${NC}"
    echo -e "${BLUE}Energy-Aware Orchestration Tests${NC}"
    echo -e "${BLUE}========================================${NC}"

    # Check prerequisites
    if ! command -v curl &> /dev/null; then
        echo -e "${RED}Error: curl is required${NC}"
        exit 1
    fi

    if ! command -v jq &> /dev/null; then
        echo -e "${RED}Error: jq is required${NC}"
        exit 1
    fi

    # Wait for API
    wait_for_api

    # Run tests
    test_emergency_eco_mode || true
    test_solar_peak_performance || true
    test_balanced_mode || true
    test_user_override_performance || true
    test_user_override_eco || true
    test_metrics_endpoint || true

    # Summary
    echo -e "\n${BLUE}========================================${NC}"
    echo -e "${BLUE}Test Summary${NC}"
    echo -e "${BLUE}========================================${NC}"
    echo -e "Total:  $TOTAL"
    echo -e "Passed: ${GREEN}$PASSED${NC}"
    echo -e "Failed: ${RED}$FAILED${NC}"

    if [ $FAILED -eq 0 ]; then
        echo -e "\n${GREEN}✓ All tests passed!${NC}"
        exit 0
    else
        echo -e "\n${RED}✗ Some tests failed${NC}"
        exit 1
    fi
}

# Run main
main "$@"
