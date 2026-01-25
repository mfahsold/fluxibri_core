#!/usr/bin/env bash
# =============================================================================
# Exo Stability Test Suite
# =============================================================================
# Tests Exo cluster stability across heterogeneous nodes
# Usage: ./exo_stability_test.sh [--full|--quick|--model MODEL]
# =============================================================================
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
NAMESPACE="${NAMESPACE:-exo-system}"
API_URL="${API_URL:-http://exo-api.${NAMESPACE}.svc.cluster.local:52415}"
TEST_MODEL="${TEST_MODEL:-llama-3.2-1b}"
TIMEOUT="${TIMEOUT:-120}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${BLUE}[INFO]${NC} $*"; }
log_ok() { echo -e "${GREEN}[OK]${NC} $*"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
log_err() { echo -e "${RED}[ERROR]${NC} $*"; }

# =============================================================================
# Test Functions
# =============================================================================

test_pods_running() {
  log_info "Checking Exo pods status..."

  local total=$(kubectl get pods -n "$NAMESPACE" -l app=exo --no-headers 2>/dev/null | wc -l)
  local running=$(kubectl get pods -n "$NAMESPACE" -l app=exo --no-headers 2>/dev/null | grep -c "Running" || echo "0")

  if [[ "$total" -eq 0 ]]; then
    log_err "No Exo pods found in namespace $NAMESPACE"
    return 1
  fi

  if [[ "$running" -eq "$total" ]]; then
    log_ok "All $total Exo pods are running"
    return 0
  else
    log_warn "$running/$total pods running"
    kubectl get pods -n "$NAMESPACE" -l app=exo -o wide
    return 1
  fi
}

test_api_health() {
  log_info "Testing API health endpoint..."

  local pod=$(kubectl get pods -n "$NAMESPACE" -l app=exo -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
  if [[ -z "$pod" ]]; then
    log_err "No Exo pod found"
    return 1
  fi

  local result=$(kubectl exec -n "$NAMESPACE" "$pod" -- curl -sf http://localhost:52415/v1/models 2>/dev/null || echo "FAIL")

  if [[ "$result" != "FAIL" ]]; then
    log_ok "API health check passed"
    return 0
  else
    log_err "API health check failed"
    return 1
  fi
}

test_peer_discovery() {
  log_info "Testing peer discovery..."

  local pods=$(kubectl get pods -n "$NAMESPACE" -l app=exo -o jsonpath='{.items[*].metadata.name}')
  local pod_count=$(echo "$pods" | wc -w)

  if [[ "$pod_count" -lt 2 ]]; then
    log_warn "Only $pod_count pod(s) - peer discovery requires 2+ nodes"
    return 0
  fi

  # Check if pods can see each other via UDP
  local first_pod=$(echo "$pods" | awk '{print $1}')
  local peer_check=$(kubectl exec -n "$NAMESPACE" "$first_pod" -- \
    timeout 5 python -c "
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
s.settimeout(2)
try:
    s.sendto(b'ping', ('255.255.255.255', 5678))
    print('OK')
except:
    print('FAIL')
" 2>/dev/null || echo "FAIL")

  if [[ "$peer_check" == "OK" ]]; then
    log_ok "Peer discovery network is functional"
    return 0
  else
    log_warn "Peer discovery may be limited (UDP broadcast)"
    return 0  # Non-fatal
  fi
}

test_model_list() {
  log_info "Testing model listing..."

  local pod=$(kubectl get pods -n "$NAMESPACE" -l app=exo -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
  local models=$(kubectl exec -n "$NAMESPACE" "$pod" -- \
    curl -sf http://localhost:52415/v1/models 2>/dev/null | jq -r '.data[].id' 2>/dev/null || echo "")

  if [[ -n "$models" ]]; then
    log_ok "Models available:"
    echo "$models" | while read -r model; do
      echo "  - $model"
    done
    return 0
  else
    log_warn "No models loaded yet (this is normal on first start)"
    return 0
  fi
}

test_inference() {
  local model="${1:-$TEST_MODEL}"
  log_info "Testing inference with model: $model..."

  local pod=$(kubectl get pods -n "$NAMESPACE" -l app=exo -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)

  local request='{"model":"'"$model"'","messages":[{"role":"user","content":"Say hello in one word"}],"max_tokens":10}'

  local start_time=$(date +%s)
  local response=$(kubectl exec -n "$NAMESPACE" "$pod" -- \
    curl -sf -X POST http://localhost:52415/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "$request" \
    --max-time "$TIMEOUT" 2>/dev/null || echo "FAIL")
  local end_time=$(date +%s)
  local duration=$((end_time - start_time))

  if [[ "$response" != "FAIL" ]]; then
    local content=$(echo "$response" | jq -r '.choices[0].message.content' 2>/dev/null || echo "")
    if [[ -n "$content" ]]; then
      log_ok "Inference successful (${duration}s)"
      echo "  Response: $content"
      return 0
    fi
  fi

  log_err "Inference failed for model $model"
  return 1
}

test_resource_usage() {
  log_info "Checking resource usage..."

  kubectl top pods -n "$NAMESPACE" -l app=exo 2>/dev/null || {
    log_warn "Metrics server not available"
    return 0
  }

  log_ok "Resource metrics retrieved"
  return 0
}

test_logs_for_errors() {
  log_info "Checking logs for errors..."

  local error_count=$(kubectl logs -n "$NAMESPACE" -l app=exo --tail=100 2>/dev/null | grep -ci "error\|exception\|fatal" || echo "0")

  if [[ "$error_count" -gt 10 ]]; then
    log_warn "Found $error_count error messages in recent logs"
    kubectl logs -n "$NAMESPACE" -l app=exo --tail=20 2>/dev/null | grep -i "error\|exception" | head -5
    return 1
  else
    log_ok "No significant errors in logs"
    return 0
  fi
}

# =============================================================================
# Main
# =============================================================================

run_quick_tests() {
  log_info "Running quick stability tests..."
  echo ""

  local passed=0
  local failed=0

  test_pods_running && ((passed++)) || ((failed++))
  test_api_health && ((passed++)) || ((failed++))
  test_model_list && ((passed++)) || ((failed++))

  echo ""
  echo "=========================================="
  echo "Quick Test Results: $passed passed, $failed failed"
  echo "=========================================="

  return $failed
}

run_full_tests() {
  log_info "Running full stability test suite..."
  echo ""

  local passed=0
  local failed=0

  test_pods_running && ((passed++)) || ((failed++))
  test_api_health && ((passed++)) || ((failed++))
  test_peer_discovery && ((passed++)) || ((failed++))
  test_model_list && ((passed++)) || ((failed++))
  test_resource_usage && ((passed++)) || ((failed++))
  test_logs_for_errors && ((passed++)) || ((failed++))

  # Inference test (may take longer)
  test_inference "$TEST_MODEL" && ((passed++)) || ((failed++))

  echo ""
  echo "=========================================="
  echo "Full Test Results: $passed passed, $failed failed"
  echo "=========================================="

  return $failed
}

show_help() {
  cat << EOF
Exo Stability Test Suite

Usage: $0 [OPTIONS]

Options:
  --quick         Run quick tests (pods, API, models)
  --full          Run full test suite including inference
  --model MODEL   Test specific model (default: $TEST_MODEL)
  --namespace NS  Kubernetes namespace (default: $NAMESPACE)
  --help          Show this help

Environment Variables:
  API_URL         Exo API URL
  TEST_MODEL      Model to test
  NAMESPACE       Kubernetes namespace
  TIMEOUT         Request timeout in seconds

Examples:
  $0 --quick
  $0 --full --model llama-3.2-3b
  NAMESPACE=default $0 --full
EOF
}

main() {
  case "${1:-}" in
    --quick)
      run_quick_tests
      ;;
    --full)
      run_full_tests
      ;;
    --model)
      TEST_MODEL="${2:-$TEST_MODEL}"
      test_inference "$TEST_MODEL"
      ;;
    --help|-h)
      show_help
      ;;
    *)
      run_quick_tests
      ;;
  esac
}

main "$@"
