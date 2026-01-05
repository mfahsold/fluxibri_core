#!/usr/bin/env bash
# build_preflight.sh - lightweight validation for build manifests and builder/registry readiness
set -euo pipefail

MANIFEST="${MANIFEST:-}"
REGISTRY="${REGISTRY:-192.168.1.12:5000}"
BUILDER="${BUILDER:-distributed-builder}"
DOCKERFILE_OVERRIDE="${DOCKERFILE:-}"

usage() {
  cat >&2 <<'USAGE'
Usage: scripts/checks/build_preflight.sh [--manifest path]
Checks: manifest keys, Dockerfile existence, registry reachability, buildx builder health.
Env overrides: REGISTRY, BUILDER, DOCKERFILE.
USAGE
  exit 1
}

load_manifest() {
  local mf="$1"
  [[ -f "$mf" ]] || { echo "[ERROR] Manifest not found: $mf" >&2; return 1; }
  local line key val
  while IFS=: read -r key val; do
    key="${key// /}"
    val="${val# }"
    case "$key" in
      registry) [[ "$REGISTRY" = "192.168.1.12:5000" ]] && REGISTRY="$val" ;;
      builder)  [[ "$BUILDER" = "distributed-builder" ]] && BUILDER="$val" ;;
      dockerfile) [[ -z "$DOCKERFILE_OVERRIDE" && -z "$DOCKERFILE" ]] && DOCKERFILE_OVERRIDE="$val" ;;
    esac
  done < <(grep -v '^#' "$mf" | grep -E '.+:')
}

# args
while [[ $# -gt 0 ]]; do
  case "$1" in
    --manifest) MANIFEST="$2"; shift 2;;
    --manifest=*) MANIFEST="${1#*=}"; shift;;
    --help|-h) usage;;
    *) echo "[WARN] Unknown arg: $1" >&2; shift;;
  esac
done

[[ -n "$MANIFEST" ]] && load_manifest "$MANIFEST"
DOCKERFILE_PATH="${DOCKERFILE_OVERRIDE:-${DOCKERFILE:-Dockerfile}}"

# Basic prerequisites
command -v docker >/dev/null 2>&1 || { echo "[ERROR] docker not found" >&2; exit 1; }
command -v curl >/dev/null 2>&1 || { echo "[ERROR] curl not found" >&2; exit 1; }

# Manifest sanity (if provided)
if [[ -n "$MANIFEST" ]]; then
  for key in service registry dockerfile platforms; do
    if ! grep -q "^$key:" "$MANIFEST"; then
      echo "[ERROR] Manifest missing key: $key" >&2
      exit 1
    fi
  done
  echo "[OK] Manifest present and has required keys: service, registry, dockerfile, platforms"
fi

# Dockerfile check
if [[ ! -f "$DOCKERFILE_PATH" ]]; then
  echo "[ERROR] Dockerfile not found: $DOCKERFILE_PATH" >&2
  exit 1
fi
echo "[OK] Dockerfile found: $DOCKERFILE_PATH"

# Registry reachability
if curl -fsS --max-time 5 "http://${REGISTRY}/v2/_catalog" >/dev/null 2>&1; then
  echo "[OK] Registry reachable: ${REGISTRY}"
else
  echo "[WARN] Registry not reachable: ${REGISTRY} (check network or registry service)" >&2
fi

# Builder health
if docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
  echo "[OK] Buildx builder exists: ${BUILDER}"
else
  echo "[ERROR] Buildx builder not found: ${BUILDER}" >&2
  echo "      Run scripts/setup-distributed-buildkit.sh" >&2
  exit 1
fi

# Report platforms
if PLAT_LINE=$(docker buildx inspect "$BUILDER" 2>/dev/null | grep -i Platforms | head -1); then
  echo "[INFO] ${PLAT_LINE}"
fi

echo "[INFO] Preflight complete"
