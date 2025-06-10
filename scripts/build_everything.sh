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
Environment variables: REGISTRY, TAG
EOF
    exit 0
}

BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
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
    if ! docker ps --format '{{.Names}}' | grep -q '^flux-registry$'; then
        # Start the registry only when the port is free
        REG_PORT=${REGISTRY_PORT:-5000}
        if python3 - <<EOF
import socket, sys
port = int("$REG_PORT")
with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
    sys.exit(s.connect_ex(("127.0.0.1", port)) == 0)
EOF
        then
            echo "Port $REG_PORT is already in use; skipping registry startup." >&2
        else
            docker compose -f docker-compose.registry.yml up -d
        fi
    fi
fi

# Setup or extend builder
BUILDER="$BUILDER" NODES_FILE="$NODES_FILE" bash scripts/setup_buildx_builder.sh || {
    echo "Failed to prepare buildx builder $BUILDER" >&2
    exit 1
}
docker buildx ls >&2

# Build and push images to the registry
REGISTRY=${REGISTRY:-localhost:5000} \
TAG=${TAG:-dev} \
docker buildx bake --builder "$BUILDER" --push

