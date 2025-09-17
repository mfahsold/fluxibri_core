#!/usr/bin/env bash
# =============================================================================
# scripts/ops/setup_fluxibri.sh - build images and start the dev stack
# =============================================================================
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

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
      flux_die "Unknown option '$1'" ;;
  esac
  shift
done

flux_load_dotenv "$(flux_repo_root)/.env"

export_vars() {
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
  flux_log_info "Building container images (CACHE_DIR=$CACHE_DIR)"
  fluxibri build --push
fi

if (( runtime )); then
  export_vars "${runtime_vars[@]}"
  flux_log_info "Starting development stack"
  fluxibri devstack
fi
