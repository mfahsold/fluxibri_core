#!/usr/bin/env bash
# Setup a multi-node Buildx builder for Fluxibri.
# Buildx >= 0.11 is recommended as bake targets rely on it.
# A local or remote registry must be reachable for `--push`.
# Each node has to expose the Docker API via TCP (port 2375 or TLS).
set -euo pipefail

BUILDER=llmbuilder

if ! docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
    docker buildx create --name "$BUILDER" --use
fi

for ip in $(awk '/ip:/{print $2}' infra/nodes.yaml); do
    docker buildx create --append --name "$BUILDER" "tcp://$ip:2375"
done

docker buildx inspect "$BUILDER" --bootstrap
