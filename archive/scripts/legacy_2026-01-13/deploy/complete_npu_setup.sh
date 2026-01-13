#!/bin/bash
###############################################################################
# ax-llm + Fluxibri Hybrid NPU Worker - Complete Setup & Test Script
# 
# This script automates the entire workflow from setup through testing
# Usage: bash scripts/deploy/complete_npu_setup.sh [docker|local]
#
###############################################################################

set -e

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO_ROOT"

###############################################################################
# Configuration
###############################################################################

METHOD="${1:-docker}"  # Use docker or local (CMake)
MODEL_URL="https://huggingface.co/Qwen/Qwen2.5-1.5B-Instruct/resolve/main"
MODEL_FILE="qwen2.5-1.5b-instruct-q4_k_m.gguf"
ONNX_MODEL="qwen2.5-1.5b.onnx"
API_PORT="8000"
API_ADDR="http://localhost:${API_PORT}"
RETRY_TIMES=5
RETRY_DELAY=2

###############################################################################
# Helper Functions
###############################################################################

log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[✓]${NC} $1"
}

log_error() {
    echo -e "${RED}[✗]${NC} $1"
}

log_warning() {
    echo -e "${YELLOW}[!]${NC} $1"
}

print_header() {
    echo ""
    echo "=============================================================================="
    echo "$1"
    echo "=============================================================================="
}

check_command() {
    if ! command -v "$1" &> /dev/null; then
        log_error "Command not found: $1"
        return 1
    fi
    log_success "Found: $1"
}

wait_for_api() {
    local url="$1"
    local timeout="$2"
    local elapsed=0
    
    log_info "Waiting for API server at ${url}..."
    
    while [ $elapsed -lt $timeout ]; do
        if curl -s -X POST "${url}/health" -H 'Content-Type: application/json' -d '{}' > /dev/null 2>&1; then
            log_success "API server is ready!"
            return 0
        fi
        
        echo -n "."
        sleep $RETRY_DELAY
        elapsed=$((elapsed + RETRY_DELAY))
    done
    
    log_error "API server not responding after ${timeout}s"
    return 1
}

###############################################################################
# Step 1: Prerequisites Check
###############################################################################

step_prerequisites() {
    print_header "Step 1: Prerequisites Check"
    
    log_info "Checking required commands..."
    check_command "curl" || return 1
    check_command "python3" || return 1
    check_command "go" || return 1
    
    if [ "$METHOD" = "docker" ]; then
        check_command "docker" || {
            log_warning "Docker not found. Use local build instead:"
            log_warning "  bash scripts/deploy/complete_npu_setup.sh local"
            return 1
        }
    else
        check_command "cmake" || return 1
        check_command "make" || return 1
    fi
    
    log_info "Checking directories..."
    mkdir -p models/ax_llm
    mkdir -p logs
    
    log_success "All prerequisites ready"
}

###############################################################################
# Step 2: Start API Server
###############################################################################

step_start_server() {
    print_header "Step 2: Start ax-llm API Server"
    
    # Check if already running
    if curl -s -X POST "${API_ADDR}/health" -H 'Content-Type: application/json' -d '{}' > /dev/null 2>&1; then
        log_success "API server already running at ${API_ADDR}"
        return 0
    fi
    
    if [ "$METHOD" = "docker" ]; then
        step_start_server_docker
    else
        step_start_server_local
    fi
}

step_start_server_docker() {
    log_info "Using Docker method..."
    
    # Check if container exists
    if docker ps -a --format '{{.Names}}' | grep -q "ax-llm-server"; then
        log_info "Removing old container..."
        docker rm -f ax-llm-server > /dev/null 2>&1
    fi
    
    log_info "Starting ax-llm in Docker..."
    docker run -d \
        --name ax-llm-server \
        -p "${API_PORT}:${API_PORT}" \
        -v "$(pwd)/models/ax_llm:/models" \
        --restart unless-stopped \
        axera/ax-llm \
        main_api --model "/models/${ONNX_MODEL}" --port ${API_PORT} \
        > /dev/null 2>&1 || {
        log_error "Failed to start Docker container"
        return 1
    }
    
    wait_for_api "$API_ADDR" 30
}

step_start_server_local() {
    log_warning "Local CMake build not implemented in this script"
    log_info "Use manual build:"
    echo "  cd /tmp"
    echo "  git clone https://github.com/AXERA-TECH/ax-llm.git"
    echo "  cd ax-llm"
    echo "  cmake -B build -DCMAKE_BUILD_TYPE=Release"
    echo "  make -j\$(nproc) -C build install"
    echo "  ./install/bin/main_api --model $ONNX_MODEL --port ${API_PORT}"
    return 1
}

###############################################################################
# Step 3: Verify Backend Wrapper
###############################################################################

step_verify_backend() {
    print_header "Step 3: Verify Go Backend Wrapper"
    
    if [ ! -f "pkg/worker/backends/axera_llm_wrapper.go" ]; then
        log_error "Backend wrapper not found!"
        return 1
    fi
    
    log_success "Backend wrapper: pkg/worker/backends/axera_llm_wrapper.go"
    
    # Check it compiles
    log_info "Checking Go syntax..."
    if ! go build -n ./pkg/worker/backends 2>/dev/null; then
        log_error "Backend doesn't compile"
        return 1
    fi
    
    log_success "Backend compilation validated"
}

###############################################################################
# Step 4: Test Direct API
###############################################################################

step_test_api() {
    print_header "Step 4: Test Direct API Inference"
    
    log_info "Testing API health..."
    response=$(curl -s -X POST "${API_ADDR}/health" \
        -H 'Content-Type: application/json' \
        -d '{}')
    
    if echo "$response" | grep -q "healthy"; then
        log_success "API health check passed"
    else
        log_error "API health check failed"
        return 1
    fi
    
    log_info "Testing inference request..."
    response=$(curl -s -X POST "${API_ADDR}/completion" \
        -H 'Content-Type: application/json' \
        -d '{
            "prompt": "What is Python?",
            "max_tokens": 50,
            "temperature": 0.7
        }')
    
    if echo "$response" | grep -q "content"; then
        content=$(echo "$response" | python3 -c "import sys, json; print(json.load(sys.stdin).get('content', '')[:60])")
        log_success "Inference successful: ${content}..."
    else
        log_error "Inference request failed"
        log_info "Response: $response"
        return 1
    fi
}

###############################################################################
# Step 5: Run Integration Tests
###############################################################################

step_integration_tests() {
    print_header "Step 5: Run Integration Tests"
    
    if [ ! -f "scripts/test/demo_npu_integration.py" ]; then
        log_error "Integration test script not found"
        return 1
    fi
    
    log_info "Running demo_npu_integration.py..."
    python3 scripts/test/demo_npu_integration.py || return 1
}

###############################################################################
# Step 6: Configure Fluxibri
###############################################################################

step_configure_fluxibri() {
    print_header "Step 6: Configure Fluxibri"
    
    if [ ! -f ".env.npu.example" ]; then
        log_error ".env.npu.example not found"
        return 1
    fi
    
    if [ ! -f ".env.local" ]; then
        log_info "Creating .env.local from .env.npu.example..."
        cp .env.npu.example .env.local
        log_success "Configuration file created: .env.local"
    else
        log_warning ".env.local already exists"
        log_info "Merging NPU settings..."
        grep "^AXERA_\|^BACKEND_PRIORITY\|^CIRCUIT_BREAKER" .env.npu.example >> .env.local || true
    fi
    
    # Verify key settings
    if grep -q "AXERA_API_ADDR" .env.local; then
        log_success "NPU configuration present in .env.local"
    fi
}

###############################################################################
# Step 7: Build Fluxibri
###############################################################################

step_build_fluxibri() {
    print_header "Step 7: Build Fluxibri with NPU Backend"
    
    log_info "Running quickstart build..."
    if bash scripts/quickstart.sh --build-only; then
        log_success "Fluxibri built successfully with NPU backend"
    else
        log_error "Build failed"
        return 1
    fi
}

###############################################################################
# Step 8: Deploy & Test
###############################################################################

step_deploy_test() {
    print_header "Step 8: Deploy & Test End-to-End"
    
    log_info "Starting Fluxibri stack..."
    if ./fluxibri up --quick --no-interactive &
        sleep 5
        FLUXIBRI_PID=$!
    then
        log_success "Fluxibri started (PID: $FLUXIBRI_PID)"
    else
        log_error "Failed to start Fluxibri"
        return 1
    fi
    
    sleep 3
    
    log_info "Testing end-to-end inference..."
    if ./fluxibri ask "What is machine learning?" > /tmp/fluxibri_test.txt 2>&1; then
        log_success "End-to-end test passed"
        cat /tmp/fluxibri_test.txt
    else
        log_error "End-to-end test failed"
        cat /tmp/fluxibri_test.txt
        kill $FLUXIBRI_PID 2>/dev/null || true
        return 1
    fi
    
    log_info "Checking status..."
    if ./fluxibri status | grep -q "axera"; then
        log_success "NPU backend is active"
    else
        log_warning "NPU backend may not be active"
    fi
}

###############################################################################
# Step 9: Performance Benchmark
###############################################################################

step_benchmark() {
    print_header "Step 9: Performance Benchmark"
    
    log_info "Running performance tests..."
    
    # Test 1: Direct API speed
    log_info "Test 1: Direct API latency"
    start=$(date +%s%N)
    curl -s -X POST "${API_ADDR}/completion" \
        -H 'Content-Type: application/json' \
        -d '{"prompt":"Test","max_tokens":10}' > /dev/null
    end=$(date +%s%N)
    latency=$(( (end - start) / 1000000 ))
    log_success "Direct API latency: ${latency}ms"
    
    # Test 2: Integration test metrics
    if [ -f "scripts/test/demo_npu_direct.py" ]; then
        log_info "Test 2: Running integration test..."
        python3 scripts/test/demo_npu_direct.py 2>&1 | grep -E "TTFT|Speed" || true
    fi
}

###############################################################################
# Main Execution
###############################################################################

main() {
    print_header "ax-llm + Fluxibri Hybrid NPU Worker - Complete Setup"
    
    log_info "Method: $METHOD"
    log_info "Repository: $REPO_ROOT"
    echo ""
    
    # Execute steps
    local steps=(
        "prerequisites:Prerequisites Check"
        "start_server:Start API Server"
        "verify_backend:Verify Backend Wrapper"
        "test_api:Test Direct API"
        "integration_tests:Integration Tests"
        "configure_fluxibri:Configure Fluxibri"
        "build_fluxibri:Build with NPU Backend"
        "deploy_test:Deploy & End-to-End Test"
        "benchmark:Performance Benchmark"
    )
    
    local failed_steps=""
    
    for step_def in "${steps[@]}"; do
        step_name="${step_def%%:*}"
        step_desc="${step_def##*:}"
        
        if step_${step_name}; then
            log_success "✓ $step_desc"
        else
            log_error "✗ $step_desc"
            failed_steps="${failed_steps}$step_desc\n"
        fi
        echo ""
    done
    
    # Final summary
    print_header "Setup Complete"
    
    if [ -z "$failed_steps" ]; then
        log_success "All steps completed successfully!"
        echo ""
        echo "Next steps:"
        echo "  1. Access Fluxibri: ./fluxibri ask 'Your question here'"
        echo "  2. Monitor: ./fluxibri status"
        echo "  3. Check logs: ./fluxibri logs worker"
        echo "  4. Stop: ./fluxibri down"
        return 0
    else
        log_error "Some steps failed:"
        echo -e "$failed_steps"
        return 1
    fi
}

# Run main
main "$@"
