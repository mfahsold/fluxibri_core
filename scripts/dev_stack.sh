#!/usr/bin/env bash
# -----------------------------------------------------------------------------
# dev_stack.sh – unified startup helper
# Combines run_everything.sh into one entry point and
# performs pre-flight checks. `dev_stack.sh` now regenerates the
# documentation index automatically, optionally builds container images,
# downloads models on demand and finally launches the Go stack.
# -----------------------------------------------------------------------------
set -euo pipefail
cd "$(dirname "$0")/.."

source scripts/check_go_version.sh

BUILD_IMAGES=0
VERBOSE=0  # 0=info, 1=debug, 2=trace
WEBUI=0
DRY=0
REBUILD_BINDING=${REBUILD_BINDING:-0}
args=()

log(){ echo "\u25B6 $*"; }
err(){ echo "\u274C $*" >&2; }

prompt_model_download() {
  local cache=${MODEL_CACHE:-/mnt/fluxibri-models}
  local avail
  avail=$(df -h "$cache" 2>/dev/null | awk 'NR==2{print $4}')
  echo "Models will be stored in $cache (free $avail)." >&2
  if command -v jq >/dev/null; then
    if [[ ${AI_OFFLINE_MODE:-0} -eq 1 ]]; then
      echo "Offline mode enabled - skipping size lookup" >&2
    else
      size_msg=""
      for var in SMALL_MODEL_REPO MICRO_MODEL_REPO BIG_MODEL_REPO ONNX_MODEL_REPO; do
        repo=${!var}
        [[ -z $repo ]] && continue
        if size=$(curl -s --fail "https://huggingface.co/api/models/${repo}" | jq '.usedStorage // 0' 2>/dev/null); then
          if [[ $size -gt 0 ]]; then
            [[ -n $size_msg ]] && size_msg+=", "
            size_msg+="$(numfmt --to=iec $size) for $repo"
          fi
        else
          echo "\u26A0\uFE0F  Unable to fetch size for $repo" >&2
        fi
      done
      [[ -n $size_msg ]] && echo "Approximate download size: $size_msg" >&2
    fi
  fi
  read -r -p "Download models now? [y/N] " ans
  [[ $ans =~ ^[Yy]$ ]]
}

usage() {
  cat <<EOT
Usage: $(basename "$0") [--build-images|--build] [--dry-run] [-v|--verbose] [devup_args]

  --build-images, --build   Build container images before startup
  --webui                   Start the web UI service
  --dry-run                 Verify scripts without starting services
  -v, --verbose             Enable debug output
  --trace                   Log every command and save to $LOG_FILE
  --rebuild-binding         Force rebuild of libllama.a
  -h, --help                Show this help message
EOT
}

while [[ $# -gt 0 ]]; do
  case $1 in
    -h|--help)
      usage
      exit 0 ;;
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
        err "Unknown option: $1"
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

log "Loading environment"
GOTOOLCHAIN=auto go run ./cmd/loadenv >/dev/null

if (( BUILD_IMAGES )); then
  scripts/check_prerequisites.sh --strict
else
  scripts/check_prerequisites.sh || true
fi

log "Ensuring the llama library"
scripts/setup_llama_cpp.sh --arch "$(uname -m)"
source local_env/llama_env.sh

if (( BUILD_IMAGES )); then
  if ! docker info >/dev/null 2>&1; then
    err "Docker daemon not running"
    exit 1
  fi
  if (( VERBOSE >= 1 )); then
    REBUILD_BINDING=$REBUILD_BINDING bash scripts/build_everything.sh -v
  else
    REBUILD_BINDING=$REBUILD_BINDING bash scripts/build_everything.sh
  fi
fi

if (( WEBUI )); then
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    docker compose --profile webui up webui
  else
    (GOTOOLCHAIN=local go run ./cmd/webui &)
  fi
fi

if [[ -n ${MODEL_CACHE_SERVER:-} ]]; then
  bash scripts/mount_model_cache.sh
fi

need_download=0
[[ -n ${SMALL_MODEL_REPO:-} ]] && [[ -z ${SMALL_MODEL_PATH:-} || ! -f "$SMALL_MODEL_PATH" ]] && need_download=1
[[ -n ${MICRO_MODEL_REPO:-} ]] && [[ -z ${MICRO_MODEL_PATH:-} || ! -f "$MICRO_MODEL_PATH" ]] && need_download=1
[[ -n ${BIG_MODEL_REPO:-} ]] && [[ -z ${BIG_MODEL_PATH:-} || ! -f "$BIG_MODEL_PATH" ]] && need_download=1
if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]] && [[ -n ${ONNX_MODEL_REPO:-} ]] && [[ -z ${ONNX_MODEL_PATH:-} || ! -f "$ONNX_MODEL_PATH" ]]; then
  need_download=1
fi
if [[ $need_download -eq 1 ]]; then
  if [[ ${SKIP_MODEL_DOWNLOAD:-0} -eq 1 ]]; then
    echo "Skipping model download (SKIP_MODEL_DOWNLOAD=1)" >&2
  elif [[ ${AI_OFFLINE_MODE:-0} -eq 1 ]]; then
    echo "Offline mode enabled - skipping model download" >&2
  elif prompt_model_download; then
    echo "Downloading missing models via fluxibri"
    dl_flags=""
    (( VERBOSE >= 1 )) && dl_flags="--verbose"
    if ! fluxibri model setup --download $dl_flags; then
      err "model download failed. Set HF_TOKEN for private repos."
      exit 1
    fi
  else
    echo "Skipping model download" >&2
  fi
fi
log "Verifying model integrity"
if ! go run ./cmd/verify_models --check-architecture &>/dev/null; then
  err "Model verification failed"
  exit 1
fi

log "Stopping existing dev stack processes"
scripts/cleanup_dev_stack.sh

ffmpeg_bin=${FFMPEG_BIN:-ffmpeg}
command -v "$ffmpeg_bin" &>/dev/null || err "Install ffmpeg or set FFMPEG_BIN"

NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
log "Validating nodes file $NODES_FILE"
if ! go run ./scripts/validate_nodes.go "$NODES_FILE"; then
  err "Duplicate entries found in $NODES_FILE"
  exit 1
fi

arch=$(uname -m | grep -q x86_64 && echo amd64 || echo arm64)
if [[ ! -d third_party/llama.cpp ]]; then
  log "Fetching llama.cpp"
  scripts/setup_llama_cpp.sh --arch "$arch" --verbose
fi

lib="third_party/llama.cpp/build/$arch/libllama.a"
if (( REBUILD_BINDING )) || [[ ! -f $lib ]]; then
  log "Building library"
  scripts/setup_llama_cpp.sh --arch "$arch" --verbose
fi
[[ -f $lib ]] || { err "libllama missing"; exit 1; }
export CGO_LDFLAGS="-L$(dirname $lib) -llama -pthread"

if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]]; then
  if ! ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
    log "Fetching ONNX runtime library"
    scripts/setup_onnxruntime.sh || true
  fi
  if ! ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
    source local_env/onnx_env.sh >/dev/null
  fi
fi

mod_dir=${REDIS_MODULES_DIR:-modules}
if [[ ! -f "$mod_dir/redisearch.so" ]]; then
  log "Fetching RediSearch module"
  scripts/setup_redisearch.sh || true
fi

doc_dir=${CTX_DOC_DIR:-context_builder/documents}
if [[ ! -d "$doc_dir" ]] || ! find "$doc_dir" -maxdepth 1 -name '*.txt' | read -r _; then
  log "Seeding $doc_dir with example notes"
  mkdir -p "$doc_dir"
  cat <<'EOS' > "$doc_dir/Intro_Fluxibri.txt"
Fluxibri flutters with local power, orchestrating small models on minimal hardware.
These notes outline how we started building a cooperative AI toolkit.
EOS
  cat <<'EOS' > "$doc_dir/Usage_Tips.txt"
Keep your hummingbird's wings warm: run context_builder once and store your models locally.
These tips help you keep Fluxibri responsive.
EOS
  cat <<'EOS' > "$doc_dir/Energy_Manifest.txt"
Fluxibri thrives on efficient energy management.
This manifesto highlights our sustainable approach.
EOS
fi

log "Building context index"
CTX_ONESHOT=1 go run ./cmd/context_builder || true

mkdir -p logs

if (( DRY )); then
  log "Dry run complete"
  exit 0
fi

log "Starting Fluxibri dev-up"
exec env GOTOOLCHAIN=auto go run ./cmd/fluxibri dev-up "${args[@]}"
