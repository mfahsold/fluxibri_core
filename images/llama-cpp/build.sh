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
#   ./build.sh all              # Build all targets
#   ./build.sh dev              # Local development build
#
# Environment Variables:
#   REGISTRY            - Container registry (default: 10.43.173.243:5000)
#   LLAMA_CPP_VERSION   - llama.cpp version tag (default: b5223)
#   ROCM_VERSION        - ROCm version (default: 6.0)
#   CUDA_VERSION        - CUDA version for Jetson (default: 12.2.0)
# =============================================================================

set -euo pipefail

# Configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TARGET="${1:-cpu}"
BUILDER_NAME="fluxibri"

# Export variables for bake
export REGISTRY="${REGISTRY:-10.43.173.243:5000}"
export LLAMA_CPP_VERSION="${LLAMA_CPP_VERSION:-b5223}"
export ROCM_VERSION="${ROCM_VERSION:-6.0}"
export CUDA_VERSION="${CUDA_VERSION:-12.2.0}"

echo "============================================="
echo "llama.cpp Build Configuration"
echo "============================================="
echo "Target:           ${TARGET}"
echo "Registry:         ${REGISTRY}"
echo "llama.cpp:        ${LLAMA_CPP_VERSION}"
echo "ROCm Version:     ${ROCM_VERSION}"
echo "CUDA Version:     ${CUDA_VERSION}"
echo "============================================="

# Ensure buildx builder exists with multi-platform support
if ! docker buildx inspect "${BUILDER_NAME}" &>/dev/null; then
    echo "Creating buildx builder ${BUILDER_NAME}..."
    docker buildx create \
        --name "${BUILDER_NAME}" \
        --driver docker-container \
        --bootstrap \
        --use
else
    docker buildx use "${BUILDER_NAME}"
fi

# Change to script directory for relative Dockerfile paths
cd "${SCRIPT_DIR}"

# Build using bake
echo ""
echo "Starting build for target: ${TARGET}"
echo ""

if [[ "${TARGET}" == "dev" ]]; then
    # Development build - no push, local only
    docker buildx bake \
        -f build.hcl \
        --set "*.output=type=docker" \
        "${TARGET}"
else
    # Production build - push to registry
    docker buildx bake \
        -f build.hcl \
        --push \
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
        ;;
    dev)
        echo "Local image: llama-cpp:dev"
        ;;
esac
