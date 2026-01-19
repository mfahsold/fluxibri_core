#!/bin/bash
# Build BiRefNet background removal image
# Usage: ./build.sh [rocm|cpu|all]

set -e
cd "$(dirname "$0")"

REGISTRY="${REGISTRY:-registry.container-registry.svc.cluster.local:5000}"
IMAGE_NAME="birefnet"

build_rocm() {
    echo "=== Building BiRefNet ROCm (AMD GPU) ==="
    docker build -t ${REGISTRY}/${IMAGE_NAME}:rocm -f Dockerfile .
    docker push ${REGISTRY}/${IMAGE_NAME}:rocm
    echo "✓ Pushed ${REGISTRY}/${IMAGE_NAME}:rocm"
}

build_cpu() {
    echo "=== Building BiRefNet CPU (multi-arch) ==="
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
