#!/bin/bash
# =============================================================================
# llama.cpp Multi-Arch Build Script using Docker Buildx Bake
# =============================================================================
# Builds llama.cpp images for CPU, ROCm (AMD), and CUDA (Jetson)
#
# Usage:
#   ./build.sh                  # Build CPU target (default)
#   ./build.sh cpu              # Build CPU (amd64 + arm64)
#   ./build.sh rocm             # Build ROCm (amd64 only)
#   ./build.sh cuda-jetson      # Build CUDA for Jetson (arm64 only)
#   ./build.sh gpu              # Build all GPU targets
#   ./build.sh rpc              # Build RPC-enabled (amd64 + arm64)
#   ./build.sh rpc-rocm         # Build RPC + ROCm (amd64 only)
#   ./build.sh rpc-all          # Build all RPC targets
#   ./build.sh all              # Build all targets
#   ./build.sh dev              # Local development build
#   ./build.sh dev-rpc          # Local RPC development build
#
# Environment Variables:
#   REGISTRY            - Container registry (default: registry.registry.svc.cluster.local:5000)
#   LLAMA_CPP_VERSION   - llama.cpp version tag (default: b7991)
#   ROCM_VERSION        - ROCm version (default: 6.0)
#   CUDA_VERSION        - CUDA version for Jetson (default: 12.2.0)
# =============================================================================

set -euo pipefail

# Configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TARGET="${1:-cpu}"
BUILDER_NAME="fluxibri"

# Export variables for bake
export REGISTRY="${REGISTRY:-registry.registry.svc.cluster.local:5000}"
export LLAMA_CPP_VERSION="${LLAMA_CPP_VERSION:-b7991}"
export ROCM_VERSION="${ROCM_VERSION:-6.1}"
export CUDA_VERSION="${CUDA_VERSION:-12.2.12}"

echo "============================================="
echo "llama.cpp Build Configuration"
echo "============================================="
echo "Target:           ${TARGET}"
echo "Registry:         ${REGISTRY}"
echo "llama.cpp:        ${LLAMA_CPP_VERSION}"
echo "ROCm Version:     ${ROCM_VERSION}"
echo "CUDA Version:     ${CUDA_VERSION}"
echo "============================================="

# Ensure buildx builder exists with multi-platform support and insecure registry config
CONFIG_FILE="${SCRIPT_DIR}/buildkitd.toml"

if ! docker buildx inspect "${BUILDER_NAME}" &>/dev/null; then
    echo "Creating buildx builder ${BUILDER_NAME}..."

    # Create local builder (multi-platform if remote worker is skipped)
    LOCAL_PLATFORMS="linux/arm64"
    if [[ -n "${SKIP_REMOTE_BUILDER:-}" ]]; then
        LOCAL_PLATFORMS="linux/amd64,linux/arm64"
    fi
    docker buildx create \
        --name "${BUILDER_NAME}" \
        --driver docker-container \
        --driver-opt network=host \
        --config "${CONFIG_FILE}" \
        --platform "${LOCAL_PLATFORMS}" \
        --bootstrap

    # Append AMD64 node (remote worker)
    if [[ -z "${SKIP_REMOTE_BUILDER:-}" ]] && docker context inspect worker-amd64 &>/dev/null; then
        echo "Adding AMD64 worker node..."
        DOCKER_CONTEXT=worker-amd64 docker buildx create \
            --name "${BUILDER_NAME}" \
            --append \
            --driver docker-container \
            --driver-opt network=host \
            --config "${CONFIG_FILE}" \
            --platform linux/amd64
    fi
fi

docker buildx use "${BUILDER_NAME}"

# Change to script directory for relative Dockerfile paths
cd "${SCRIPT_DIR}"

# Build using bake
echo ""
echo "Starting build for target: ${TARGET}"
echo ""

if [[ "${TARGET}" == "dev" || "${TARGET}" == "dev-rpc" ]]; then
    # Development build - no push, local only
    docker buildx bake \
        -f build.hcl \
        --set "*.output=type=docker" \
        "${TARGET}"
else
    # Production build - push to registry
    BAKE_OUTPUT_OPTS=()
    if [[ "${REGISTRY}" == *":30500" || "${REGISTRY}" == *".svc.cluster.local:5000" ]]; then
        BAKE_OUTPUT_OPTS+=("--set" "*.output=type=registry,registry.insecure=true")
    fi
    docker buildx bake \
        -f build.hcl \
        --push \
        "${BAKE_OUTPUT_OPTS[@]}" \
        "${TARGET}"
fi

echo ""
echo "============================================="
echo "Build complete!"
echo "============================================="

# Print built image tags
case "${TARGET}" in
    cpu|default)
        echo "Images:"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-cpu"
        echo "  ${REGISTRY}/llama-cpp:latest"
        ;;
    rocm)
        echo "Images:"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rocm"
        echo "  ${REGISTRY}/llama-cpp:rocm"
        ;;
    cuda-jetson)
        echo "Images:"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-cuda-jetson"
        echo "  ${REGISTRY}/llama-cpp:cuda-jetson"
        ;;
    rpc)
        echo "Images:"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc"
        echo "  ${REGISTRY}/llama-cpp:rpc"
        ;;
    rpc-rocm)
        echo "Images:"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc-rocm"
        echo "  ${REGISTRY}/llama-cpp:rpc-rocm"
        ;;
    rpc-all)
        echo "Images:"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc"
        echo "  ${REGISTRY}/llama-cpp:rpc"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc-rocm"
        echo "  ${REGISTRY}/llama-cpp:rpc-rocm"
        ;;
    gpu)
        echo "Images:"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rocm"
        echo "  ${REGISTRY}/llama-cpp:rocm"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-cuda-jetson"
        echo "  ${REGISTRY}/llama-cpp:cuda-jetson"
        ;;
    all)
        echo "Images:"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-cpu"
        echo "  ${REGISTRY}/llama-cpp:latest"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rocm"
        echo "  ${REGISTRY}/llama-cpp:rocm"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-cuda-jetson"
        echo "  ${REGISTRY}/llama-cpp:cuda-jetson"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc"
        echo "  ${REGISTRY}/llama-cpp:rpc"
        echo "  ${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc-rocm"
        echo "  ${REGISTRY}/llama-cpp:rpc-rocm"
        ;;
    dev)
        echo "Local image: llama-cpp:dev"
        ;;
    dev-rpc)
        echo "Local image: llama-cpp:dev-rpc"
        ;;
esac
