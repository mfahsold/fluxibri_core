#!/bin/bash
# Graceful Shutdown Testing Script
# Tests all aspects of shutdown functionality

set -e

# Color output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

LOG_DIR="logs/shutdown_tests_$(date +%Y%m%d_%H%M%S)"
mkdir -p "$LOG_DIR"

echo -e "${BLUE}=== Fluxibri Graceful Shutdown Test Suite ===${NC}"
echo -e "Log directory: $LOG_DIR"
echo

# Helper functions
log_test() {
    echo -e "${BLUE}[TEST]${NC} $1"
}

log_pass() {
    echo -e "${GREEN}[PASS]${NC} $1"
}

log_fail() {
    echo -e "${RED}[FAIL]${NC} $1"
}

log_info() {
    echo -e "${YELLOW}[INFO]${NC} $1"
}

save_logs() {
    local service=$1
    local output_file=$2
    docker logs $service > "$output_file" 2>&1 || true
}

get_container_pids() {
    docker compose ps --quiet 2>/dev/null | while read container; do
        docker inspect -f '{{.State.Pid}}' "$container" 2>/dev/null || true
    done | sort -u
}

# ============================================================================
# TEST 1: Baseline Metrics
# ============================================================================

test_baseline_metrics() {
    log_test "Recording baseline metrics"
    
    echo "=== Baseline Metrics ===" >> "$LOG_DIR/baseline.log"
    echo "Timestamp: $(date)" >> "$LOG_DIR/baseline.log"
    echo >> "$LOG_DIR/baseline.log"
    
    echo "Active containers:" >> "$LOG_DIR/baseline.log"
    docker compose ps --format "table {{.Service}}\t{{.Status}}" >> "$LOG_DIR/baseline.log"
    echo >> "$LOG_DIR/baseline.log"
    
    echo "Process count:" >> "$LOG_DIR/baseline.log"
    ps aux | grep -E 'orchestrator|api_server|retriever' | grep -v grep | wc -l >> "$LOG_DIR/baseline.log"
    echo >> "$LOG_DIR/baseline.log"
    
    echo "Network connections:" >> "$LOG_DIR/baseline.log"
    netstat -an | grep ESTABLISHED | wc -l >> "$LOG_DIR/baseline.log"
    echo >> "$LOG_DIR/baseline.log"
    
    log_pass "Baseline metrics recorded"
}

# ============================================================================
# TEST 2: Verify All Services Respond to SIGTERM
# ============================================================================

test_sigterm_response() {
    log_test "Testing SIGTERM response for key services"
    
    local services=("orchestrator" "api_server" "retriever")
    
    for service in "${services[@]}"; do
        log_info "Testing $service..."
        
        local container=$(docker compose ps --quiet $service 2>/dev/null | head -1)
        if [ -z "$container" ]; then
            log_fail "$service: Container not found"
            continue
        fi
        
        # Check if service is running
        if ! docker ps --filter "id=$container" --filter "status=running" | grep -q .; then
            log_fail "$service: Not running"
            continue
        fi
        
        # Get PID before SIGTERM
        local pid=$(docker inspect -f '{{.State.Pid}}' "$container" 2>/dev/null || true)
        
        # Save logs before shutdown
        save_logs "$service" "$LOG_DIR/${service}_before.log"
        
        # Send SIGTERM
        docker kill --signal=SIGTERM "$container" 2>/dev/null || true
        
        # Wait and check if it stops gracefully
        local wait_time=0
        local max_wait=15
        
        while [ $wait_time -lt $max_wait ]; do
            if ! docker ps --filter "id=$container" --filter "status=running" | grep -q .; then
                log_pass "$service: Stopped after ${wait_time}s (SIGTERM was effective)"
                save_logs "$service" "$LOG_DIR/${service}_after.log"
                
                # Check for graceful shutdown message
                if grep -q "shutdown signal received\|Received signal\|shutting down" "$LOG_DIR/${service}_after.log"; then
                    log_pass "$service: Graceful shutdown detected in logs"
                else
                    log_fail "$service: No graceful shutdown message in logs"
                fi
                break
            fi
            
            sleep 1
            ((wait_time++))
        done
        
        if [ $wait_time -ge $max_wait ]; then
            log_fail "$service: Did not stop after $max_wait seconds (may need SIGKILL)"
            docker kill --signal=SIGKILL "$container" 2>/dev/null || true
        fi
    done
}

# ============================================================================
# TEST 3: Test with Active Requests
# ============================================================================

test_with_active_requests() {
    log_test "Testing shutdown with active requests"
    
    log_info "Starting continuous request generator..."
    
    # Start a background loop sending requests
    (
        while true; do
            curl -s -X POST http://localhost:8100/v1/chat/completions \
                -H "Content-Type: application/json" \
                -d '{"model": "gpt-3.5-turbo", "messages": [{"role": "user", "content": "say hello"}]}' \
                > /dev/null 2>&1 || break
            sleep 0.5
        done
    ) &
    
    local request_pid=$!
    sleep 2  # Let requests start flowing
    
    log_info "Sending SIGTERM to orchestrator while requests are active..."
    local container=$(docker compose ps --quiet orchestrator 2>/dev/null | head -1)
    
    local start_time=$(date +%s)
    docker kill --signal=SIGTERM "$container" 2>/dev/null || true
    
    # Wait for graceful shutdown
    local wait_time=0
    while [ $wait_time -lt 15 ]; do
        if ! docker ps --filter "id=$container" --filter "status=running" | grep -q .; then
            break
        fi
        sleep 1
        ((wait_time++))
    done
    
    local end_time=$(date +%s)
    local elapsed=$((end_time - start_time))
    
    # Stop request generator
    kill $request_pid 2>/dev/null || true
    wait $request_pid 2>/dev/null || true
    
    if [ $elapsed -lt 15 ]; then
        log_pass "Orchestrator shutdown completed in ${elapsed}s with active requests"
    else
        log_fail "Orchestrator shutdown took ${elapsed}s (exceeded grace period)"
    fi
    
    save_logs orchestrator "$LOG_DIR/orchestrator_with_requests.log"
}

# ============================================================================
# TEST 4: Verify Resource Cleanup
# ============================================================================

test_resource_cleanup() {
    log_test "Testing resource cleanup after shutdown"
    
    # Check for orphaned processes
    log_info "Checking for orphaned processes..."
    local orphaned=$(ps aux | grep -E 'fluxibri|orchestrator|api_server' | grep -v grep | wc -l || true)
    
    if [ $orphaned -eq 0 ]; then
        log_pass "No orphaned processes found"
    else
        log_fail "Found $orphaned orphaned processes"
        ps aux | grep -E 'fluxibri|orchestrator|api_server' | grep -v grep
    fi
    
    # Check for stray network connections
    log_info "Checking for stray network connections..."
    local connections=$(netstat -an | grep -E ':9000|:9001|:8100' | grep ESTABLISHED | wc -l || true)
    
    if [ $connections -eq 0 ]; then
        log_pass "No stray network connections found"
    else
        log_fail "Found $connections stray network connections"
        netstat -an | grep -E ':9000|:9001|:8100' | grep ESTABLISHED || true
    fi
}

# ============================================================================
# TEST 5: Test Latent Reasoner Shutdown (Known Gap)
# ============================================================================

test_latent_reasoner_shutdown() {
    log_test "Testing Latent Reasoner shutdown (Known Gap)"
    
    local container=$(docker compose ps --quiet latentreasoner 2>/dev/null | head -1)
    if [ -z "$container" ]; then
        log_fail "Latent Reasoner not found"
        return
    fi
    
    log_info "Sending SIGTERM to Latent Reasoner..."
    docker kill --signal=SIGTERM "$container" 2>/dev/null || true
    
    local wait_time=0
    local max_wait=15
    
    while [ $wait_time -lt $max_wait ]; do
        if ! docker ps --filter "id=$container" --filter "status=running" | grep -q .; then
            log_pass "Latent Reasoner stopped (may have been forced)"
            break
        fi
        
        # Check if shutdown signal was processed
        if docker logs "$container" 2>/dev/null | grep -q "shutdown signal\|Received signal\|shutting down"; then
            log_pass "Latent Reasoner responded to SIGTERM"
            break
        fi
        
        sleep 1
        ((wait_time++))
    done
    
    if [ $wait_time -ge $max_wait ]; then
        log_fail "Latent Reasoner did not respond to SIGTERM after $max_wait seconds"
        log_info "This is a KNOWN GAP - service requires SIGKILL"
        
        # Clean up with SIGKILL
        docker kill --signal=SIGKILL "$container" 2>/dev/null || true
    fi
}

# ============================================================================
# Main Test Suite
# ============================================================================

main() {
    echo -e "${BLUE}Phase 1: Baseline${NC}"
    test_baseline_metrics
    echo
    
    echo -e "${BLUE}Phase 2: SIGTERM Response${NC}"
    test_sigterm_response
    echo
    
    # Note: Can't test with active requests without restarting - skip for now
    # echo -e "${BLUE}Phase 3: Active Requests${NC}"
    # test_with_active_requests
    # echo
    
    echo -e "${BLUE}Phase 3: Resource Cleanup${NC}"
    test_resource_cleanup
    echo
    
    echo -e "${BLUE}Phase 4: Known Gaps${NC}"
    test_latent_reasoner_shutdown
    echo
    
    echo -e "${BLUE}=== Test Summary ===${NC}"
    echo "Logs saved to: $LOG_DIR"
    echo
    echo -e "${YELLOW}Key Findings:${NC}"
    echo "1. Check SIGTERM response times in each service log"
    echo "2. Verify graceful shutdown messages appear"
    echo "3. Confirm no resource leaks"
    echo "4. Note any services requiring SIGKILL"
    echo
    echo "Next Steps:"
    echo "1. Review logs: cat $LOG_DIR/*.log"
    echo "2. Restart stack: ./fluxibri up --quick --non-interactive"
    echo "3. Run integration tests"
}

# Run tests
main
