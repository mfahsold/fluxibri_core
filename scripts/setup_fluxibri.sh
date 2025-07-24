#!/usr/bin/env bash
# =============================================================================
# scripts/setup_fluxibri.sh - build images and start the dev stack
#
# A nimble hummingbird guides this helper. It exports build variables and
# runtime settings separately before calling the main Fluxibri commands.
# Usage: bash scripts/setup_fluxibri.sh [--build-only] [--runtime-only]
# =============================================================================
set -euo pipefail

build=1
runtime=1
while [[ $# -gt 0 ]]; do
  case $1 in
    --build-only) runtime=0 ;;
    --runtime-only) build=0 ;;
    -h|--help)
      sed -n '1,/^# =============================================================================/p' "$0"
      exit 0 ;;
    *)
      echo "❓ unknown option '$1'" >&2
      exit 1 ;;
  esac
  shift
done

# Load environment variables without exporting everything by default
if [[ -f .env ]]; then
  source .env
fi

export_vars(){
  for v in "$@"; do
    if [[ -n ${!v-} ]]; then
      export "$v"
    fi
  done
}

build_vars=(CACHE_DIR REGISTRY REGISTRY_HOST REGISTRY_PORT KO_DOCKER_REPO DEFAULT_KO_REPO)
runtime_vars=(REDIS_HOST REDIS_PORT REDIS_URL MODEL_CACHE MODEL_CACHE_SERVER \
              SMALL_MODEL_PATH MICRO_MODEL_PATH BIG_MODEL_PATH)

if (( build )); then
  export_vars "${build_vars[@]}"
  : "${CACHE_DIR:=$HOME/.cache/fluxibri/buildx}"
  export CACHE_DIR
  echo "▶ building container images"
  fluxibri build --push
fi

if (( runtime )); then
  export_vars "${runtime_vars[@]}"
  echo "▶ starting development stack"
  fluxibri devstack
fi
