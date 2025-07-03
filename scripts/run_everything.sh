#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  run_everything.sh – start dev stack with helpful pre-flight checks
#  * Loads .env if present, honouring variables already exported
#  * Verifies docker, go and other tools before building images
#  * Optionally downloads models when missing
#  * Forwards remaining args to dev_startup.sh
#  Logs go to logs/fluxi.log when --trace is used. Concurrent invocations share
#  the same log file; run sequentially to avoid interleaved output.
# -----------------------------------------------------------------------------
set -euo pipefail
cd "$(dirname "$0")/.."

# Ensure the correct Go toolchain is available before building or running
source scripts/check_go_version.sh

BUILD_IMAGES=0
VERBOSE=0  # 0=info, 1=debug, 2=trace
WEBUI=0
DRY=0
REBUILD_BINDING=${REBUILD_BINDING:-0}
args=()

prompt_model_download() {
  # Ask the user before cloning any Hugging Face repos. Model weights
  # are stored in MODEL_CACHE (default /mnt/fluxibri-models) to avoid
  # repeated downloads. Available disk space is shown to gauge impact.
  local cache=${MODEL_CACHE:-/mnt/fluxibri-models}
  local avail
  avail=$(df -h "$cache" 2>/dev/null | awk 'NR==2{print $4}')
  echo "Models will be stored in $cache (free $avail)." >&2
  if command -v jq >/dev/null; then
    size_msg=""
    if [[ -n ${SMALL_MODEL_REPO:-} ]]; then
      s=$(curl -s "https://huggingface.co/api/models/${SMALL_MODEL_REPO}" | jq '.usedStorage // 0')
      if [[ $s -gt 0 ]]; then
        size_msg+="$(numfmt --to=iec $s) for $SMALL_MODEL_REPO"
      fi
    fi
    if [[ -n ${MICRO_MODEL_REPO:-} ]]; then
      m=$(curl -s "https://huggingface.co/api/models/${MICRO_MODEL_REPO}" | jq '.usedStorage // 0')
      if [[ $m -gt 0 ]]; then
        [[ -n $size_msg ]] && size_msg+=", "
        size_msg+="$(numfmt --to=iec $m) for $MICRO_MODEL_REPO"
      fi
    fi
    if [[ -n ${BIG_MODEL_REPO:-} ]]; then
      b=$(curl -s "https://huggingface.co/api/models/${BIG_MODEL_REPO}" | jq '.usedStorage // 0')
      if [[ $b -gt 0 ]]; then
        [[ -n $size_msg ]] && size_msg+=", "
        size_msg+="$(numfmt --to=iec $b) for $BIG_MODEL_REPO"
      fi
    fi
    if [[ -n ${ONNX_MODEL_REPO:-} ]]; then
      o=$(curl -s "https://huggingface.co/api/models/${ONNX_MODEL_REPO}" | jq '.usedStorage // 0')
      if [[ $o -gt 0 ]]; then
        [[ -n $size_msg ]] && size_msg+=", "
        size_msg+="$(numfmt --to=iec $o) for $ONNX_MODEL_REPO"
      fi
    fi
    [[ -n $size_msg ]] && echo "Approximate download size: $size_msg" >&2
  fi
  read -r -p "Download models now? [y/N] " ans
  [[ $ans =~ ^[Yy]$ ]]
}

usage() {
  cat <<EOF
Usage: $(basename "$0") [--build-images|--build] [--dry-run] [-v|--verbose] [dev_startup_args]

  --build-images, --build   Build container images before startup
  --webui                   Start the web UI service
  --dry-run                 Verify scripts without starting services
  -v, --verbose             Enable debug output
  --trace                   Log every command and save to $LOG_FILE
  --rebuild-binding         Force rebuild of libbinding.a
  -h, --help                Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case $1 in
    -h|--help)
      usage
      exit 0
      ;;
    --build-images|--build)
      BUILD_IMAGES=1 ;;
    --webui)
      WEBUI=1 ;;
    --dry-run)
      DRY=1 ;;
    --rebuild-binding)
      REBUILD_BINDING=1 ;;
    -v|--verbose)
      VERBOSE=1 ;;
    --trace)
      VERBOSE=2 ;;
    *)
      if [[ $1 == -* ]]; then
        echo "Unknown option: $1" >&2
        usage >&2
        exit 1
      fi
      args+=("$1") ;;
  esac
  shift
done

if (( VERBOSE >= 2 )); then
  mkdir -p logs
  exec > >(tee "${LOG_FILE:-logs/fluxi.log}") 2>&1
  set -x
fi
if (( VERBOSE >= 1 )) && [[ -z ${LOG_LEVEL:-} ]]; then
  export LOG_LEVEL=DEBUG
fi
if (( VERBOSE >= 1 )) && [[ -z ${FLUXIBRI_DEBUG:-} ]]; then
  export FLUXIBRI_DEBUG=1
fi

if [[ -f .env ]]; then
  while IFS= read -r line; do
    line=${line%%#*}
    line="${line#${line%%[![:space:]]*}}"
    line="${line%${line##*[![:space:]]}}"
    [[ -z $line ]] && continue
    IFS='=' read -r k v <<< "$line"
    k="${k#${k%%[![:space:]]*}}"
    k="${k%${k##*[![:space:]]}}"
    v="${v#${v%%[![:space:]]*}}"
    [[ -z $k ]] && continue
    if [[ -z ${!k+x} ]]; then
      eval export "${k}=${v}"
    fi
  done < .env
fi

# verify required tools and settings before building or starting

if (( BUILD_IMAGES )); then
  scripts/check_prerequisites.sh --strict
else
  scripts/check_prerequisites.sh || true
fi


if (( BUILD_IMAGES )); then
  if ! docker info >/dev/null 2>&1; then
    echo "❌ Docker daemon not running" >&2
    exit 1
  fi
  if (( VERBOSE >= 1 )); then
    REBUILD_BINDING=$REBUILD_BINDING bash scripts/build_everything.sh -v
  else
    REBUILD_BINDING=$REBUILD_BINDING bash scripts/build_everything.sh
  fi
fi

if (( DRY )); then
  REBUILD_BINDING=$REBUILD_BINDING exec bash scripts/dev_startup.sh --dry-run "${args[@]}"
fi

# start web UI if requested -- a tiny hummingbird of an interface
if (( WEBUI )); then
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    docker compose --profile webui up webui
  else
    (GOTOOLCHAIN=local go run ./cmd/webui &)
  fi
fi

# optional network share for models
if [[ -n ${MODEL_CACHE_SERVER:-} ]]; then
  bash scripts/mount_model_cache.sh
fi

need_download=0
if [[ -n ${SMALL_MODEL_REPO:-} ]] && [[ -z ${SMALL_MODEL_PATH:-} || ! -f "$SMALL_MODEL_PATH" ]]; then
  need_download=1
fi
if [[ -n ${MICRO_MODEL_REPO:-} ]] && [[ -z ${MICRO_MODEL_PATH:-} || ! -f "$MICRO_MODEL_PATH" ]]; then
  need_download=1
fi
if [[ -n ${BIG_MODEL_REPO:-} ]] && [[ -z ${BIG_MODEL_PATH:-} || ! -f "$BIG_MODEL_PATH" ]]; then
  need_download=1
fi
if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]] && [[ -n ${ONNX_MODEL_REPO:-} ]] && [[ -z ${ONNX_MODEL_PATH:-} || ! -f "$ONNX_MODEL_PATH" ]]; then
  need_download=1
fi
if [[ $need_download -eq 1 ]]; then
  if [[ ${SKIP_MODEL_DOWNLOAD:-0} -eq 1 ]]; then
    echo "Skipping model download (SKIP_MODEL_DOWNLOAD=1)" >&2
  elif [[ ${AI_OFFLINE_MODE:-0} -eq 1 ]]; then
    echo "Offline mode enabled - skipping model download" >&2
  elif prompt_model_download; then
    echo "🔽 Downloading missing models via download_models_env"
    dl_flags=""
    (( VERBOSE >= 1 )) && dl_flags="--verbose"
    if ! GOTOOLCHAIN=local go run ./cmd/download_models_env $dl_flags; then
      echo "❌ model download failed. Set HF_TOKEN for private repos." >&2
      exit 1
    fi
  else
    echo "Skipping model download" >&2
  fi
fi

echo "▶ Verifying model integrity"
if ! go run ./cmd/verify_models --check-architecture &>/dev/null; then
  echo "❌ Model verification failed" >&2
  exit 1
fi

if (( VERBOSE >= 2 )); then
  export VERBOSE=2
  REBUILD_BINDING=$REBUILD_BINDING exec bash -x scripts/dev_startup.sh "${args[@]}"
elif (( VERBOSE == 1 )); then
  export VERBOSE=1
  REBUILD_BINDING=$REBUILD_BINDING exec bash scripts/dev_startup.sh "${args[@]}"
else
  REBUILD_BINDING=$REBUILD_BINDING exec bash scripts/dev_startup.sh "${args[@]}"
fi
