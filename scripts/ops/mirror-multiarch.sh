#!/usr/bin/env bash
# Mirror (or verify & push) multi-arch images into the internal registry.
# Usage:
#   ./scripts/ops/mirror-multiarch.sh image1 image2 ...
# Examples:
#   ./scripts/ops/mirror-multiarch.sh registry.k8s.io/dns/k8s-dns-node-cache:1.23.1 python:3.11-slim

set -euo pipefail
if [[ ${#@} -eq 0 ]]; then
  echo "Usage: $0 <image> [image...]; will mirror to localhost:5000/<image>" >&2
  exit 1
fi

REGISTRY=${REGISTRY:-localhost:5000}
SKOPEO=${SKOPEO:-$(command -v skopeo || true)}
DOCKER=${DOCKER:-docker}

mirror_with_skopeo() {
  local src="$1" dst="$2"
  echo "mirroring (skopeo) $src -> $dst"
  # try copying the manifest (multi-arch) directly
  if [[ -n "$SKOPEO" ]]; then
    skopeo copy --all "docker://$src" "docker://$dst"
  else
    return 2
  fi
}

mirror_with_docker() {
  local src="$1" dst="$2"
  echo "mirroring (docker buildx fallback) $src -> $dst"
  # best-effort: pull and push for each arch we can build locally
  $DOCKER pull "$src"
  $DOCKER tag "$src" "$dst"
  $DOCKER push "$dst"
}

for img in "$@"; do
  dst="$REGISTRY/$img"
  echo "\n--- MIRROR: $img -> $dst ---"
  if mirror_with_skopeo "$img" "$dst"; then
    echo "mirrored $img -> $dst (skopeo)"
    continue
  fi
  if mirror_with_docker "$img" "$dst"; then
    echo "mirrored $img -> $dst (docker)"
    continue
  fi
  echo "ERROR: failed to mirror $img" >&2
done

echo "\nAll done. Verify with: docker manifest inspect $REGISTRY/<image> or skopeo inspect --raw docker://$REGISTRY/<image>"
