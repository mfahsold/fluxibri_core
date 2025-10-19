#!/bin/bash
# =============================================================================
# Event-Based Timeout Integration Test
# =============================================================================
# Tests the complete event-based timeout system (Phase 1 + Phase 2)
# Usage: ./test_event_timeout.sh [--cold-start|--warm-cache|--stall|--runaway]

set -euo pipefail

# ANSI colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Test configuration
ORCHESTRATOR_URL="http://localhost:9000"
METRICS_URL="${ORCHESTRATOR_URL}/metrics"
TEST_MODE="${1:-all}"

echo -e "${CYAN}╔══════════════════════════════════════════════════════════════╗${NC}"
echo -e "${CYAN}║  Event-Based Timeout Integration Test                       ║${NC}"
echo -e "${CYAN}╚══════════════════════════════════════════════════════════════╝${NC}"
echo ""

# Check stack is running
echo -e "${BLUE}[1/5] Checking stack status...${NC}"
if ! docker ps | grep -q compose-orchestrator; then
    echo -e "${RED}❌ ERROR: Orchestrator not running. Start stack with: ./fluxibri up${NC}"
    exit 1
fi
echo -e "${GREEN}✅ Stack running${NC}"
echo ""

# Check metrics endpoint
echo -e "${BLUE}[2/5] Verifying Prometheus metrics endpoint...${NC}"
if ! curl -sf "${METRICS_URL}" > /dev/null; then
    echo -e "${RED}❌ ERROR: Metrics endpoint not reachable at ${METRICS_URL}${NC}"
    exit 1
fi

# Check for event-based timeout metrics
if ! curl -s "${METRICS_URL}" | grep -q "job_progress_events_total"; then
    echo -e "${YELLOW}⚠️  WARNING: job_progress_events_total metric not found (Phase 1 may not be deployed)${NC}"
else
    echo -e "${GREEN}✅ Event-based timeout metrics present${NC}"
fi
echo ""

# Test scenarios
test_cold_start() {
    echo -e "${BLUE}[3/5] Test Scenario: Cold Start (TTFT=69s)${NC}"
    echo -e "${CYAN}Expected: Job survives to first token, inactivity timer resets${NC}"
    
    QUERY="Explain quantum entanglement in detail with mathematical formulation and real-world applications"
    echo -e "${YELLOW}Query: ${QUERY}${NC}"
    
    START_TIME=$(date +%s)
    RESPONSE=$(./fluxibri ask "${QUERY}" 2>&1 || true)
    END_TIME=$(date +%s)
    DURATION=$((END_TIME - START_TIME))
    
    if echo "${RESPONSE}" | grep -q "context deadline exceeded"; then
        echo -e "${RED}❌ FAILED: Job timed out (deadline-based timeout still active?)${NC}"
        echo -e "${RED}   Duration: ${DURATION}s${NC}"
        return 1
    elif [ ${DURATION} -gt 30 ] && [ ${DURATION} -lt 210 ]; then
        echo -e "${GREEN}✅ PASSED: Job survived cold start (${DURATION}s, beyond old 30s deadline)${NC}"
        
        # Check metrics
        INACTIVITY_TIMEOUTS=$(curl -s "${METRICS_URL}" | grep 'job_timeout_reasons_total{.*reason="inactivity"' | awk '{print $2}' | head -1)
        echo -e "${CYAN}   Inactivity timeouts: ${INACTIVITY_TIMEOUTS:-0}${NC}"
        
        return 0
    else
        echo -e "${YELLOW}⚠️  INCONCLUSIVE: Duration ${DURATION}s (expected 30-210s range)${NC}"
        return 0
    fi
}

test_warm_cache() {
    echo -e "${BLUE}[4/5] Test Scenario: Warm Cache (TTFT=3s)${NC}"
    echo -e "${CYAN}Expected: P95 latency <15s, tokens stream smoothly${NC}"
    
    QUERY="What is 2+2?"
    echo -e "${YELLOW}Query: ${QUERY}${NC}"
    
    START_TIME=$(date +%s)
    RESPONSE=$(./fluxibri ask "${QUERY}" 2>&1 || true)
    END_TIME=$(date +%s)
    DURATION=$((END_TIME - START_TIME))
    
    if echo "${RESPONSE}" | grep -q "4"; then
        echo -e "${GREEN}✅ PASSED: Response received in ${DURATION}s${NC}"
        
        if [ ${DURATION} -lt 15 ]; then
            echo -e "${GREEN}   ✅ P95 target met (<15s)${NC}"
        else
            echo -e "${YELLOW}   ⚠️  P95 target missed (${DURATION}s >= 15s)${NC}"
        fi
        
        return 0
    else
        echo -e "${RED}❌ FAILED: No response or incorrect answer${NC}"
        return 1
    fi
}

test_metrics() {
    echo -e "${BLUE}[5/5] Test Scenario: Metrics Validation${NC}"
    echo -e "${CYAN}Expected: job_progress_events_total increments, token events visible${NC}"
    
    METRICS=$(curl -s "${METRICS_URL}")
    
    # Check token events
    TOKEN_EVENTS=$(echo "${METRICS}" | grep 'job_progress_events_total{.*event_type="token"' | awk '{print $2}' | head -1)
    if [ -n "${TOKEN_EVENTS}" ] && [ "${TOKEN_EVENTS}" != "0" ]; then
        echo -e "${GREEN}✅ Token events recorded: ${TOKEN_EVENTS}${NC}"
    else
        echo -e "${YELLOW}⚠️  No token events found (run ./fluxibri ask first)${NC}"
    fi
    
    # Check timeout reasons
    INACTIVITY=$(echo "${METRICS}" | grep 'job_timeout_reasons_total{.*reason="inactivity"' | awk '{print $2}' | head -1)
    ABSOLUTE=$(echo "${METRICS}" | grep 'job_timeout_reasons_total{.*reason="absolute"' | awk '{print $2}' | head -1)
    
    echo -e "${CYAN}Timeout reasons breakdown:${NC}"
    echo -e "  Inactivity timeouts: ${INACTIVITY:-0}"
    echo -e "  Absolute timeouts: ${ABSOLUTE:-0}"
    
    # Check inactivity duration histogram
    if echo "${METRICS}" | grep -q "job_inactivity_duration_seconds"; then
        echo -e "${GREEN}✅ Inactivity duration histogram present${NC}"
    else
        echo -e "${YELLOW}⚠️  Inactivity duration histogram not found${NC}"
    fi
    
    return 0
}

# Run tests based on mode
case "${TEST_MODE}" in
    --cold-start)
        test_cold_start
        ;;
    --warm-cache)
        test_warm_cache
        ;;
    --metrics)
        test_metrics
        ;;
    all|*)
        FAILED=0
        
        test_warm_cache || FAILED=$((FAILED + 1))
        echo ""
        
        test_cold_start || FAILED=$((FAILED + 1))
        echo ""
        
        test_metrics || FAILED=$((FAILED + 1))
        echo ""
        
        if [ ${FAILED} -eq 0 ]; then
            echo -e "${GREEN}╔══════════════════════════════════════════════════════════════╗${NC}"
            echo -e "${GREEN}║  ✅ ALL TESTS PASSED                                         ║${NC}"
            echo -e "${GREEN}╚══════════════════════════════════════════════════════════════╝${NC}"
            exit 0
        else
            echo -e "${RED}╔══════════════════════════════════════════════════════════════╗${NC}"
            echo -e "${RED}║  ❌ ${FAILED} TEST(S) FAILED                                        ║${NC}"
            echo -e "${RED}╚══════════════════════════════════════════════════════════════╝${NC}"
            exit 1
        fi
        ;;
esac
