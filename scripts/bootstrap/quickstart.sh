#!/usr/bin/env bash
# Simplified setup for Fluxibri
set -euo pipefail
ran_tests=0
# Controls
# RUN_TESTS=1 by default; set via --no-tests or env QUICKSTART_SKIP_TESTS=1
# START_REDIS=1 by default; set via --no-redis to skip container/system checks
RUN_TESTS=1
START_REDIS=1
PREPARE_ONLY=0
ENERGY_PROFILE=""
ENABLE_SILERO=1
RUN_PREFLIGHT=1
FETCH_LATEST_LLAMA=${FETCH_LATEST_LLAMA:-0}

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
flux_silence_mise

GO_BIN=${GO_BINARY:-go}
PKGCONFIG_BIN=${PKG_CONFIG_BIN:-pkg-config}
cd "$(flux_repo_root)"

# Load existing env to reuse tokens/paths
flux_load_dotenv .env
flux_load_dotenv .env.local

# Keep llama.cpp quiet during heavy tests unless the user explicitly opts in.
export LLAMA_LOG_LEVEL="${LLAMA_LOG_LEVEL:-0}"
export GGML_LOG_LEVEL="${GGML_LOG_LEVEL:-0}"
# Allow reenabling warnings by exporting LLAMA_ALLOW_WARNINGS=1 before running quickstart.

# Voice prerequisites (default auto-setup; skip with QUICKSTART_SKIP_VOICE=1)
ensure_voice_ready() {
  local bin="${WHISPER_BIN:-}"
  local model="${WHISPER_MODEL_PATH:-}"
  local need=0
  [[ -z "$bin" || ! -x "$bin" ]] && need=1
  [[ -z "$model" || ! -f "$model" ]] && need=1
  if (( need )); then
    echo "⚠️  Voice prerequisites missing (WHISPER_BIN/WHISPER_MODEL_PATH)."
    if [[ "${QUICKSTART_SKIP_VOICE:-0}" != "1" ]]; then
      echo "▶ installing Whisper Mini (binary + small model)"
      scripts/bootstrap/setup_whisper_mini.sh || true
    else
      echo "ℹ️  Skipping voice setup (QUICKSTART_SKIP_VOICE=1). See docs/technical/guides/Whisper_Mini_Setup.md"
    fi
    # Load env updated by the helper for subsequent status step
    flux_load_dotenv .env.local
  fi
}

gpu_capable() {
  if command -v nvidia-smi >/dev/null 2>&1; then
    return 0
  fi
  if command -v rocm-smi >/dev/null 2>&1; then
    return 0
  fi
  if command -v lspci >/dev/null 2>&1 && lspci | grep -qi '\(vga\|3d\).*\(nvidia\|amd\)'; then
    return 0
  fi
  return 1
}

install_memvid_prereqs() {
  # Native memvid encoder relies on qrencode + zbar; install them when missing.
  local deb_pkgs=(libqrencode-dev libzbar-dev)
  local rpm_pkgs=(qrencode-devel zbar-devel)
  if command -v dpkg >/dev/null 2>&1 && command -v apt-get >/dev/null 2>&1; then
    local missing=()
    local pkg
    for pkg in "${deb_pkgs[@]}"; do
      dpkg -s "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( ${#missing[@]} )); then
      echo "▶ installing memvid native deps: ${missing[*]}"
      if [[ $EUID -ne 0 ]]; then
        sudo apt-get update -y
        sudo apt-get install -y "${missing[@]}"
      else
        apt-get update -y
        apt-get install -y "${missing[@]}"
      fi
    fi
  elif command -v dnf >/dev/null 2>&1; then
    local missing=()
    local pkg
    for pkg in "${rpm_pkgs[@]}"; do
      rpm -q "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( ${#missing[@]} )); then
      echo "▶ installing memvid native deps via dnf: ${missing[*]}"
      sudo dnf install -y "${missing[@]}"
    fi
  elif command -v brew >/dev/null 2>&1; then
    local brew_pkgs=(qrencode zbar)
    local missing=()
    local pkg
    for pkg in "${brew_pkgs[@]}"; do
      brew list --versions "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    if (( ${#missing[@]} )); then
      echo "▶ installing memvid native deps via Homebrew: ${missing[*]}"
      brew install "${missing[@]}" || true
    fi
  fi
}

persist_env_var() {
  local key="$1" value="$2"
  touch .env.local
  if grep -q "^${key}=" .env.local; then
    python3 - "$key" "$value" <<'PY'
import sys
key, value = sys.argv[1:]
path = ".env.local"
lines = []
with open(path, "r", encoding="utf-8") as f:
    for line in f:
        if line.startswith(f"{key}="):
            lines.append(f"{key}={value}\n")
        else:
            lines.append(line)
with open(path, "w", encoding="utf-8") as f:
    f.writelines(lines)
PY
  else
    printf '%s=%s\n' "$key" "$value" >> .env.local
  fi
}

ensure_silero_ready() {
  if (( ENABLE_SILERO != 1 )); then
    return 0
  fi
  local default_model="models/voice/silero/silero_vad.onnx"
  local model_path="${SILERO_VAD_MODEL_PATH:-$default_model}"
  flux_ensure_dir "$(dirname "$model_path")"

  if [[ ! -f "$model_path" ]]; then
    local base_url="${SILERO_VAD_URL:-https://huggingface.co/snakers4/silero-vad/resolve/main/silero_vad.onnx}"
    local mirror_url="${SILERO_VAD_MIRROR_URL:-https://raw.githubusercontent.com/snakers4/silero-vad/master/src/silero_vad/data/silero_vad.onnx}"
    local expected_sha="597d30b3ec076608d059477bb14cfeffdf951bf5cae370d38f65d33bbfe82004"
    local token="${HUGGINGFACE_TOKEN:-${HF_TOKEN:-}}"
    local curl_args=("-fSL")
    if [[ -n "$token" ]]; then
      curl_args+=("-H" "Authorization: Bearer ${token}")
    fi

    flux_log_info "Fetching Silero VAD model"
    local tmp_model
    tmp_model="$(mktemp "${TMPDIR:-/tmp}/silero_vad.XXXXXX")"

    if ! curl "${curl_args[@]}" -o "$tmp_model" "$base_url"; then
      flux_log_warn "Primary Silero download failed (url=${base_url})."
      if [[ "$base_url" == *"huggingface.co"* && -z "$token" ]]; then
        flux_log_info "Hugging Face now requires an access token; set HUGGINGFACE_TOKEN or HF_TOKEN to enable direct downloads."
      fi

      flux_log_info "Trying Silero mirror"
      if ! curl -fSL -o "$tmp_model" "$mirror_url"; then
        flux_log_warn "Failed to download Silero VAD model from mirror (url=${mirror_url}); falling back to energy VAD"
        rm -f "$tmp_model"
        ENABLE_SILERO=0
        return 0
      fi
    fi

    mv "$tmp_model" "$model_path"

    if command -v sha256sum >/dev/null 2>&1 && [[ -z "${SILERO_SKIP_CHECKSUM:-}" ]]; then
      local actual_sha
      actual_sha="$(sha256sum "$model_path" | awk '{print $1}')"
      if [[ "$actual_sha" != "$expected_sha" ]]; then
        flux_log_warn "Silero VAD checksum mismatch (expected ${expected_sha}, got ${actual_sha}); verify the model source before production use."
      fi
    fi
  else
    flux_log_info "Silero VAD model already present at ${model_path}"
  fi

  if [[ -f "$model_path" ]]; then
    local abs="$(flux_abs_path "$model_path")"
    export SILERO_VAD_MODEL_PATH="$abs"
    persist_env_var SILERO_VAD_MODEL_PATH "$abs"
  else
    ENABLE_SILERO=0
  fi
}

get_llama_commit() {
  git -C third_party/llama.cpp rev-parse HEAD 2>/dev/null || echo ""
}

get_compiler_major() {
  local cc="${1:-$(command -v x86_64-linux-gnu-gcc || command -v gcc || command -v cc || true)}"
  if [[ -z "$cc" ]]; then
    echo ""
    return 0
  fi
  "$cc" -dumpfullversion 2>/dev/null || "$cc" -dumpversion 2>/dev/null || echo ""
}

record_llama_stamp() {
  local stamp="$1" commit="$2" compiler="$3"
  if [[ -n "$commit" ]]; then
    printf '%s %s\n' "$commit" "$compiler" >"$stamp"
  fi
}

# Helper: check if a binary is newer than all source files in given paths.
# Usage: up_to_date BIN PATH... (files or directories)
up_to_date() {
  local bin="$1"; shift || true
  [[ -x "$bin" ]] || return 1
  local p
  for p in "$@"; do
    if [[ -d "$p" ]]; then
      # any Go file or go.mod/sum newer than bin triggers rebuild
      if find "$p" \( -name '*.go' -o -name 'go.mod' -o -name 'go.sum' \) -type f -newer "$bin" -print -quit | grep -q .; then
        return 1
      fi
    elif [[ -f "$p" ]]; then
      [[ "$p" -nt "$bin" ]] && return 1
    fi
  done
  return 0
}

# Helper: build Go binary only when needed
build_go_bin() {
  local title="$1"; shift
  local out="$1"; shift
  local tags="$1"; shift
  local pkg="$1"; shift
  local arch="$($GO_BIN env GOARCH)"
  local libdir="third_party/llama.cpp/build/$arch"
  local check_paths=(cmd pkg go.mod go.sum "$libdir/libllama.a" "$libdir/libggml-cpu.a" "$libdir/libggml.a" "$libdir/libggml-base.a")
  if up_to_date "$out" "${check_paths[@]}"; then
    echo "↺ $title up to date — skipping build"
    return 0
  fi
  local cmd=("$GO_BIN" build -o "$out")
  if [[ -n "$tags" ]]; then
    cmd=("$GO_BIN" build -tags "$tags" -o "$out")
  fi
  flux_run_step "$title" "${cmd[@]}" "$pkg"
}

# Optional transcript logging (enabled by default)
if [[ "${QUICKSTART_LOG:-1}" == "1" ]]; then
  mkdir -p logs
  ts=$(date +"%Y%m%d-%H%M%S")
  qlog="logs/quickstart_${ts}.log"
  echo "▶ logging transcript to $qlog"
  exec > >(tee -a "$qlog") 2>&1
fi

start_model_server=0
# Enable WebRTC ingest by default; can be disabled via QUICKSTART_SKIP_WEBRTC=1
ENABLE_WEBRTC=1
DO_K3S_PREP=0
DO_K3S_APPLY=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --start-model-server)
      start_model_server=1
      ;;
    --webrtc)
      ENABLE_WEBRTC=1
      ;;
    --k3s-prepare)
      DO_K3S_PREP=1
      ;;
    --k3s-apply)
      DO_K3S_APPLY=1
      ;;
    --no-tests)
      RUN_TESTS=0
      ;;
    --no-redis)
      START_REDIS=0
      ;;
    --no-silero)
      ENABLE_SILERO=0
      ;;
    --energy-profile)
      ENERGY_PROFILE=${2:-}
      shift
      ;;
    --prepare-only)
      PREPARE_ONLY=1
      ;;
    --no-preflight)
      RUN_PREFLIGHT=0
      ;;
    *)
      echo "Usage: $0 [--start-model-server] [--webrtc] [--k3s-prepare] [--k3s-apply] [--no-tests] [--no-redis] [--no-silero] [--energy-profile {eco|balanced|turbo}] [--prepare-only] [--no-preflight]" >&2
      exit 1
      ;;
  esac
  shift
done

# Env overrides
if [[ "${QUICKSTART_SKIP_TESTS:-}" == "1" ]]; then RUN_TESTS=0; fi
if [[ "${QUICKSTART_SKIP_REDIS:-}" == "1" ]]; then START_REDIS=0; fi
# In prepare-only mode, do not touch Redis at all
if (( PREPARE_ONLY )); then START_REDIS=0; fi
# WebRTC enable/disable via env
if [[ "${QUICKSTART_SKIP_WEBRTC:-}" == "1" ]]; then ENABLE_WEBRTC=0; fi
if [[ "${QUICKSTART_ENABLE_WEBRTC:-}" == "1" ]]; then ENABLE_WEBRTC=1; fi
# K3s prepare via env
if [[ "${K3S_AUTO_PREP:-}" == "1" ]]; then DO_K3S_PREP=1; fi
# Silero enable via env
if [[ "${QUICKSTART_SKIP_SILERO:-}" == "1" ]]; then ENABLE_SILERO=0; fi
if [[ "${QUICKSTART_SKIP_PREFLIGHT:-}" == "1" ]]; then RUN_PREFLIGHT=0; fi

# 1) Ensure Go modules
echo "▶ go mod tidy"
$GO_BIN mod tidy

echo "▶ building fluxibri CLI (minimal, no llama tag)"
# Build a minimal CLI first so we can run install/check flows before llama.cpp is built.
if up_to_date ./fluxibri cmd pkg go.mod go.sum; then
  echo "↺ fluxibri (minimal) up to date — skipping build"
else
  $GO_BIN build -o fluxibri ./cmd/fluxibri
fi

# If WebRTC ingest is requested, ensure libopus is present on Debian/Ubuntu.
if (( ENABLE_WEBRTC )); then
  if command -v dpkg >/dev/null 2>&1 && command -v apt-get >/dev/null 2>&1; then
    missing_pkgs=()
    dpkg -s libopus0 >/dev/null 2>&1 || missing_pkgs+=(libopus0)
    dpkg -s libopus-dev >/dev/null 2>&1 || missing_pkgs+=(libopus-dev)
    if (( ${#missing_pkgs[@]} )); then
      echo "▶ installing WebRTC audio deps: ${missing_pkgs[*]}"
      if [[ $EUID -ne 0 ]]; then sudo apt-get update -y; sudo apt-get install -y "${missing_pkgs[@]}"; else apt-get update -y; apt-get install -y "${missing_pkgs[@]}"; fi
    fi
  elif command -v brew >/dev/null 2>&1; then
    if ! brew list --versions opus >/dev/null 2>&1; then
      echo "▶ installing 'opus' via Homebrew for WebRTC"
      brew install opus || true
    fi
  fi
fi

# Ensure native memvid prerequisites (qrencode/zbar) are present so the optional
# cgo encoder can run without manual package juggling.
install_memvid_prereqs

# 2) Fetch submodules when missing
echo "▶ ensuring submodules"
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
if [[ ${FETCH_LATEST_LLAMA} -eq 1 ]]; then
  echo "▶ updating submodules to latest revision"
  git submodule update --remote --recursive third_party/llama.cpp
fi

# 3) Install system prerequisites (only if checks fail)
if [[ "${QUICKSTART_SKIP_INSTALL:-0}" == "1" ]]; then
  echo "▶ skipping system prerequisite install (QUICKSTART_SKIP_INSTALL=1)"
else
  echo "▶ checking prerequisites"
  if ./fluxibri check --strict -v; then
    echo "✅ prerequisites OK — skipping install"
  else
    echo "▶ installing prerequisites (check failed)"
    ./fluxibri install --yes
    echo "▶ re-checking prerequisites"
    ./fluxibri check --strict -v || echo "⚠️  environment check still reports issues; continuing"
  fi
fi

# Early voice prerequisites + silero setup
if (( ENABLE_SILERO )); then
  set +e
  flux_run_step "Ensuring onnxruntime runtime" scripts/bootstrap/setup_onnxruntime.sh
  silero_runtime_rc=$?
  set -e
  if (( silero_runtime_rc != 0 )); then
    flux_log_warn "onnxruntime setup failed; disabling Silero VAD (falling back to energy VAD)"
    ENABLE_SILERO=0
  fi
fi

# Early voice prerequisites check (so users see it up front)
ensure_voice_ready
if (( ENABLE_SILERO )); then
  ensure_silero_ready
fi

# Apply optional energy profile early (writes .env.local)
apply_energy_profile() {
  local profile="$1"
  [[ -z "$profile" ]] && return 0
  local mode
  case "$profile" in
    eco) mode="eco" ;;
    balanced) mode="balanced" ;;
    turbo) mode="performance" ;;
    *) echo "⚠️  unknown energy profile '$profile' (use eco|balanced|turbo)" >&2; return 0 ;;
  esac
  touch .env.local
  if grep -q '^ENERGY_MODE=' .env.local; then
    sed -i "s/^ENERGY_MODE=.*/ENERGY_MODE=$mode/" .env.local
  else
    echo "ENERGY_MODE=$mode" >> .env.local
  fi
  echo "⚙️  Energy profile set to '$profile' (ENERGY_MODE=$mode) in .env.local"
}
apply_energy_profile "$ENERGY_PROFILE"

# Optionally harden Redis (system or user service). The hardening script reads
# .env/.env.local itself, so we can run it even when variables aren't exported.
if [[ "${AUTO_HARDEN_REDIS:-}" == "1" ]]; then
  scripts/harden_system_redis.sh || true
else
  echo "Apply Redis password protection from .env now (system or user service)? [y/N] "
  read -r ans || true
  case "${ans:-N}" in
    y|Y) bash scripts/harden_system_redis.sh || true ;;
    *) echo "Skipping redis hardening" ;;
  esac
fi

# 4) Install Go toolchain when missing and remember whether tests ran
if GO_BINARY="$GO_BIN" bash scripts/check_go_version.sh --strict >/dev/null 2>&1; then
  echo "Go toolchain already up to date"
else
  bash scripts/install_go_local.sh
  ran_tests=1
fi

# 5) Build llama.cpp when static libraries are missing and start Redis Stack
arch=$($GO_BIN env GOARCH)
libdir="third_party/llama.cpp/build/$arch"
stamp_file="$libdir/.build_stamp"
current_commit=$(get_llama_commit)
compiler_major=$(get_compiler_major)
stamp_commit=""
stamp_compiler=""
if [[ -f "$stamp_file" ]]; then
  read -r stamp_commit stamp_compiler <"$stamp_file"
fi
missing=0
for l in libllama.a libggml-cpu.a libggml.a libggml-base.a; do
  if [[ ! -f "$libdir/$l" ]]; then
    missing=1
    break
  fi
done
extra=()
if [[ ${FETCH_LATEST_LLAMA} -eq 1 ]]; then
  extra+=(--latest)
fi
if (( missing )); then
  echo "▶ building llama.cpp"
  scripts/setup_llama_cpp.sh --arch "$arch" "${extra[@]}"
  build_rc=$?
  if (( build_rc != 0 )); then
    flux_die "llama.cpp build failed"
  fi
  current_commit=$(get_llama_commit)
  compiler_major=$(get_compiler_major)
  record_llama_stamp "$stamp_file" "$current_commit" "$compiler_major"
  stamp_commit="$current_commit"
  stamp_compiler="$compiler_major"
else
  cmake_cache="third_party/llama.cpp/build/$arch/CMakeCache.txt"
  need_rebuild=0
  rebuild_reason=""
  if [[ ${FETCH_LATEST_LLAMA} -eq 1 ]]; then
    need_rebuild=1
    rebuild_reason="FETCH_LATEST_LLAMA=1"
  elif [[ ! -f "$cmake_cache" ]]; then
    need_rebuild=1
    rebuild_reason="CMake cache missing"
  elif [[ -n "$current_commit" && "$stamp_commit" != "$current_commit" ]]; then
    need_rebuild=1
    rebuild_reason="submodule commit changed"
  elif [[ -n "$compiler_major" && "$stamp_compiler" != "$compiler_major" ]]; then
    need_rebuild=1
    rebuild_reason="compiler version changed"
  fi

  if (( need_rebuild )); then
    echo "ℹ️  Rebuilding llama.cpp (${rebuild_reason})"
    scripts/setup_llama_cpp.sh --arch "$arch" --force "${extra[@]}"
    build_rc=$?
    if (( build_rc != 0 )); then
      flux_die "llama.cpp rebuild failed"
    fi
    current_commit=$(get_llama_commit)
    compiler_major=$(get_compiler_major)
    record_llama_stamp "$stamp_file" "$current_commit" "$compiler_major"
    stamp_commit="$current_commit"
    stamp_compiler="$compiler_major"
  else
    echo "▶ static libraries present – skipping llama.cpp build"
  fi
fi
pkgdir="third_party/llama.cpp/build/$arch/install/lib/pkgconfig"
if [[ -d $pkgdir ]]; then
  export PKG_CONFIG_PATH="$pkgdir${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
fi
mkdir -p local_env
flux_run_step_sh "Writing llama CGO flags" "$GO_BIN run ./cmd/llama_flags > local_env/llama_env.sh"
source local_env/llama_env.sh
export CGO_CFLAGS_ALLOW='-f.*'
export CGO_LDFLAGS_ALLOW='-f.*'

# Rebuild fluxibri with llama tag now that llama.cpp and pkg-config are ready (only when needed)
PKG_OK=1
if ! $PKGCONFIG_BIN --exists llama >/dev/null 2>&1; then PKG_OK=0; fi
if up_to_date ./fluxibri cmd pkg go.mod go.sum "$pkgdir/llama.pc" && (( PKG_OK == 1 )); then
  echo "↺ fluxibri (llama) up to date — skipping rebuild"
else
  echo "▶ rebuilding fluxibri CLI with -tags llama"
  CGO_ENABLED=1 $GO_BIN build -tags llama -o fluxibri ./cmd/fluxibri
fi

if check_output=$($GO_BIN run ./cmd/check_llama_env 2>&1); then
  status=0
else
  status=$?
fi
if [ $status -ne 0 ]; then
  echo "$check_output"
  if echo "$check_output" | grep -qi "undefined symbol"; then
    echo "🔄 rebuilding llama.cpp due to undefined symbols"
    scripts/setup_llama_cpp.sh --arch "$($GO_BIN env GOARCH)" --force
    $GO_BIN run ./cmd/check_llama_env || \
      echo "⚠️  environment still failing – run scripts/setup_llama_cpp.sh --arch $(go env GOARCH) --force" >&2
  else
    echo "⚠️  environment check failed – run scripts/setup_llama_cpp.sh --force" >&2
  fi
fi

if (( START_REDIS )); then
  scripts/start_redis_stack.sh
  if ! scripts/wait_for_redis.sh; then
    name="${REDIS_CONTAINER_NAME:-redis}"
    echo "❌ $name did not become healthy" >&2
    exit 1
  fi
  # Summarise which Redis path is active (container or system)
  name="${REDIS_CONTAINER_NAME:-redis}"
  host="${REDIS_HOST:-localhost}"
  port="${REDIS_PORT:-6379}"
  if docker ps --format '{{.Names}}' | grep -q "^$name$"; then
    echo "✅ Using Redis container '$name' on ${host}:${port}"
  else
    echo "✅ Using system Redis on ${host}:${port}"
  fi
  make check-prereqs
else
  echo "ℹ️  Skipping Redis start/check (requested via --no-redis)"
fi

# verify installed models
if ! ./fluxibri check --quiet; then
  echo "⛔ Prerequisites missing – downloading models…"
  ./fluxibri download-models --auto
  ./fluxibri check --quiet || exit 1
fi

# 6) Run unit tests (only when sources changed since last run)
if (( ${ran_tests:-0} == 0 )) && (( RUN_TESTS )); then
  stamp="logs/.tests_stamp"
  need_tests=1
  if [[ -f "$stamp" ]]; then
    if ! find cmd pkg proto -type f -name '*.go' -newer "$stamp" -print -quit | grep -q . && \
       ! find . -maxdepth 1 -type f \( -name 'go.mod' -o -name 'go.sum' \) -newer "$stamp" -print -quit | grep -q .; then
      need_tests=0
    fi
  fi
  if (( need_tests )); then
    default_tests=(./pkg/... ./cmd/api_server ./cmd/orchestrator ./cmd/voice_service ./cmd/worker_big ./cmd/worker_small ./cmd/worker_micro ./tests)
    tests=()
    if [[ -n "${QUICKSTART_TEST_TARGETS:-}" ]]; then
      # shellcheck disable=SC2206  # intentional word splitting for user-provided list
      tests=(${QUICKSTART_TEST_TARGETS})
    else
      tests=("${default_tests[@]}")
    fi
    flux_run_step "Running unit tests (-tags llama)" env NO_DOTENV=1 CGO_ENABLED=1 $GO_BIN test -tags llama "${tests[@]}"
    touch "$stamp"
  else
    echo "↺ sources unchanged — skipping unit tests"
  fi
else
  echo "ℹ️  Skipping unit tests (RUN_TESTS=$RUN_TESTS, ran_tests=$ran_tests)"
fi

# 7) Build binaries (only when needed)
build_go_bin "Building llama_runner" llama_runner "llama" ./cmd/llama_runner
build_go_bin "Building menu CLI" menu "llama" ./cmd/menu
# Build voice_service (gRPC bridge for voice pipeline) after llama is ready
vs_tags="llama"
if (( ENABLE_WEBRTC )); then
  vs_tags+=" webrtc"
fi
if (( ENABLE_SILERO )); then
  vs_tags+=" onnx"
fi
if (( ENABLE_SILERO )); then
  set +e
  build_go_bin "Building voice_service" voice_service "$vs_tags" ./cmd/voice_service
  build_rc=$?
  set -e
  if (( build_rc != 0 )); then
    flux_log_warn "voice_service build with Silero failed; rebuilding without Silero"
    ENABLE_SILERO=0
    vs_tags="llama"
    if (( ENABLE_WEBRTC )); then
      vs_tags+=" webrtc"
    fi
    build_go_bin "Building voice_service" voice_service "$vs_tags" ./cmd/voice_service
  fi
else
  build_go_bin "Building voice_service" voice_service "$vs_tags" ./cmd/voice_service
fi

# 8) Install dependencies
if ! command -v pre-commit >/dev/null; then
  echo "▶ installing pre-commit"
  if sudo apt install -y pre-commit; then
    :
  elif command -v pipx >/dev/null; then
    pipx install pre-commit
  else
    pip install --user --break-system-packages pre-commit
  fi
fi
pre-commit install

# 9) Environment configuration
if [[ ! -f .env ]]; then
  cp .env.example .env
fi

flux_run_step "Refreshing model env" ./fluxibri --quiet model env --download
# Ensure llama backend is explicit for services which consult env
touch .env.local
if ! grep -q '^FLUXIBRI_BACKEND=' .env.local; then
  echo 'FLUXIBRI_BACKEND=llama.cpp' >> .env.local
fi

# 10) Verify the CLI
flux_run_step "Verifying CLI help" ./fluxibri --help

# Voice prerequisites already ensured earlier; keep the function call idempotent
ensure_voice_ready
if (( ENABLE_SILERO )); then
  ensure_silero_ready
fi

# Voice pipeline preflight — prints readiness and common issues (no hard fail)
echo "▶ voice pipeline status"
if ./fluxibri voice status --json >/dev/null 2>&1; then
  ./fluxibri voice status || true
else
  echo "ℹ️  Voice status helper unavailable in this build; skip"
fi

if (( RUN_PREFLIGHT )); then
  preflight_cmd=(scripts/checks/tui_preflight.sh --skip-build)
  if [[ -n "${QUICKSTART_PREFLIGHT_FLAGS:-}" ]]; then
    # shellcheck disable=SC2206  # intentional word splitting for flags
    extra_flags=(${QUICKSTART_PREFLIGHT_FLAGS})
    preflight_cmd+=("${extra_flags[@]}")
  fi
  flux_run_step "Preparing TUI preflight" "${preflight_cmd[@]}"
else
  echo "ℹ️  Skipping TUI preflight (requested)"
fi

if (( start_model_server )); then
  echo "▶ starting model server"
  $GO_BIN run ./cmd/model_server &
fi

# Optional k3s preparation and manifest apply helpers
# Auto-enable k3s prepare on Raspberry Pi unless explicitly skipped
if [[ -z "${QUICKSTART_SKIP_K3S:-}" ]] && [[ -r /proc/device-tree/model ]] && grep -qi "raspberry pi" /proc/device-tree/model 2>/dev/null; then
  DO_K3S_PREP=1
fi
if (( DO_K3S_PREP )); then
  echo "▶ preparing k3s single-node (install + storage PVCs)"
  bash scripts/k3s/install_k3s.sh || true
  bash scripts/k3s/prepare_node.sh || true
fi
if (( DO_K3S_APPLY )); then
  echo "▶ applying k3s manifests (redis, orchestrator, worker-small, voice-service)"
  ./fluxibri install stack --mode k3s --apply --build=false --push=false || true
fi

# 11) Start the development stack (unless prepare-only)
if (( PREPARE_ONLY )); then
  echo "✅ Quickstart completed (prepare-only). TUI is ready."
  echo "   Next: run './fluxibri up' and choose Quick Up or Dev Up."
  exit 0
fi

if [[ ${RUN_SMOKE_TESTS:-0} -eq 1 ]]; then
  mkdir -p logs
  log_file="logs/fluxi.log"
  RUN_SMOKE_TESTS=0 ./fluxibri devstack --build 2>&1 | tee "$log_file" &
  devstack_pid=$!
  scripts/run_smoke_tests.sh --attach
  kill "$devstack_pid"
  wait "$devstack_pid" 2>/dev/null || true
  echo
  echo "✅ Smoke tests complete. Launch the TUI with './fluxibri up' when ready."
  exit 0
fi

echo
echo "▶ launching Fluxibri TUI (./fluxibri up)"
echo "    - Quick Up: start stack with defaults"
echo "    - Dev Up: configure settings before boot"
echo "    - Configure → Voice: set WHISPER_BIN / WHISPER_MODEL_PATH and optional VOICE_SIGNAL_ADDR"
echo "    - Configure → Environment: set PIPER_BIN / PIPER_MODEL_PATH, ENERGY_MODE, etc."
echo "    - Tools → Voice Status shows current STT/TTS readiness"
echo

./fluxibri up

echo
echo "✅ Quickstart finished. Suggested follow-ups:"
echo "  - Start voice_service (gRPC + optional WebRTC demo):"
echo "      VOICE_SIGNAL_ADDR=127.0.0.1:59100 ./voice_service"
echo "  - Bridge kiosk SDP offers through orchestrator:"
echo "      export VOICE_SIGNAL_URL=http://127.0.0.1:59100"
echo "      curl -H 'Content-Type: application/sdp' --data-binary @offer.sdp \
           http://localhost:9000/api/v1/voice/webrtc/offer > answer.sdp"
echo "  - Logs: ./fluxibri logs (or TUI → Logs)"
echo "  - Re-run quickstart with --prepare-only for unattended preparation"
