#!/usr/bin/env bash
set -euo pipefail

# Dev stabilization utility - idempotent, safe for CI or developer laptop
# - mirrors a small set of critical images to internal registry
# - runs multi-arch checks
# - applies DEV overlay
# - runs smoke checks (montage preview + kube-system health)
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

apply_dev_overlay() {
  echo "[stabilize] applying DEV overlay (kustomize)"
  kubectl apply -k deploy/k3s/overlays/dev/ 2>&1 | tee "$OUT/kubectl-apply-dev.txt"
}

run_smoke() {
  echo "[stabilize] run montage preview smoke (3x)"
  BASE=${BASE:-http://127.0.0.1:8080}
  # try port-forward in background (best-effort)
  kubectl -n montage-ai port-forward svc/montage-ai-web 8080:80 >/dev/null 2>&1 & PF_PID=$! || PF_PID=""
  sleep 1
  ./scripts/ci/preview-benchmark.sh BASE="$BASE" RUNS=3 --output "$OUT" || true
  if [[ -n "$PF_PID" ]]; then
    kill "$PF_PID" 2>/dev/null || true
  fi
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
  apply_dev_overlay
  run_smoke
  check_kube_system
  echo "[stabilize] artifacts: $OUT"
}

main "$@"
