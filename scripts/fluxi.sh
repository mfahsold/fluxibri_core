#!/usr/bin/env bash
# ==============================================================================
#  fluxi.sh – orchestration helper for local dev setups
#  * Loads `.env` to obtain model paths and backend settings
#  * Generates persistent CGO exports under `local_env/`
#  * Invokes the build pipeline and starts containers via docker compose
#  * Logs to `logs/fluxi.log` when run with `--trace`
#  The script expects Docker with the compose plugin and Go 1.24+.
#  It modifies no tracked files unless `--reset-repo` is passed.
#  Race conditions may appear when multiple `fluxi` commands run concurrently
#  because generated environment files are overwritten. Run one instance at a
#  time to avoid clobbering `local_env/`.
# ==============================================================================
set -euo pipefail
# Resolve this script's absolute path reliably, even when invoked via symlink or
# from another directory.
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SELF="$SELF_DIR/$(basename "${BASH_SOURCE[0]}")"
cd "$SELF_DIR/.."

# 1) Load .env
if [[ -f .env ]]; then
  # Allow undefined variables while sourcing .env so later entries
  # can reference ones defined further below.
  set +u
  set -o allexport
  source .env
  set +o allexport
  set -u
fi

# 2) Detect Compose command
if command -v docker &>/dev/null && docker compose version &>/dev/null; then
  DC="docker compose"
else
  echo "❌ 'docker compose' plugin not found. Bitte Docker ≥ 20.10 und das Compose-Plugin installieren." >&2
  exit 1
fi

usage() {
  cat <<EOF
Usage: $(basename "$0") up|build|down|deinstall|env-info [options]

  up         Start services (no build)
  build      Build images, then start
  down       Stop services and clean up
  deinstall  Remove caches & reset Docker
  env-info   Print environment information

Options:
  -v, --verbose      Enable debug output
  --trace            Log every command and save to $LOG_FILE
  --prune-builder    (down/deinstall) Drop BuildKit cache layers
  --prune-volumes    (down/deinstall) Remove orphaned volumes
  --reset-repo       (down/deinstall) Reset repo tracked files
  --rebuild-binding  Force rebuild of libbinding.a
  -h, --help         Show this help
EOF
  exit 1
}

cmd=${1:-}
case "$cmd" in
  up|build|down|deinstall|env-info) shift ;;
  *) usage ;;
esac

VERBOSE=0  # 0=info, 1=debug, 2=trace
RESET_REPO=0
REBUILD_BINDING=0
extra_args=()

# 3) Parse flags
while [[ $# -gt 0 ]]; do
  case "$1" in
    -v|--verbose)
      VERBOSE=1 ;;
    --trace)
      VERBOSE=2 ;;
    --prune-builder|--prune-volumes)
      extra_args+=("$1") ;;
    --reset-repo)
      RESET_REPO=1
      extra_args+=("$1") ;;
    --rebuild-binding)
      REBUILD_BINDING=1 ;;
    -h|--help)
      usage ;;
    *)
      extra_args+=("$1") ;;
  esac
  shift
done

(( VERBOSE == 2 )) && set -x

# Prepare environment exports for local builds
ensure_env(){
  # $dir holds per-machine exports so CGO flags survive across shells.
  # Each call updates the files when missing but keeps previous values.
  local dir=${ENV_DIR:-local_env}
  mkdir -p "$dir"

  local llama_env="$dir/llama_env.sh"
  if [[ ! -f $llama_env ]]; then
    echo "▶ Generating llama env to $llama_env"
    scripts/llama_env.sh | grep '^export ' > "$llama_env"
  fi
  # shellcheck source=/dev/null
  source "$llama_env"

  if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]]; then
    local onnx_env="$dir/onnx_env.sh"
    if [[ ! -f $onnx_env ]]; then
      echo "▶ Generating ONNX env to $onnx_env"
      scripts/onnx_env.sh | grep '^export ' > "$onnx_env"
    fi
    # shellcheck source=/dev/null
    source "$onnx_env"
  fi
}

# 4) Command dispatch
case "$cmd" in

  env-info)
    bash scripts/collect_env_info.sh
    ;;

  down|deinstall)
    GOTOOLCHAIN=local go run ./cmd/cleanup_env --force --skip-prune "${extra_args[@]}"
    (( RESET_REPO )) && bash scripts/reset_repo_keep_models.sh "${extra_args[@]}"
    if [[ "$cmd" == deinstall ]]; then
      rm -rf logs registry-data redis_data .buildx-cache
    fi
    ;;

  up)
    ensure_env
    trap 'bash "$0" down -v "${extra_args[@]}"' ERR INT
    if (( VERBOSE == 2 )); then
      REBUILD_BINDING=$REBUILD_BINDING bash scripts/run_everything.sh --trace "${extra_args[@]}"
    elif (( VERBOSE == 1 )); then
      REBUILD_BINDING=$REBUILD_BINDING bash scripts/run_everything.sh -v "${extra_args[@]}"
    else
      REBUILD_BINDING=$REBUILD_BINDING bash scripts/run_everything.sh "${extra_args[@]}"
    fi
    ;;

  build)
    go run ./cmd/model_setup
    source .env
    ensure_env
    REBUILD_BINDING=$REBUILD_BINDING bash scripts/build_everything.sh -v
    if (( VERBOSE == 2 )); then
      SKIP_MODEL_DOWNLOAD=1 REBUILD_BINDING=$REBUILD_BINDING exec "$SELF" up --trace "${extra_args[@]}"
    elif (( VERBOSE == 1 )); then
      SKIP_MODEL_DOWNLOAD=1 REBUILD_BINDING=$REBUILD_BINDING exec "$SELF" up -v "${extra_args[@]}"
    else
      SKIP_MODEL_DOWNLOAD=1 REBUILD_BINDING=$REBUILD_BINDING exec "$SELF" up "${extra_args[@]}"
    fi
    ;;

esac
