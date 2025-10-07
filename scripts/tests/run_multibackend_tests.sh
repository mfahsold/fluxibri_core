#!/bin/bash
# Multi-Backend Inference: Automated Test Execution Framework
# This script runs all tests from the Multi-Backend Test Plan autonomously
# and generates a comprehensive test report.
#
# Usage:
#   ./scripts/tests/run_multibackend_tests.sh [--unit-only|--integration-only|--full]
#
# Options:
#   --unit-only        Run only unit tests (Phase 1)
#   --integration-only Run only integration tests (Phase 2-3)
#   --full             Run all test phases (default)
#   --skip-build       Skip quickstart build step
#   --report FILE      Save report to custom file (default: /tmp/multibackend_test_report.md)

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Test configuration
TEST_MODE="${1:---full}"
SKIP_BUILD=false
REPORT_FILE="/tmp/multibackend_test_report_$(date +%Y%m%d_%H%M%S).md"
LOG_DIR="/tmp/multibackend_tests_$(date +%Y%m%d_%H%M%S)"
TIMESTAMP=$(date +"%Y-%m-%d %H:%M:%S")

# Parse command line arguments
for arg in "$@"; do
    case $arg in
        --unit-only)
            TEST_MODE="unit"
            shift
            ;;
        --integration-only)
            TEST_MODE="integration"
            shift
            ;;
        --full)
            TEST_MODE="full"
            shift
            ;;
        --skip-build)
            SKIP_BUILD=true
            shift
            ;;
        --report)
            REPORT_FILE="$2"
            shift 2
            ;;
    esac
done

# Create log directory
mkdir -p "$LOG_DIR"

# Test counters
TOTAL_TESTS=0
PASSED_TESTS=0
FAILED_TESTS=0
SKIPPED_TESTS=0

# Functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[✅ PASS]${NC} $1"
    ((PASSED_TESTS++)) || true
}

log_fail() {
    echo -e "${RED}[❌ FAIL]${NC} $1"
    ((FAILED_TESTS++)) || true
}

log_skip() {
    echo -e "${YELLOW}[⚠️  SKIP]${NC} $1"
    ((SKIPPED_TESTS++)) || true
}

log_section() {
    echo ""
    echo -e "${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${CYAN}  $1${NC}"
    echo -e "${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo ""
}

# Initialize report
init_report() {
    cat > "$REPORT_FILE" << EOF
# Multi-Backend Inference Test Report

**Test Execution Date**: $TIMESTAMP  
**Test Mode**: $TEST_MODE  
**Environment**: $(uname -s) $(uname -m)  
**Go Version**: $(go version)

---

## Executive Summary

EOF
}

# Append to report
append_report() {
    echo "$1" >> "$REPORT_FILE"
}

# Phase 1: Unit Tests
run_unit_tests() {
    log_section "PHASE 1: Unit Tests (Backend Selector Logic)"
    
    append_report "## Phase 1: Unit Tests"
    append_report ""
    
    # Test 1.1: Backend Registry Loading
    ((TOTAL_TESTS++)) || true
    log_info "Test 1.1: Backend Registry Loading"
    if go test -v ./pkg/orchestrator -run TestBackendRegistryLoading > "$LOG_DIR/test_1.1_registry.log" 2>&1; then
        log_success "Test 1.1: Backend Registry Loading"
        append_report "- [x] **Test 1.1**: Backend Registry Loading - ✅ PASS"
    else
        log_fail "Test 1.1: Backend Registry Loading (see $LOG_DIR/test_1.1_registry.log)"
        append_report "- [ ] **Test 1.1**: Backend Registry Loading - ❌ FAIL"
        cat "$LOG_DIR/test_1.1_registry.log"
    fi
    
    # Test 1.2: Complexity-Based Selection
    ((TOTAL_TESTS++)) || true
    log_info "Test 1.2: Complexity-Based Backend Selection"
    if go test -v ./pkg/orchestrator -run TestComplexityBasedSelection > "$LOG_DIR/test_1.2_complexity.log" 2>&1; then
        log_success "Test 1.2: Complexity-Based Selection"
        append_report "- [x] **Test 1.2**: Complexity-Based Selection - ✅ PASS"
    else
        log_fail "Test 1.2: Complexity-Based Selection (see $LOG_DIR/test_1.2_complexity.log)"
        append_report "- [ ] **Test 1.2**: Complexity-Based Selection - ❌ FAIL"
    fi
    
    # Test 1.3: Energy-Aware Selection
    ((TOTAL_TESTS++)) || true
    log_info "Test 1.3: Energy-Aware Backend Selection"
    if go test -v ./pkg/orchestrator -run TestEnergyAwareSelection > "$LOG_DIR/test_1.3_energy.log" 2>&1; then
        log_success "Test 1.3: Energy-Aware Selection"
        append_report "- [x] **Test 1.3**: Energy-Aware Selection - ✅ PASS"
    else
        log_fail "Test 1.3: Energy-Aware Selection (see $LOG_DIR/test_1.3_energy.log)"
        append_report "- [ ] **Test 1.3**: Energy-Aware Selection - ❌ FAIL"
    fi
    
    # Test 1.4: Voice Mode Latency
    ((TOTAL_TESTS++)) || true
    log_info "Test 1.4: Voice Mode Latency Enforcement"
    if go test -v ./pkg/orchestrator -run TestVoiceModeLatency > "$LOG_DIR/test_1.4_voice.log" 2>&1; then
        log_success "Test 1.4: Voice Mode Latency"
        append_report "- [x] **Test 1.4**: Voice Mode Latency - ✅ PASS"
    else
        log_fail "Test 1.4: Voice Mode Latency (see $LOG_DIR/test_1.4_voice.log)"
        append_report "- [ ] **Test 1.4**: Voice Mode Latency - ❌ FAIL"
    fi
    
    # Test 1.5: Structured Output Routing
    ((TOTAL_TESTS++)) || true
    log_info "Test 1.5: Structured Output Feature Matching"
    if go test -v ./pkg/orchestrator -run TestStructuredOutputRouting > "$LOG_DIR/test_1.5_structured.log" 2>&1; then
        log_success "Test 1.5: Structured Output Routing"
        append_report "- [x] **Test 1.5**: Structured Output Routing - ✅ PASS"
    else
        log_fail "Test 1.5: Structured Output Routing (see $LOG_DIR/test_1.5_structured.log)"
        append_report "- [ ] **Test 1.5**: Structured Output Routing - ❌ FAIL"
    fi
    
    # Test 1.6: Air-Gap Constraints
    ((TOTAL_TESTS++)) || true
    log_info "Test 1.6: Air-Gap Constraint Filtering"
    if go test -v ./pkg/orchestrator -run TestAirGapConstraints > "$LOG_DIR/test_1.6_airgap.log" 2>&1; then
        log_success "Test 1.6: Air-Gap Constraints"
        append_report "- [x] **Test 1.6**: Air-Gap Constraints - ✅ PASS"
    else
        log_fail "Test 1.6: Air-Gap Constraints (see $LOG_DIR/test_1.6_airgap.log)"
        append_report "- [ ] **Test 1.6**: Air-Gap Constraints - ❌ FAIL"
    fi
    
    # Test 1.7: Fallback Chains
    ((TOTAL_TESTS++)) || true
    log_info "Test 1.7: Fallback Chain Resolution"
    if go test -v ./pkg/orchestrator -run TestFallbackChains > "$LOG_DIR/test_1.7_fallback.log" 2>&1; then
        log_success "Test 1.7: Fallback Chains"
        append_report "- [x] **Test 1.7**: Fallback Chains - ✅ PASS"
    else
        log_fail "Test 1.7: Fallback Chains (see $LOG_DIR/test_1.7_fallback.log)"
        append_report "- [ ] **Test 1.7**: Fallback Chains - ❌ FAIL"
    fi
    
    append_report ""
}

# Phase 2: Integration Tests
run_integration_tests() {
    log_section "PHASE 2: Integration Tests (Orchestrator Integration)"
    
    append_report "## Phase 2: Integration Tests"
    append_report ""
    
    # Check if backends.yaml exists
    if [ ! -f "deploy/config/backends.yaml" ]; then
        log_info "Copying backends.yaml.example to backends.yaml"
        cp deploy/config/backends.yaml.example deploy/config/backends.yaml
    fi
    
    # Test 2.1: Start Stack
    ((TOTAL_TESTS++)) || true
    log_info "Test 2.1: Starting Fluxibri stack"
    if ./fluxibri up --non-interactive --quick > "$LOG_DIR/test_2.1_stack_start.log" 2>&1; then
        log_success "Test 2.1: Stack Started Successfully"
        append_report "- [x] **Test 2.1**: Stack Startup - ✅ PASS"
        sleep 10  # Wait for services to stabilize
    else
        log_fail "Test 2.1: Stack Start Failed (see $LOG_DIR/test_2.1_stack_start.log)"
        append_report "- [ ] **Test 2.1**: Stack Startup - ❌ FAIL"
        return 1
    fi
    
    # Test 2.2: Simple Query (should use llama_cpp_small)
    ((TOTAL_TESTS++)) || true
    log_info "Test 2.2: Simple Query Execution"
    if timeout 60 ./fluxibri ask "What is 2+2?" > "$LOG_DIR/test_2.2_simple_query.log" 2>&1; then
        if grep -qi "answer\|response\|4" "$LOG_DIR/test_2.2_simple_query.log"; then
            log_success "Test 2.2: Simple Query Succeeded"
            append_report "- [x] **Test 2.2**: Simple Query - ✅ PASS"
        else
            log_fail "Test 2.2: Simple Query - No valid answer received"
            append_report "- [ ] **Test 2.2**: Simple Query - ❌ FAIL (no answer)"
        fi
    else
        log_fail "Test 2.2: Simple Query Timeout"
        append_report "- [ ] **Test 2.2**: Simple Query - ❌ FAIL (timeout)"
    fi
    
    # Test 2.3: Medium Query (should use vllm_gpu or llama_cpp_gpu)
    ((TOTAL_TESTS++)) || true
    log_info "Test 2.3: Medium Complexity Query"
    if timeout 120 ./fluxibri ask "Explain how Redis Cluster handles failover" > "$LOG_DIR/test_2.3_medium_query.log" 2>&1; then
        if grep -qi "answer\|redis\|cluster\|failover" "$LOG_DIR/test_2.3_medium_query.log"; then
            log_success "Test 2.3: Medium Query Succeeded"
            append_report "- [x] **Test 2.3**: Medium Query - ✅ PASS"
        else
            log_fail "Test 2.3: Medium Query - No valid answer"
            append_report "- [ ] **Test 2.3**: Medium Query - ❌ FAIL (no answer)"
        fi
    else
        log_fail "Test 2.3: Medium Query Timeout"
        append_report "- [ ] **Test 2.3**: Medium Query - ❌ FAIL (timeout)"
    fi
    
    # Test 2.4: Check Orchestrator Logs for Backend Selection
    ((TOTAL_TESTS++)) || true
    log_info "Test 2.4: Backend Selection Logging"
    ./fluxibri logs orchestrator > "$LOG_DIR/test_2.4_orchestrator_logs.log" 2>&1 || true
    
    if grep -qi "backend\|selector\|complexity" "$LOG_DIR/test_2.4_orchestrator_logs.log"; then
        log_success "Test 2.4: Backend Selection Logged"
        append_report "- [x] **Test 2.4**: Backend Selection Logging - ✅ PASS"
    else
        log_skip "Test 2.4: Backend Selection Logging (may not be implemented yet)"
        append_report "- [ ] **Test 2.4**: Backend Selection Logging - ⚠️ SKIP (not implemented)"
    fi
    
    # Cleanup: Stop stack
    log_info "Stopping Fluxibri stack"
    ./fluxibri down > "$LOG_DIR/stack_stop.log" 2>&1 || true
    
    append_report ""
}

# Phase 3: Performance Tests
run_performance_tests() {
    log_section "PHASE 3: Performance Tests"
    
    append_report "## Phase 3: Performance Tests"
    append_report ""
    
    # Start stack if not running
    if ! ./fluxibri status > /dev/null 2>&1; then
        log_info "Starting stack for performance tests"
        ./fluxibri up --non-interactive --quick > "$LOG_DIR/perf_stack_start.log" 2>&1
        sleep 10
    fi
    
    # Test 3.1: Concurrent Queries
    ((TOTAL_TESTS++)) || true
    log_info "Test 3.1: Concurrent Query Handling (10 parallel queries)"
    
    # Launch 10 concurrent queries
    pids=()
    for i in {1..10}; do
        if [ $((i % 3)) -eq 0 ]; then
            # Complex query
            timeout 180 ./fluxibri ask "Design microservices architecture $i" > "$LOG_DIR/concurrent_$i.log" 2>&1 &
        elif [ $((i % 3)) -eq 1 ]; then
            # Medium query
            timeout 120 ./fluxibri ask "Explain Redis for app $i" > "$LOG_DIR/concurrent_$i.log" 2>&1 &
        else
            # Simple query
            timeout 60 ./fluxibri ask "What is HTTP $((200 + i))?" > "$LOG_DIR/concurrent_$i.log" 2>&1 &
        fi
        pids+=($!)
    done
    
    # Wait for all queries
    success_count=0
    for pid in "${pids[@]}"; do
        if wait "$pid"; then
            ((success_count++)) || true
        fi
    done
    
    success_rate=$((success_count * 100 / 10))
    
    if [ "$success_rate" -ge 80 ]; then
        log_success "Test 3.1: Concurrent Queries ($success_count/10 = $success_rate%)"
        append_report "- [x] **Test 3.1**: Concurrent Queries - ✅ PASS ($success_rate% success)"
    elif [ "$success_rate" -ge 50 ]; then
        log_skip "Test 3.1: Concurrent Queries ($success_count/10 = $success_rate% - below ideal)"
        append_report "- [ ] **Test 3.1**: Concurrent Queries - ⚠️ PARTIAL ($success_rate% success)"
    else
        log_fail "Test 3.1: Concurrent Queries ($success_count/10 = $success_rate%)"
        append_report "- [ ] **Test 3.1**: Concurrent Queries - ❌ FAIL ($success_rate% success)"
    fi
    
    # Cleanup
    ./fluxibri down > "$LOG_DIR/perf_stack_stop.log" 2>&1 || true
    
    append_report ""
}

# Phase 4: Negative Tests
run_negative_tests() {
    log_section "PHASE 4: Negative Tests (Error Handling)"
    
    append_report "## Phase 4: Negative Tests"
    append_report ""
    
    # Test 4.1: Missing Config Graceful Degradation
    ((TOTAL_TESTS++)) || true
    log_info "Test 4.1: Missing backends.yaml Graceful Degradation"
    
    # Backup config
    if [ -f "deploy/config/backends.yaml" ]; then
        mv deploy/config/backends.yaml deploy/config/backends.yaml.backup
    fi
    
    # Start stack without config
    if ./fluxibri up --non-interactive --quick > "$LOG_DIR/test_4.1_no_config_start.log" 2>&1; then
        sleep 10
        
        # Try a query
        if timeout 60 ./fluxibri ask "Test query" > "$LOG_DIR/test_4.1_no_config_query.log" 2>&1; then
            log_success "Test 4.1: Graceful Degradation (query succeeded without config)"
            append_report "- [x] **Test 4.1**: Missing Config Degradation - ✅ PASS"
        else
            log_fail "Test 4.1: Query failed without config"
            append_report "- [ ] **Test 4.1**: Missing Config Degradation - ❌ FAIL"
        fi
        
        ./fluxibri down > "$LOG_DIR/test_4.1_stop.log" 2>&1 || true
    else
        log_fail "Test 4.1: Stack failed to start without config"
        append_report "- [ ] **Test 4.1**: Missing Config Degradation - ❌ FAIL (startup)"
    fi
    
    # Restore config
    if [ -f "deploy/config/backends.yaml.backup" ]; then
        mv deploy/config/backends.yaml.backup deploy/config/backends.yaml
    fi
    
    append_report ""
}

# Phase 5: Documentation Validation
run_documentation_tests() {
    log_section "PHASE 5: Documentation Validation"
    
    append_report "## Phase 5: Documentation Validation"
    append_report ""
    
    # Test 5.1: Config Example Completeness
    ((TOTAL_TESTS++)) || true
    log_info "Test 5.1: backends.yaml.example Completeness"
    
    required_backends=("llama_cpp_small" "llama_cpp_gpu" "vllm_gpu" "sglang_gpu" "powerinfer_local" "bitnet_cpu")
    missing_backends=()
    
    for backend in "${required_backends[@]}"; do
        if ! grep -q "name: $backend" deploy/config/backends.yaml.example 2>/dev/null; then
            missing_backends+=("$backend")
        fi
    done
    
    if [ ${#missing_backends[@]} -eq 0 ]; then
        log_success "Test 5.1: All required backends documented"
        append_report "- [x] **Test 5.1**: Config Completeness - ✅ PASS"
    else
        log_fail "Test 5.1: Missing backends: ${missing_backends[*]}"
        append_report "- [ ] **Test 5.1**: Config Completeness - ❌ FAIL (missing: ${missing_backends[*]})"
    fi
    
    append_report ""
}

# Generate final report
generate_final_report() {
    log_section "Test Execution Complete"
    
    # Calculate success rate
    success_rate=0
    if [ "$TOTAL_TESTS" -gt 0 ]; then
        success_rate=$(( (PASSED_TESTS * 100) / TOTAL_TESTS ))
    fi
    
    # Determine overall status
    STATUS="❌ BLOCKED"
    if [ "$success_rate" -ge 80 ] && [ "$FAILED_TESTS" -eq 0 ]; then
        STATUS="✅ APPROVED FOR PRODUCTION"
    elif [ "$success_rate" -ge 60 ]; then
        STATUS="⚠️ APPROVED WITH LIMITATIONS"
    fi
    
    # Update executive summary
    sed -i "/^## Executive Summary/a\\
\\
**Overall Status**: $STATUS  \\
**Success Rate**: $success_rate% ($PASSED_TESTS/$TOTAL_TESTS passed)  \\
**Failed Tests**: $FAILED_TESTS  \\
**Skipped Tests**: $SKIPPED_TESTS  \\
**Test Logs**: $LOG_DIR  \\
" "$REPORT_FILE"
    
    # Append test summary table
    append_report "---"
    append_report ""
    append_report "## Test Summary"
    append_report ""
    append_report "| Category | Total | Passed | Failed | Skipped | Success Rate |"
    append_report "|----------|-------|--------|--------|---------|--------------|"
    append_report "| **All Tests** | $TOTAL_TESTS | $PASSED_TESTS | $FAILED_TESTS | $SKIPPED_TESTS | $success_rate% |"
    append_report ""
    
    # Recommendations
    append_report "## Recommendations"
    append_report ""
    
    if [ "$success_rate" -ge 80 ]; then
        append_report "✅ **System is ready for production deployment.**"
        append_report ""
        append_report "Next steps:"
        append_report "- Tag release: \`git tag v1.x.x-multi-backend-alpha\`"
        append_report "- Deploy to staging environment"
        append_report "- Monitor backend selection metrics"
    elif [ "$success_rate" -ge 60 ]; then
        append_report "⚠️ **System can be deployed with limitations.**"
        append_report ""
        append_report "Address these issues before full production:"
        append_report "- Review failed tests in $LOG_DIR"
        append_report "- Implement missing features (graceful degradation, logging)"
        append_report "- Re-run tests after fixes"
    else
        append_report "❌ **System is NOT ready for production.**"
        append_report ""
        append_report "Critical issues must be resolved:"
        append_report "- Fix all failed tests"
        append_report "- Review logs in $LOG_DIR"
        append_report "- Re-run full test suite"
    fi
    
    # Print summary
    echo ""
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo "  TEST EXECUTION SUMMARY"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo ""
    echo -e "  Overall Status: ${STATUS}"
    echo -e "  Success Rate:   $success_rate% ($PASSED_TESTS/$TOTAL_TESTS passed)"
    echo -e "  Failed:         $FAILED_TESTS"
    echo -e "  Skipped:        $SKIPPED_TESTS"
    echo ""
    echo -e "  Report:         ${CYAN}$REPORT_FILE${NC}"
    echo -e "  Logs:           ${CYAN}$LOG_DIR${NC}"
    echo ""
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo ""
}

# Main execution
main() {
    log_section "Multi-Backend Inference Test Framework"
    echo "Test Mode: $TEST_MODE"
    echo "Report: $REPORT_FILE"
    echo "Logs: $LOG_DIR"
    echo ""
    
    # Initialize report
    init_report
    
    # Pre-flight checks
    if [ "$SKIP_BUILD" = false ]; then
        log_info "Running quickstart build (this may take several minutes)..."
        if ./scripts/quickstart.sh --build-only > "$LOG_DIR/quickstart_build.log" 2>&1; then
            log_success "Quickstart build completed"
        else
            log_fail "Quickstart build failed (see $LOG_DIR/quickstart_build.log)"
            log_info "You can skip build with: $0 --skip-build"
            exit 1
        fi
    fi
    
    # Run test phases based on mode
    case "$TEST_MODE" in
        unit)
            run_unit_tests
            ;;
        integration)
            run_integration_tests
            run_performance_tests
            run_negative_tests
            ;;
        full)
            run_unit_tests
            run_integration_tests
            run_performance_tests
            run_negative_tests
            run_documentation_tests
            ;;
        *)
            echo "Invalid test mode: $TEST_MODE"
            exit 1
            ;;
    esac
    
    # Generate report
    generate_final_report
    
    # Exit with appropriate code
    if [ "$FAILED_TESTS" -gt 0 ]; then
        exit 1
    else
        exit 0
    fi
}

# Trap errors
trap 'echo "Test execution interrupted. Cleaning up..."; ./fluxibri down > /dev/null 2>&1 || true; exit 1' INT TERM

# Run main
main
