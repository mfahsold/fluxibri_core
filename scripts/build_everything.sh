#!/usr/bin/env bash
# Start local registry and build all images with Buildx.
# The script expects each node to expose Docker over TCP.
set -euo pipefail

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
# Setup or extend builder
BUILDER="$BUILDER" NODES_FILE="$NODES_FILE" bash scripts/setup_buildx_builder.sh

# Check for cross-compiler when building arm64 binaries
platforms="${KO_DEFAULTPLATFORMS:-linux/arm64,linux/amd64}"
if echo "$platforms" | grep -q "arm64" && ! command -v aarch64-linux-gnu-gcc >/dev/null 2>&1; then
    echo "aarch64-linux-gnu-gcc missing; installing gcc-aarch64-linux-gnu is required for arm64" >&2
    echo "Falling back to amd64 only. Set KO_DEFAULTPLATFORMS=linux/arm64,linux/amd64 after installing." >&2
    platforms="linux/amd64"
fi


# Reset coverage report generated during tests so `ko` does not treat the
# repository as having uncommitted changes when building images.

git restore coverage.xml || true
# Build Go binaries with ko
KO_DOCKER_REPO=${KO_DOCKER_REPO:-${REGISTRY_HOST}:${REGISTRY_PORT}/llm} \
KOCACHE=${KOCACHE:-$HOME/.cache/ko} \
KO_DEFAULTPLATFORMS="$platforms" \
ko build ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager

# Build and push images to the registry
REGISTRY=${REGISTRY:-${REGISTRY_HOST}:${REGISTRY_PORT}} \
TAG=${TAG:-dev} \
docker buildx bake --builder "$BUILDER" --push

