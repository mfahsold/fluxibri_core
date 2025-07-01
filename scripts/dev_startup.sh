#!/usr/bin/env bash
# -----------------------------------------------------------------------------
# dev_startup.sh – helper invoked by `fluxi up`
# Prepares the environment and launches the Go services directly.
# All model paths must be configured in `.env` before running.
# On first run the script downloads missing weights and builds the
# context index. Logs show each major step so failures are easy to
# locate. Run with VERBOSE=1 to enable debug output.
# -----------------------------------------------------------------------------
set -euo pipefail
REBUILD_BINDING=${REBUILD_BINDING:-0}

log(){ echo "▶ $*"; }
err(){ echo "❌ $*" >&2; }

# Load .env
if [[ -f .env ]]; then
  log "Loading .env"
  set +u
  set -o allexport
  source .env
  set +o allexport
  set -u
fi

# Stop lingering dev servers from previous runs
log "Stopping existing dev stack processes"
scripts/cleanup_dev_stack.sh

# Check Go
source scripts/check_go_version.sh

# Check ffmpeg
ffmpeg=${FFMPEG_BIN:-ffmpeg}
command -v "$ffmpeg" &>/dev/null || err "Install ffmpeg or set FFMPEG_BIN"

# Node registry
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
log "Validating nodes file $NODES_FILE"
if ! go run ./scripts/validate_nodes.go "$NODES_FILE"; then
  err "Duplicate entries found in $NODES_FILE"
  exit 1
fi

# ensure go-llama.cpp sources exist before Go tooling resolves the module
arch=$(uname -m | grep -q x86_64 && echo amd64 || echo arm64)
if [[ ! -f third_party/go-llama.cpp/go.mod ]]; then
  log "Fetching go-llama.cpp"
  scripts/setup_llama_cpp.sh --arch "$arch" --verbose
fi

# Models download
need=0
[[ -z $SMALL_MODEL_PATH || ! -f $SMALL_MODEL_PATH ]] && need=1
[[ -z $MICRO_MODEL_PATH || ! -f $MICRO_MODEL_PATH ]] && [[ -n ${MICRO_MODEL_REPO:-} ]] && need=1
if [[ -n ${BIG_MODEL_REPO:-} ]]; then
  [[ -z ${BIG_MODEL_PATH:-} || ! -f $BIG_MODEL_PATH ]] && need=1
fi
if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]] && [[ -n ${ONNX_MODEL_REPO:-} ]]; then
  [[ -z ${ONNX_MODEL_PATH:-} || ! -f $ONNX_MODEL_PATH ]] && need=1
fi
if (( need )); then
  log "Downloading models..."
  GIT_LFS_SKIP_SMUDGE=1 HF_TOKEN="$HF_TOKEN" go run ./cmd/download_models_env || true
  includes="$(basename "$SMALL_MODEL_PATH")"
  includes+="$(printf ",%s" "$(basename "$MICRO_MODEL_PATH")")"
  if [[ -n ${BIG_MODEL_PATH:-} ]]; then
    includes+="$(printf ",%s" "$(basename "$BIG_MODEL_PATH")")"
  fi
  if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]]; then
    includes+="$(printf ",%s" "$(basename "$ONNX_MODEL_PATH")")"
  fi
  git lfs pull --include "$includes" || true
fi
[[ -f $SMALL_MODEL_PATH ]] || { err "Missing $SMALL_MODEL_PATH"; exit 1; }
[[ -f $MICRO_MODEL_PATH ]] || { err "Missing $MICRO_MODEL_PATH"; exit 1; }
if [[ -n ${BIG_MODEL_PATH:-} ]]; then
  [[ -f $BIG_MODEL_PATH ]] || { err "Missing $BIG_MODEL_PATH"; exit 1; }
fi
if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]]; then
  [[ -f $ONNX_MODEL_PATH ]] || { err "Missing $ONNX_MODEL_PATH"; exit 1; }
  if [[ ! -f ${ONNX_MODEL_PATH}.data ]]; then
    err "Missing ${ONNX_MODEL_PATH}.data"
    exit 1
  fi
fi

# Validate
if [[ -z ${SKIP_MODEL_VERIFY:-} ]]; then
  log "Validating model architectures"
  go run ./cmd/verify_models --check-architecture &>/dev/null || { err "Model arch mismatch"; exit 1; }
else
  log "Skipping model architecture validation"
fi

# Ensure ONNX runtime is present when the onnx backend is used (default)
if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]]; then
  if ! ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
    log "Fetching ONNX runtime library"
    scripts/setup_onnxruntime.sh || true
  fi
  # ensure LD_LIBRARY_PATH includes the installed location
  if ! ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
    source scripts/onnx_env.sh >/dev/null
  fi
fi

# Llama binding
lib="third_party/go-llama.cpp/build/$arch/libbinding.a"
if (( REBUILD_BINDING )) || [[ ! -f $lib ]]; then
  log "Building binding for $arch"
  scripts/setup_llama_cpp.sh --arch "$arch" --verbose
fi
[[ -f $lib ]] || { err "libbinding missing"; exit 1; }
export CGO_LDFLAGS="-L$(dirname $lib) -lbinding -pthread"

# Ensure RediSearch module is present for the hummingbird's memory flights
mod_dir=${REDIS_MODULES_DIR:-modules}
if [[ ! -f "$mod_dir/redisearch.so" ]]; then
  log "Fetching RediSearch module"
  scripts/setup_redisearch.sh || true
fi

# Docs index
log "Generating docs_index"
go run ./cmd/gen_doc_index

# Prepare retrieval index when using RediSearch
if [[ ${CTX_STORE:-redissearch} == "redissearch" ]]; then
  log "Ensuring RediSearch index"
  go run ./cmd/setup_rs_index || true
fi

# Create sample documents if none exist
doc_dir=${CTX_DOC_DIR:-context_builder/documents}
if [[ ! -d "$doc_dir" ]] || ! find "$doc_dir" -maxdepth 1 -name '*.txt' | read -r _; then
  log "Seeding $doc_dir with example notes"
  mkdir -p "$doc_dir"
  cat <<'EOF' > "$doc_dir/Intro_Fluxibri.txt"
Fluxibri flutters with local power, orchestrating small models on minimal hardware.
These notes outline how we started building a cooperative AI toolkit.
EOF
  cat <<'EOF' > "$doc_dir/Usage_Tips.txt"
Keep your hummingbird's wings warm: run context_builder once and store your models locally.
These tips help you keep Fluxibri responsive.
EOF
  cat <<'EOF' > "$doc_dir/Energy_Manifest.txt"
Fluxibri thrives on efficient energy management.
This manifesto highlights our sustainable approach.
EOF
fi

# Build context index once
log "Building context index"
CTX_ONESHOT=1 go run ./cmd/context_builder || true

# Ensure log directory exists so the hummingbird can flutter
mkdir -p logs

# Dev server
log "Starting Fluxibri dev-up"
exec env GOTOOLCHAIN=auto go run ./cmd/fluxibri dev-up "$@"
