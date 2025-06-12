#!/usr/bin/env bash
# Start local registry and build all images with Buildx.
# The script expects each node to expose Docker over TCP.
set -euo pipefail
# Print failing command and line number for easier debugging
trap 'echo "Build failed at line $LINENO: $BASH_COMMAND" >&2' ERR

echo "Starting build_everything.sh"

usage() {
    cat <<EOF
Usage: $0 [-b BUILDER] [-n NODES_FILE] [-r]
  -b BUILDER     builder name (default llmbuilder)
  -n NODES_FILE  YAML file with nodes (default infra/nodes.yaml)
  -r             do not start local registry
Environment variables: REGISTRY, REGISTRY_HOST, REGISTRY_PORT, TAG, KO_DOCKER_REPO
EOF
    exit 0
}

BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
START_REGISTRY=1

while getopts ":hb:n:r" opt; do
    case $opt in
        h) usage ;;
        b) BUILDER=$OPTARG ;;
        n) NODES_FILE=$OPTARG ;;
        r) START_REGISTRY=0 ;;
        *) usage ;;
    esac
done

command -v docker >/dev/null 2>&1 || {
    echo "docker is required" >&2
    exit 1
}

if ! docker buildx version >/dev/null 2>&1; then
    echo "docker buildx is required" >&2
    exit 1
fi

command -v docker compose >/dev/null 2>&1 || {
    echo "docker compose plugin is required" >&2
    exit 1
}

command -v ss >/dev/null 2>&1 || {
    echo "ss command not found. Install iproute2." >&2
    exit 1
}

command -v sudo >/dev/null 2>&1 || {
    echo "sudo is required for Docker cleanup" >&2
    exit 1
}

port_in_use() {
    if command -v nc >/dev/null 2>&1; then
        nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" >/dev/null 2>&1 && return 0
    elif command -v lsof >/dev/null 2>&1; then
        lsof -iTCP:"$REGISTRY_PORT" -sTCP:LISTEN >/dev/null 2>&1 && return 0
    else
        (echo >/dev/tcp/$REGISTRY_HOST/$REGISTRY_PORT) >/dev/null 2>&1 && return 0
    fi
    return 1
}

cleanup_registry() {
    local dir="$(cd "$(dirname "$0")" && pwd)"
    bash "$dir/cleanup_registry.sh" "$REGISTRY_PORT"
    bash "$dir/wait_for_docker.sh" 30
}

find_free_port() {
    while port_in_use; do
        REGISTRY_PORT=$((REGISTRY_PORT + 1))
    done
}

if [ "$START_REGISTRY" -eq 1 ]; then
    if docker container inspect -f '{{.State.Running}}' flux-registry 2>/dev/null | grep -q true; then
        echo "Registry already running – reusing container"
        START_REGISTRY=0
    elif port_in_use; then
        echo "Registry port $REGISTRY_PORT busy, cleaning up"
        cleanup_registry
        if port_in_use; then
            echo "Port still busy after cleanup – selecting next free port"
            find_free_port
            echo "Using REGISTRY_PORT=$REGISTRY_PORT"
        fi
    fi

    if [ "$START_REGISTRY" -eq 1 ]; then
        if docker container inspect flux-registry >/dev/null 2>&1; then
            if ! docker start flux-registry; then
                echo "Failed to start existing registry container" >&2
                exit 1
            fi
        else
            if ! REGISTRY_PORT="$REGISTRY_PORT" docker compose -f docker-compose.registry.yml up -d; then
                echo "Could not start registry container even after cleanup." >&2
                exit 1
            fi
        fi
    fi
fi

# Setup or extend builder
echo "Setting up Buildx builder..."
BUILDER="$BUILDER" NODES_FILE="$NODES_FILE" bash scripts/setup_buildx_builder.sh

# Build Go binaries with ko per target platform
echo "Checking for cross-compiler..."
platforms="${KO_DEFAULTPLATFORMS:-linux/arm64,linux/amd64}"
amd64=""
arm64=""
for p in ${platforms//,/ } ; do
    case "$p" in
        linux/amd64) amd64=1 ;;
        linux/arm64) arm64=1 ;;
    esac
done

git restore coverage.xml || true
if [ ! -f third_party/go-llama.cpp/go.mod ]; then
    echo "Preparing llama.cpp submodule..."
    bash scripts/setup_llama_cpp.sh
fi
KO_DOCKER_REPO=${KO_DOCKER_REPO:-${REGISTRY_HOST}:${REGISTRY_PORT}/llm}
KOCACHE=${KOCACHE:-$HOME/.cache/ko}

if [ -n "$amd64" ]; then
    echo "Building amd64 binaries with ko..."
    KO_DEFAULTPLATFORMS=linux/amd64 \
    ko build ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
      ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
fi

if [ -n "$arm64" ]; then
    if command -v aarch64-linux-gnu-gcc >/dev/null 2>&1; then
        echo "Building arm64 binaries with ko..."
        echo "Using cross compiler $(aarch64-linux-gnu-gcc -dumpmachine) $(aarch64-linux-gnu-gcc -dumpversion)"
        CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ \
        KO_DEFAULTPLATFORMS=linux/arm64 \
        ko build ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
          ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
    else
        echo "aarch64-linux-gnu-gcc missing; install gcc-aarch64-linux-gnu to build arm64" >&2
        echo "Skipping arm64 build" >&2
    fi
fi

# Build and push images to the registry
echo "Building Docker images and pushing to registry..."
REGISTRY=${REGISTRY:-${REGISTRY_HOST}:${REGISTRY_PORT}} \
TAG=${TAG:-dev} \
docker buildx bake --builder "$BUILDER" --push

