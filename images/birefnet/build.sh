#!/bin/bash
# Build BiRefNet background removal image
# Usage: ./build.sh [rocm|cpu|all]
#
# Registry is auto-detected or set via REGISTRY env var
# For standalone use: REGISTRY=192.168.1.16:30500 ./build.sh cpu

set -e
cd "$(dirname "$0")"

# Auto-detect registry if not set
if [[ -z "${REGISTRY:-}" ]]; then
    # Try common NodePort endpoints
    for node in 192.168.1.16 192.168.1.240 192.168.1.157 192.168.1.237; do
        if curl -s --max-time 2 "http://${node}:30500/v2/_catalog" >/dev/null 2>&1; then
            REGISTRY="${node}:30500"
            break
        fi
    done
fi

REGISTRY="${REGISTRY:?Registry not set and auto-detect failed. Set REGISTRY=<ip>:30500}"
IMAGE_NAME="birefnet"
BUILDER="${BUILDER:-insecure-multiarch}"

echo "Registry: ${REGISTRY}"

# Ensure builder exists and is selected
ensure_builder() {
    if ! docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
        echo "Creating buildx builder: $BUILDER"
        docker buildx create --name "$BUILDER" --driver docker-container --driver-opt "network=host" --use >/dev/null
        docker buildx inspect "$BUILDER" --bootstrap >/dev/null
    fi
    docker buildx use "$BUILDER" >/dev/null
}

build_rocm() {
    echo "=== Building BiRefNet ROCm (AMD GPU) ==="
    echo "NOTE: ROCm requires amd64 build host. Skipping if on ARM."
    if [[ "$(uname -m)" != "x86_64" ]]; then
        echo "SKIP: Cannot build ROCm image on $(uname -m) host"
        return 1
    fi
    ensure_builder
    docker buildx build --platform linux/amd64 \
        -t ${REGISTRY}/${IMAGE_NAME}:rocm \
        -f Dockerfile --push .
    echo "✓ Pushed ${REGISTRY}/${IMAGE_NAME}:rocm"
}

build_cpu() {
    echo "=== Building BiRefNet CPU (multi-arch) ==="
    ensure_builder
    docker buildx build --platform linux/amd64,linux/arm64 \
        -t ${REGISTRY}/${IMAGE_NAME}:cpu \
        -f Dockerfile.cpu --push .
    echo "✓ Pushed ${REGISTRY}/${IMAGE_NAME}:cpu"
}

case "${1:-rocm}" in
    rocm)  build_rocm ;;
    cpu)   build_cpu ;;
    all)   build_rocm; build_cpu ;;
    *)     echo "Usage: $0 [rocm|cpu|all]"; exit 1 ;;
esac
