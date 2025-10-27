#!/bin/bash
# scripts/deploy/setup_ax_llm_integration.sh
# Setup ax-llm from GitHub for Fluxibri hybrid worker integration
# This script:
# 1. Clones ax-llm repository
# 2. Downloads/verifies AXCL SDK
# 3. Builds ax-llm API server
# 4. Configures Fluxibri backend selection
# 5. Tests integration

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Config
WORKSPACE="${WORKSPACE:-$(pwd)}"
AX_LLM_DIR="${WORKSPACE}/../ax-llm"
AXCL_SDK_DIR="${AXCL_SDK_DIR:-/opt/axcl-sdk}"
AX_LLM_MODELS_DIR="${WORKSPACE}/models/ax_llm"
LOG_DIR="${WORKSPACE}/logs"
TIMESTAMP=$(date +"%Y%m%d_%H%M%S")
LOG_FILE="${LOG_DIR}/ax_llm_setup_${TIMESTAMP}.log"

# Create log directory
mkdir -p "${LOG_DIR}" "${AX_LLM_MODELS_DIR}"

# Logging function
log() {
    echo -e "[$(date +'%Y-%m-%d %H:%M:%S')] $*" | tee -a "${LOG_FILE}"
}

log_section() {
    echo -e "\n${BLUE}=== $* ===${NC}" | tee -a "${LOG_FILE}"
}

log_success() {
    echo -e "${GREEN}✓ $*${NC}" | tee -a "${LOG_FILE}"
}

log_error() {
    echo -e "${RED}✗ $*${NC}" | tee -a "${LOG_FILE}"
}

log_warning() {
    echo -e "${YELLOW}⚠ $*${NC}" | tee -a "${LOG_FILE}"
}

# ============================================================================
# 1. Check prerequisites
# ============================================================================

log_section "Checking prerequisites"

# Check for required tools
required_tools=("git" "cmake" "g++" "make" "curl")
for tool in "${required_tools[@]}"; do
    if ! command -v "$tool" &> /dev/null; then
        log_error "$tool not found. Please install it."
        exit 1
    fi
done
log_success "All required tools found"

# Check for Go
if ! command -v go &> /dev/null; then
    log_warning "Go not found. Hybrid backend integration will work, but Go tests won't compile."
else
    log_success "Go $(go version | awk '{print $3}') found"
fi

# Check for AX8850 NPU
log "Checking for AX8850 NPU..."
if lspci 2>/dev/null | grep -qi "axera\|0650"; then
    log_success "AX8850 NPU detected"
else
    log_warning "AX8850 NPU not detected. Install may continue but inference won't use hardware acceleration."
fi

# ============================================================================
# 2. Clone or update ax-llm repository
# ============================================================================

log_section "Setting up ax-llm repository"

if [ -d "${AX_LLM_DIR}" ]; then
    log "Updating existing ax-llm repository..."
    cd "${AX_LLM_DIR}"
    git fetch origin
    git checkout ax-context
else
    log "Cloning ax-llm repository..."
    cd "$(dirname "${AX_LLM_DIR}")"
    git clone -b ax-context https://github.com/AXERA-TECH/ax-llm.git
    cd "${AX_LLM_DIR}"
fi

log_success "ax-llm repository ready at ${AX_LLM_DIR}"

# ============================================================================
# 3. Check AXCL SDK (optional for ax-context, required for ax-core)
# ============================================================================

log_section "Checking AXCL SDK"

if [ -d "${AXCL_SDK_DIR}" ]; then
    log_success "AXCL SDK found at ${AXCL_SDK_DIR}"
    export AXCL_SDK_DIR="${AXCL_SDK_DIR}"
else
    log_warning "AXCL SDK not found at ${AXCL_SDK_DIR}"
    log "For full NPU acceleration, install AXCL SDK from:"
    log "  https://www.axera.com/en/download"
    log "ax-llm can run with CPU inference (slower) without SDK"
fi

# ============================================================================
# 4. Build ax-llm
# ============================================================================

log_section "Building ax-llm"

cd "${AX_LLM_DIR}"

if [ -f "build.sh" ]; then
    log "Running build.sh..."
    if bash build.sh 2>&1 | tee -a "${LOG_FILE}"; then
        log_success "ax-llm build completed"
    else
        log_error "ax-llm build failed. Check logs above."
        exit 1
    fi
else
    log "Manual CMake build..."
    mkdir -p build
    cd build
    cmake .. -DCMAKE_BUILD_TYPE=Release
    make -j$(nproc)
    make install
    cd ..
fi

AX_LLM_BIN="${AX_LLM_DIR}/build/install/bin/main_api"
if [ ! -f "${AX_LLM_BIN}" ]; then
    log_error "main_api binary not found at ${AX_LLM_BIN}"
    exit 1
fi
log_success "ax-llm API server built: ${AX_LLM_BIN}"

# ============================================================================
# 5. Download sample model (optional)
# ============================================================================

log_section "Setting up models"

log "Note: Models need to be in ONNX format for ax-llm"
log "Recommended: Qwen2.5-1.5B or MiniCPM-1.2B"
log "Download from: https://huggingface.co/models?search=onnx"

# Check if we have models
if [ -z "$(find "${AX_LLM_MODELS_DIR}" -name "*.onnx" 2>/dev/null)" ]; then
    log_warning "No ONNX models found in ${AX_LLM_MODELS_DIR}"
    log "You'll need to add ONNX model files manually."
else
    log_success "ONNX models found in ${AX_LLM_MODELS_DIR}"
    ls -lh "${AX_LLM_MODELS_DIR}"/*.onnx | tee -a "${LOG_FILE}"
fi

# ============================================================================
# 6. Update Fluxibri configuration
# ============================================================================

log_section "Updating Fluxibri configuration"

# Create/update .env.local with ax-llm configuration
ENV_LOCAL="${WORKSPACE}/.env.local"

log "Updating ${ENV_LOCAL}..."

# Backup existing
if [ -f "${ENV_LOCAL}" ]; then
    cp "${ENV_LOCAL}" "${ENV_LOCAL}.backup_${TIMESTAMP}"
    log "Backed up existing .env.local"
fi

# Append ax-llm configuration
cat >> "${ENV_LOCAL}" << 'EOF'

# ============================================================================
# ax-llm Integration Configuration (Added by setup_ax_llm_integration.sh)
# ============================================================================

# ax-llm API server endpoint
AXERA_API_ADDR=http://localhost:8000
AXERA_API_PORT=8000

# ax-llm binary path
AX_LLM_BIN=/opt/ax-llm/build/install/bin/main_api

# Model directory for ONNX models
AX_LLM_MODEL_DIR=${AX_LLM_MODELS_DIR}

# Backend priority (try ax-llm first, fall back to llama.cpp)
BACKEND_PRIORITY=axera,llamacpp

# Health check interval (seconds)
HEALTH_CHECK_INTERVAL=30

# Circuit breaker settings
CIRCUIT_BREAKER_THRESHOLD=5
CIRCUIT_BREAKER_TIMEOUT=60

EOF

log_success "Configuration updated in .env.local"

# ============================================================================
# 7. Create test script
# ============================================================================

log_section "Creating test script"

TEST_SCRIPT="${WORKSPACE}/scripts/test/test_ax_llm_integration.py"
mkdir -p "$(dirname "${TEST_SCRIPT}")"

cat > "${TEST_SCRIPT}" << 'TESTEOF'
#!/usr/bin/env python3
"""
Test ax-llm integration with Fluxibri hybrid worker
"""

import os
import sys
import json
import time
import requests
from pathlib import Path

# Add workspace to path
WORKSPACE = Path(__file__).parent.parent.parent
sys.path.insert(0, str(WORKSPACE))

def test_axera_api_health():
    """Test ax-llm API server health"""
    print("\n[TEST] Checking ax-llm API health...")
    
    try:
        resp = requests.post(
            "http://localhost:8000/health",
            json={"prompt": "test", "max_tokens": 1},
            timeout=5
        )
        if resp.status_code == 200:
            print("  ✓ API health check passed")
            return True
        else:
            print(f"  ✗ API returned status {resp.status_code}")
            return False
    except Exception as e:
        print(f"  ✗ Cannot reach API: {e}")
        print("    Start ax-llm with: ./fluxibri start axera")
        return False

def test_axera_inference():
    """Test ax-llm inference"""
    print("\n[TEST] Running ax-llm inference test...")
    
    try:
        payload = {
            "prompt": "What is Python?",
            "max_tokens": 50,
            "temperature": 0.7,
            "top_k": 40,
            "top_p": 0.9,
            "repeat_penalty": 1.1
        }
        
        start = time.time()
        resp = requests.post(
            "http://localhost:8000/completion",
            json=payload,
            timeout=30
        )
        elapsed = time.time() - start
        
        if resp.status_code == 200:
            result = resp.json()
            print(f"  ✓ Inference completed in {elapsed:.2f}s")
            print(f"    Content: {result.get('content', 'N/A')[:100]}...")
            print(f"    TTFT: {result.get('ttft_ms', 'N/A')}ms")
            print(f"    Speed: {result.get('speed', 'N/A')} tok/s")
            return True
        else:
            print(f"  ✗ Inference failed: {resp.status_code}")
            print(f"    {resp.text}")
            return False
    except Exception as e:
        print(f"  ✗ Inference error: {e}")
        return False

def test_backend_integration():
    """Test Go backend integration"""
    print("\n[TEST] Checking Go backend integration...")
    
    backend_file = WORKSPACE / "pkg" / "worker" / "backends" / "axera_llm_wrapper.go"
    if backend_file.exists():
        print(f"  ✓ Backend wrapper found: {backend_file}")
        size = backend_file.stat().st_size
        print(f"    Size: {size} bytes")
        return True
    else:
        print(f"  ✗ Backend wrapper not found at {backend_file}")
        return False

def main():
    print("=" * 70)
    print("ax-llm Integration Test Suite")
    print("=" * 70)
    
    tests = [
        ("Backend integration", test_backend_integration),
        ("API health check", test_axera_api_health),
        ("Inference test", test_axera_inference),
    ]
    
    results = {}
    for name, test_fn in tests:
        try:
            results[name] = test_fn()
        except Exception as e:
            print(f"  ✗ Test error: {e}")
            results[name] = False
    
    print("\n" + "=" * 70)
    print("Test Summary")
    print("=" * 70)
    
    passed = sum(1 for v in results.values() if v)
    total = len(results)
    
    for name, result in results.items():
        status = "✓ PASS" if result else "✗ FAIL"
        print(f"  [{status}] {name}")
    
    print(f"\nTotal: {passed}/{total} tests passed")
    
    if passed == total:
        print("\n✓ All tests passed! ax-llm integration is ready.")
        return 0
    else:
        print(f"\n✗ {total - passed} test(s) failed. See details above.")
        return 1

if __name__ == "__main__":
    sys.exit(main())
TESTEOF

chmod +x "${TEST_SCRIPT}"
log_success "Test script created: ${TEST_SCRIPT}"

# ============================================================================
# 8. Create startup script
# ============================================================================

log_section "Creating startup script"

START_SCRIPT="${WORKSPACE}/scripts/deploy/start_ax_llm_server.sh"

cat > "${START_SCRIPT}" << 'STARTEOF'
#!/bin/bash
# Start ax-llm API server for Fluxibri

set -euo pipefail

AX_LLM_BIN="${AX_LLM_BIN:-/opt/ax-llm/build/install/bin/main_api}"
MODEL_PATH="${1:-/models/ax_llm/qwen2.5-1.5b.onnx}"
PORT="${2:-8000}"
CONTEXT_SIZE="${3:-2048}"

if [ ! -f "${AX_LLM_BIN}" ]; then
    echo "Error: ax-llm binary not found at ${AX_LLM_BIN}"
    exit 1
fi

if [ ! -f "${MODEL_PATH}" ]; then
    echo "Error: Model not found at ${MODEL_PATH}"
    echo "Download an ONNX model from: https://huggingface.co/models?search=onnx"
    exit 1
fi

echo "Starting ax-llm API server..."
echo "  Binary: ${AX_LLM_BIN}"
echo "  Model: ${MODEL_PATH}"
echo "  Port: ${PORT}"
echo "  Context: ${CONTEXT_SIZE}"

exec "${AX_LLM_BIN}" \
    --model "${MODEL_PATH}" \
    --port "${PORT}" \
    --context "${CONTEXT_SIZE}"
STARTEOF

chmod +x "${START_SCRIPT}"
log_success "Startup script created: ${START_SCRIPT}"

# ============================================================================
# 9. Summary and next steps
# ============================================================================

log_section "Setup Complete!"

log_success "ax-llm is ready for integration with Fluxibri"

cat << EOF | tee -a "${LOG_FILE}"

${GREEN}Next Steps:${NC}

1. Download ONNX Model:
   Download Qwen2.5-1.5B or MiniCPM-1.2B ONNX model from:
   https://huggingface.co/models?search=onnx
   
   Place in: ${AX_LLM_MODELS_DIR}/

2. Start ax-llm API Server:
   ${START_SCRIPT} <model_path> [port] [context_size]
   
   Example:
   ${START_SCRIPT} ${AX_LLM_MODELS_DIR}/qwen2.5-1.5b.onnx 8000 2048

3. Test Integration:
   python3 ${TEST_SCRIPT}

4. Integrate with Fluxibri:
   - Build Go backend: go build -tags llama ./cmd/...
   - Test hybrid routing: make test
   - Deploy: ./fluxibri up

Configuration:
  - .env.local has been updated with ax-llm settings
  - Backend priority: BACKEND_PRIORITY=axera,llamacpp
  - API endpoint: ${AXERA_API_ADDR}

Troubleshooting:
  - Check logs: tail -f ${LOG_FILE}
  - Verify ax-llm build: ls -la ${AX_LLM_BIN}
  - Test API health: curl -X POST http://localhost:8000/health -d '{}'

Performance Expectations:
  - TTFT: 250-400ms (ax-llm example showed 539ms on Qwen2.5-1.5B)
  - Token rate: 8-15 tok/s
  - Power: 2-4W (NPU optimized)

EOF

log_success "Detailed logs: ${LOG_FILE}"
echo ""

# Return success
exit 0
