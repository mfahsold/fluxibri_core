#!/usr/bin/env bash
# Setup a multi-node Buildx builder for Fluxibri.
# Buildx >= 0.11 is recommended as bake targets rely on it.
# A local or remote registry must be reachable for `--push`.
# Each node has to expose the Docker API via TCP (port 2375 or TLS).
set -euo pipefail

BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}

command -v docker >/dev/null 2>&1 || {
    echo "docker is required" >&2
    exit 1
}

if ! docker buildx version >/dev/null 2>&1; then
    echo "docker buildx is required" >&2
    exit 1
fi

if docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
    echo "Removing existing builder $BUILDER to ensure clean state." >&2
    docker buildx rm "$BUILDER" >/dev/null 2>&1 || \
        echo "Warning: could not remove builder $BUILDER" >&2
fi
docker buildx create --name "$BUILDER" --use

if [ ! -f "$NODES_FILE" ]; then
    echo "Nodes file $NODES_FILE not found" >&2
    exit 1
fi


while read -r ip; do
    [ -z "$ip" ] && continue
    if docker --host "tcp://$ip:2375" version >/dev/null 2>&1; then
        docker buildx create --append --name "$BUILDER" "tcp://$ip:2375"
        echo "Added node $ip" >&2
    else
        echo "Node $ip unreachable via Docker API" >&2
    fi
done < <(awk '/ip:/{print $2}' "$NODES_FILE")

if ! docker buildx inspect "$BUILDER" --bootstrap; then
    echo "Builder $BUILDER could not be bootstrapped. Check node connectivity." >&2
    exit 1
fi

docker buildx inspect "$BUILDER"
