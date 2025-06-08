#!/usr/bin/env bash
# Setup a multi-node Buildx builder for Fluxibri.
# Requires a running registry and TCP access to all nodes.
# Each node must expose the Docker API on port 2375 (plain or TLS).
set -euo pipefail

BUILDER=llmbuilder

if ! docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
    docker buildx create --name "$BUILDER" --use
fi

for ip in $(awk '/ip:/{print $2}' infra/nodes.yaml); do
    docker buildx create --append --name "$BUILDER" "tcp://$ip:2375"
done

docker buildx inspect "$BUILDER" --bootstrap
