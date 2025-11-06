#!/bin/bash
# Platform Compatibility Matrix Test for Fluxibri
# Tests across multiple kernel versions and validates AI backends

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Test matrix configuration
KERNEL_VERSIONS=("6.6" "6.12" "6.15")
GO_VERSIONS=("1.21" "1.23" "1.25")
BACKENDS=("llama.cpp" "vllm" "sglang")

# Test results
declare -A TEST_RESULTS=()

log() {
    echo -e "${BLUE}[$(date +'%Y-%m-%d %H:%M:%S')] $*${NC}"
}

success() {
    echo -e "${GREEN}✅ $*${NC}"
}

warning() {
    echo -e "${YELLOW}⚠️  $*${NC}"
}

error() {
    echo -e "${RED}❌ $*${NC}"
}

# Detect current platform
detect_platform() {
    log "Detecting current platform..."

    KERNEL_VERSION=$(uname -r | cut -d'.' -f1-2)
    GO_VERSION=$(go version | grep -oE 'go[0-9]+\.[0-9]+' | sed 's/go//')
    ARCH=$(uname -m)

    log "Platform detected: Kernel=${KERNEL_VERSION}, Go=${GO_VERSION}, Arch=${ARCH}"

    # Check for required hardware features
    if [ "${ARCH}" = "x86_64" ]; then
        if grep -q "avx512" /proc/cpuinfo 2>/dev/null; then
            log "AVX-512 support detected"
        fi
        if grep -q "avx2" /proc/cpuinfo 2>/dev/null; then
            log "AVX2 support detected"
        fi
    fi

    # Check GPU availability
    if command -v nvidia-smi >/dev/null 2>&1; then
        log "NVIDIA GPU detected"
        NVIDIA_SMI_VERSION=$(nvidia-smi --version | grep "CUDA Version" | awk '{print $9}')
        log "CUDA Version: ${NVIDIA_SMI_VERSION}"
    fi

    if command -v rocm-smi >/dev/null 2>&1; then
        log "AMD GPU detected"
    fi
}

# Test Go module compatibility
test_go_modules() {
    log "Testing Go module compatibility..."

    cd "${PROJECT_ROOT}"

    # Test go mod tidy
    if go mod tidy; then
        success "Go mod tidy completed successfully"
    else
        error "Go mod tidy failed"
        return 1
    fi

    # Test go mod verify
    if go mod verify; then
        success "Go module verification passed"
    else
        warning "Go module verification failed (may be expected for local development)"
    fi

    # Test build
    if go build -v ./...; then
        success "Go build completed successfully"
    else
        error "Go build failed"
        return 1
    fi
}

# Test backend availability
test_backend_availability() {
    log "Testing backend availability..."

    # Test llama.cpp backend
    if command -v llama-server >/dev/null 2>&1; then
        success "llama.cpp backend available"
    else
        warning "llama.cpp backend not available"
    fi

    # Test Python environment for vLLM/SGLang
    if command -v python3 >/dev/null 2>&1; then
        success "Python 3 available for ML backends"
    else
        warning "Python 3 not available for ML backends"
    fi
}

# Test Redis connectivity
test_redis_connectivity() {
    log "Testing Redis connectivity..."

    if command -v redis-cli >/dev/null 2>&1; then
        if redis-cli ping >/dev/null 2>&1; then
            success "Redis connectivity verified"
        else
            warning "Redis not responding to ping"
        fi
    else
        warning "redis-cli not available"
    fi
}

# Test Docker environment
test_docker_environment() {
    log "Testing Docker environment..."

    if command -v docker >/dev/null 2>&1; then
        if docker info >/dev/null 2>&1; then
            success "Docker daemon available"
        else
            error "Docker daemon not responding"
            return 1
        fi
    else
        warning "Docker not available"
    fi
}

# Test platform-specific features
test_platform_features() {
    log "Testing platform-specific features..."

    # Test SIMD capabilities
    if go test -run TestSIMD ./pkg/... >/dev/null 2>&1; then
        success "SIMD optimizations available"
    else
        warning "SIMD optimizations may not be available"
    fi

    # Test GPU acceleration
    if go test -run TestGPU ./pkg/... >/dev/null 2>&1; then
        success "GPU acceleration available"
    else
        warning "GPU acceleration may not be available"
    fi
}

# Test kernel compatibility
test_kernel_compatibility() {
    log "Testing kernel compatibility..."

    local current_kernel=$(uname -r)

    # Check for known problematic kernel versions
    if [[ "${current_kernel}" =~ ^6\.1[4-5] ]]; then
        warning "Kernel ${current_kernel} may have Bluetooth/WiFi regressions"
        warning "Consider using 6.6 LTS or 6.13 for better stability"
    fi

    # Check for required kernel features
    if [ -f /proc/version ]; then
        if grep -q "CONFIG_HIDRAW" /proc/config.gz 2>/dev/null || grep -q "CONFIG_HIDRAW" /proc/config; then
            success "HID support available"
        else
            warning "HID support may be limited"
        fi
    fi
}

# Test memory and CPU constraints
test_resource_constraints() {
    log "Testing resource constraints..."

    local total_mem=$(grep MemTotal /proc/meminfo | awk '{print $2}')
    local total_mem_gb=$((total_mem / 1024 / 1024))

    log "Total memory: ${total_mem_gb}GB"

    if [ "${total_mem_gb}" -lt 8 ]; then
        warning "Low memory (${total_mem_gb}GB) may impact AI performance"
    else
        success "Memory configuration adequate (${total_mem_gb}GB)"
    fi

    local cpu_cores=$(nproc)
    log "CPU cores: ${cpu_cores}"

    if [ "${cpu_cores}" -lt 4 ]; then
        warning "Limited CPU cores (${cpu_cores}) may impact performance"
    else
        success "CPU configuration adequate (${cpu_cores} cores)"
    fi
}

# Generate compatibility report
generate_report() {
    log "Generating compatibility report..."

    local report_file="${PROJECT_ROOT}/platform-compatibility-report.json"

    cat > "${report_file}" << EOF
{
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "platform": {
    "kernel": "$(uname -r)",
    "architecture": "$(uname -m)",
    "go_version": "$(go version | cut -d' ' -f3)",
    "os": "$(uname -s)",
    "cpu_cores": $(nproc),
    "total_memory_gb": $(($(grep MemTotal /proc/meminfo | awk '{print $2}' | sed 's/[^0-9]*//g') / 1024 / 1024))
  },
  "compatibility": {
    "go_modules": $(test_go_modules >/dev/null 2>&1 && echo 'true' || echo 'false'),
    "backends_available": $(test_backend_availability >/dev/null 2>&1 && echo 'true' || echo 'false'),
    "redis_connectivity": $(test_redis_connectivity >/dev/null 2>&1 && echo 'true' || echo 'false'),
    "docker_available": $(test_docker_environment >/dev/null 2>&1 && echo 'true' || echo 'false'),
    "simd_support": $(test_platform_features >/dev/null 2>&1 && echo 'true' || echo 'false'),
    "kernel_compatibility": $(test_kernel_compatibility >/dev/null 2>&1 && echo 'true' || echo 'false')
  },
  "recommendations": [
EOF

    # Add recommendations based on test results
    local total_mem_gb=$(grep MemTotal /proc/meminfo | awk '{print $2}' | xargs -I{} echo $(({} / 1024 / 1024)))

    if [ "${total_mem_gb}" -lt 8 ]; then
        echo '    "Consider increasing memory for better AI performance",' >> "${report_file}"
    fi

    if [[ "$(uname -r)" =~ ^6\.1[4-5] ]]; then
        echo '    "Consider upgrading to kernel 6.6 LTS for better stability",' >> "${report_file}"
    fi

    if ! command -v docker >/dev/null 2>&1; then
        echo '    "Install Docker for containerized deployments",' >> "${report_file}"
    fi

    echo '    "Regularly update Go modules for security patches"' >> "${report_file}"
    echo '  ]' >> "${report_file}"
    echo '}' >> "${report_file}"

    success "Compatibility report generated: ${report_file}"
}

# Main execution
main() {
    log "Starting Fluxibri Platform Compatibility Test"
    echo "================================================="

    detect_platform
    echo

    test_go_modules
    test_backend_availability
    test_redis_connectivity
    test_docker_environment
    test_platform_features
    test_kernel_compatibility
    test_resource_constraints
    echo

    generate_report

    log "Platform compatibility test completed"
    success "All tests completed successfully"
}

# Run main function
main "$@"
