#!/usr/bin/env bash
set -euo pipefail

# Dev stabilization utility - idempotent, safe for CI or developer laptop
# - mirrors a small set of critical images to internal registry
# - runs multi-arch checks
# - writes artifacts to ./artifacts/dev-stabilize-<ts>/

ROOT=$(git rev-parse --show-toplevel)
OUT=${OUT:-$ROOT/artifacts/dev-stabilize-$(date -u +%Y%m%dT%H%M%SZ)}
mkdir -p "$OUT"
cd "$ROOT"

IMAGES=(
  registry.k8s.io/dns/k8s-dns-node-cache:1.23.1
  python:3.11-slim
  rancher/klipper-lb:v0.4.13
)

echo "[stabilize] out=$OUT"

mirror_image() {
  img="$1"
  echo "[stabilize] mirror: $img"
  bash ./scripts/ops/mirror-multiarch.sh "$img" || true
}

check_images() {
  echo "[stabilize] running multi-arch check"
  while read -r img; do
    ./scripts/ops/check-image-multiarch.sh "$img" || true
  done < <(printf "%s\n" "${IMAGES[@]}" ) 2>&1 | tee "$OUT/multiarch-check.txt"
}

check_kube_system() {
  echo "[stabilize] kube-system health (node-local-dns, svclb)" | tee -a "$OUT/kube-system.txt"
  kubectl -n kube-system get pods -o wide | egrep "node-local-dns|svclb|dnsmasq|kubelet" | tee -a "$OUT/kube-system.txt" || true
}

main() {
  for i in "${IMAGES[@]}"; do
    mirror_image "$i"
  done
  check_images
  check_kube_system
  echo "[stabilize] artifacts: $OUT"
}

main "$@"
