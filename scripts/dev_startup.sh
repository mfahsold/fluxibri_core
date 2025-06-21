### scripts/dev_startup.sh
```bash
#!/usr/bin/env bash
set -euo pipefail

log(){ echo "▶ $*"; }
err(){ echo "❌ $*" >&2; }

# Load .env
[[ -f .env ]] && { log "Loading .env"; set -o allexport; source .env; set +o allexport; }

# Check Go
source scripts/check_go_version.sh

# Check ffmpeg
ffmpeg=${FFMPEG_BIN:-ffmpeg}
command -v "$ffmpeg" &>/dev/null || err "Install ffmpeg or set FFMPEG_BIN"

# Models download
need=0
[[ -z $SMALL_MODEL_PATH || ! -f $SMALL_MODEL_PATH ]] && need=1
[[ -z $BIG_MODEL_PATH   || ! -f $BIG_MODEL_PATH   ]] && need=1
if (( need )); then
  log "Downloading models..."
  GIT_LFS_SKIP_SMUDGE=1 HF_TOKEN="$HF_TOKEN" go run ./cmd/download_models_env || true
  git lfs pull --include "$(basename $SMALL_MODEL_PATH),$(basename $BIG_MODEL_PATH)" || true
fi
[[ -f $SMALL_MODEL_PATH ]] || { err "Missing $SMALL_MODEL_PATH"; exit 1; }
[[ -f $BIG_MODEL_PATH   ]] || { err "Missing $BIG_MODEL_PATH"; exit 1; }

# Validate
log "Validating model architectures"
go run ./cmd/verify_models --check-architecture &>/dev/null || { err "Model arch mismatch"; exit 1; }

# Llama binding
arch=$(uname -m | grep -q x86_64 && echo amd64 || echo arm64)
lib="third_party/go-llama.cpp/build/$arch/libbinding.a"
[[ -f $lib ]] || { log "Building binding for $arch"; scripts/setup_llama_cpp.sh --arch $arch --verbose; }
[[ -f $lib ]] || { err "libbinding missing"; exit 1; }
export CGO_LDFLAGS="-L$(dirname $lib) -lbinding -pthread"

# Docs index
log "Generating docs_index"
go run ./cmd/gen_doc_index

# Dev server
log "Starting Fluxibri dev-up"
exec env GOTOOLCHAIN=local go run ./cmd/fluxibri dev-up "$@"
```
