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

if [ "$START_REGISTRY" -eq 1 ]; then
    if docker container inspect -f '{{.State.Running}}' flux-registry 2>/dev/null | grep -q true; then
        echo "Registry already running – reusing container"
        START_REGISTRY=0
    else
        if command -v nc >/dev/null 2>&1; then
            if nc -z "$REGISTRY_HOST" "$REGISTRY_PORT"; then
                echo "Registry port $REGISTRY_PORT already in use – skipping start"
                START_REGISTRY=0
            fi
        elif command -v lsof >/dev/null 2>&1 && \
             lsof -iTCP:"$REGISTRY_PORT" -sTCP:LISTEN >/dev/null; then
            echo "Registry port $REGISTRY_PORT already in use – skipping start"
            START_REGISTRY=0
        fi
    fi

    if [ "$START_REGISTRY" -eq 1 ]; then
        if docker container inspect flux-registry >/dev/null 2>&1; then
            docker start flux-registry
        else
            docker compose -f docker-compose.registry.yml up -d
        fi
    fi
fi

# Setup or extend builder
BUILDER="$BUILDER" NODES_FILE="$NODES_FILE" bash scripts/setup_buildx_builder.sh

# Build Go binaries with ko
KO_DOCKER_REPO=${KO_DOCKER_REPO:-${REGISTRY_HOST}:${REGISTRY_PORT}} \
KOCACHE=${KOCACHE:-$HOME/.cache/ko} \
ko build ./cmd/...

# Build and push images to the registry
REGISTRY=${REGISTRY:-${REGISTRY_HOST}:${REGISTRY_PORT}} \
TAG=${TAG:-dev} \
docker buildx bake --builder "$BUILDER" --push

