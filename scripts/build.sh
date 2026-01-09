#!/usr/bin/env bash
# build.sh - Unified multi-arch build wrapper using insecure-multiarch builder
set -euo pipefail

REGISTRY="${REGISTRY:-192.168.1.12:5000}"
IMAGE_NAME=""
VERSION="${VERSION:-latest}"
PLATFORMS="${PLATFORMS:-linux/amd64,linux/arm64}"
DOCKERFILE="${DOCKERFILE:-Dockerfile}"
BUILDER="${BUILDER:-insecure-multiarch}"
BUILD_ARGS_STR="${BUILD_ARGS:-}"
MANIFEST=""
PROVENANCE="${PROVENANCE:-}"  # set to 1 to enable
SBOM="${SBOM:-}"               # set to 1 to enable

usage() {
  cat >&2 <<'USAGE'
Usage: scripts/build.sh <image-name> [options]
Options (env or inline):
  REGISTRY=192.168.1.12:5000   Target registry
  VERSION=<tag>                Image tag (default: latest)
  PLATFORMS=linux/amd64,...    Platform list (default: amd64,arm64)
  DOCKERFILE=path              Dockerfile path (default: Dockerfile)
  BUILDER=insecure-multiarch  Buildx builder (default)
  BUILD_ARGS="--build-arg FOO=bar"  Extra build args
  MANIFEST=path.yaml           Optional service manifest to preload values
  PROVENANCE=1 SBOM=1          Enable provenance/SBOM (if supported)
USAGE
  exit 1
}

load_manifest() {
  local mf="$1"
  [[ -f "$mf" ]] || return 1
  while IFS=: read -r key val; do
    key="${key// /}"
    val="${val# }"
    case "$key" in
      service)    [[ -z "$IMAGE_NAME" ]] && IMAGE_NAME="$val" ;;
      registry)   [[ -z "$REGISTRY" || "$REGISTRY" = "192.168.1.12:5000" ]] && REGISTRY="$val" ;;
      dockerfile) [[ "$DOCKERFILE" = "Dockerfile" ]] && DOCKERFILE="$val" ;;
      platforms)  [[ "$PLATFORMS" = "linux/amd64,linux/arm64" ]] && PLATFORMS="$val" ;;
      builder)    [[ "$BUILDER" = "insecure-multiarch" ]] && BUILDER="$val" ;;
      imageTag)   [[ "$VERSION" = "latest" ]] && VERSION="$val" ;;
      buildArgs)  [[ -z "$BUILD_ARGS_STR" ]] && BUILD_ARGS_STR="$val" ;;
      provenance) [[ -z "$PROVENANCE" ]] && PROVENANCE="$val" ;;
      sbom)       [[ -z "$SBOM" ]] && SBOM="$val" ;;
    esac
  done < <(grep -v '^#' "$mf" | grep -E '.+:')
}

# Parse args for manifest
for arg in "$@"; do
  case "$arg" in
    --manifest=*) MANIFEST="${arg#*=}" ;;
    --manifest) shift; MANIFEST="$1" ;;
    --help|-h) usage ;;
    *) ;; 
  esac
done

if [[ -n "$MANIFEST" ]]; then
  load_manifest "$MANIFEST" || { echo "[WARN] Manifest not found: $MANIFEST" >&2; }
fi

IMAGE_NAME="${IMAGE_NAME:-${1:-}}"
shift || true

if [[ -z "${IMAGE_NAME}" ]]; then
  usage
fi

IMAGE="${REGISTRY}/${IMAGE_NAME}:${VERSION}"
BUILDCACHE="${REGISTRY}/${IMAGE_NAME}:buildcache"

echo "[INFO] Builder: ${BUILDER} | Image: ${IMAGE} | Platforms: ${PLATFORMS} | Dockerfile: ${DOCKERFILE}"

# Ensure builder exists
if ! docker buildx inspect "${BUILDER}" >/dev/null 2>&1; then
  echo "[ERROR] Buildx builder '${BUILDER}' not found. Run scripts/setup-distributed-buildkit.sh" >&2
  exit 1
fi

docker buildx use "${BUILDER}"

echo "[INFO] Building..."
BUILD_CMD=(
  docker buildx build
  --builder "${BUILDER}"
  --platform "${PLATFORMS}"
  -t "${IMAGE}"
  -t "${REGISTRY}/${IMAGE_NAME}:latest"
  --cache-from "type=registry,ref=${BUILDCACHE}"
  --cache-to "type=registry,ref=${BUILDCACHE},mode=max"
  --push
  -f "${DOCKERFILE}"
)

if [[ -n "${BUILD_ARGS_STR}" ]]; then
  # shellcheck disable=SC2206
  BUILD_CMD+=( ${BUILD_ARGS_STR} )
fi

if [[ "$PROVENANCE" = "1" ]]; then
  BUILD_CMD+=( --provenance=true )
fi

if [[ "$SBOM" = "1" ]]; then
  BUILD_CMD+=( --sbom=true )
fi

BUILD_CMD+=( . )

"${BUILD_CMD[@]}"

echo "[INFO] Build complete: ${IMAGE}"
docker buildx imagetools inspect "${IMAGE}" || true
