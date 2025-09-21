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

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
flux_silence_mise

GO_BIN=${GO_BINARY:-go}
PKGCONFIG_BIN=${PKG_CONFIG_BIN:-pkg-config}
cd "$(flux_repo_root)"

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
ENABLE_WEBRTC=0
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
    --energy-profile)
      ENERGY_PROFILE=${2:-}
      shift
      ;;
    --prepare-only)
      PREPARE_ONLY=1
      ;;
    *)
      echo "Usage: $0 [--start-model-server] [--webrtc] [--k3s-prepare] [--k3s-apply] [--no-tests] [--no-redis] [--energy-profile {eco|balanced|turbo}] [--prepare-only]" >&2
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
  fi
fi

# 2) Fetch submodules when missing
echo "▶ ensuring submodules"
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
if [[ ${FETCH_LATEST_LLAMA:-1} -eq 1 ]]; then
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
missing=0
for l in libllama.a libggml-cpu.a libggml.a libggml-base.a; do
  if [[ ! -f "$libdir/$l" ]]; then
    missing=1
    break
  fi
done
extra=()
if [[ ${FETCH_LATEST_LLAMA:-1} -eq 1 ]]; then
  extra+=(--latest)
fi
if (( missing )); then
  echo "▶ building llama.cpp"
  scripts/setup_llama_cpp.sh --arch "$arch" "${extra[@]}"
else
  echo "▶ static libraries present – skipping llama.cpp build"
  # Detect GCC/CMake toolchain mismatch that causes LTO link failures.
  # Prefer the actual compiler driver used by CGO on amd64 (x86_64-linux-gnu-gcc)
  # and fall back to gcc. If no CMake cache exists, rebuild to avoid stale
  # prebuilt archives compiled with a different LTO plugin.
  cmake_cache="third_party/llama.cpp/build/$arch/CMakeCache.txt"
  cc_bin="$(command -v x86_64-linux-gnu-gcc || command -v gcc || true)"
  if [[ ! -f "$cmake_cache" ]]; then
    echo "ℹ️  No CMake cache found for llama.cpp — rebuilding to ensure toolchain match"
    scripts/setup_llama_cpp.sh --arch "$arch" --force "${extra[@]}"
  else
    if [[ -n "$cc_bin" ]]; then
      cur_gcc=$("$cc_bin" -dumpfullversion 2>/dev/null || "$cc_bin" -dumpversion 2>/dev/null || echo "")
      cur_major=${cur_gcc%%.*}
      built_ver=$(awk -F= '/^CMAKE_C_COMPILER_VERSION:/{print $2}' "$cmake_cache" | tr -d '\r')
      built_major=${built_ver%%.*}
      if [[ -z "$built_ver" ]]; then
        echo "ℹ️  CMake cache lacks CMAKE_C_COMPILER_VERSION — rebuilding llama.cpp to avoid LTO mismatch"
        scripts/setup_llama_cpp.sh --arch "$arch" --force "${extra[@]}"
      elif [[ -n "$cur_major" && -n "$built_major" && "$cur_major" != "$built_major" ]]; then
        echo "ℹ️  C compiler major changed (built=$built_ver, current=$cur_gcc) — rebuilding llama.cpp to avoid LTO mismatch"
        scripts/setup_llama_cpp.sh --arch "$arch" --force "${extra[@]}"
      fi
    fi
  fi
fi
pkgdir="third_party/llama.cpp/build/$arch/install/lib/pkgconfig"
if [[ -d $pkgdir ]]; then
  export PKG_CONFIG_PATH="$pkgdir${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
fi
mkdir -p local_env
flux_run_step_sh "Writing llama CGO flags" "$GO_BIN run ./cmd/llama_flags > local_env/llama_env.sh"
source local_env/llama_env.sh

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
    flux_run_step "Running unit tests (-tags llama)" env NO_DOTENV=1 CGO_ENABLED=1 $GO_BIN test -tags llama ./...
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
  vs_tags+=" ,webrtc"
fi
build_go_bin "Building voice_service" voice_service "$vs_tags" ./cmd/voice_service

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

# 10) Verify the CLI
flux_run_step "Verifying CLI help" ./fluxibri --help

# Voice prerequisites (optional guided setup)
ensure_voice_ready() {
  local bin="${WHISPER_BIN:-}"
  local model="${WHISPER_MODEL_PATH:-}"
  local need=0
  [[ -z "$bin" || ! -x "$bin" ]] && need=1
  [[ -z "$model" || ! -f "$model" ]] && need=1
  if (( need )); then
    echo "⚠️  Voice prerequisites missing (WHISPER_BIN/WHISPER_MODEL_PATH)."
    if [[ "${QUICKSTART_SETUP_VOICE:-0}" == "1" ]]; then
      scripts/bootstrap/setup_whisper_mini.sh || true
    else
      echo -n "Install Whisper Mini now (binary + small model)? [y/N] "
      read -r ans || true
      case "${ans:-N}" in
        y|Y) scripts/bootstrap/setup_whisper_mini.sh || true ;;
        *) echo "Skipping voice setup (see docs/technical/guides/Whisper_Mini_Setup.md)" ;;
      esac
    fi
    # Load env updated by the helper for subsequent status step
    flux_load_dotenv .env.local
  fi
}
ensure_voice_ready

# Voice pipeline preflight — prints readiness and common issues (no hard fail)
echo "▶ voice pipeline status"
if ./fluxibri voice status --json >/dev/null 2>&1; then
  ./fluxibri voice status || true
else
  echo "ℹ️  Voice status helper unavailable in this build; skip"
fi

if (( start_model_server )); then
  echo "▶ starting model server"
  $GO_BIN run ./cmd/model_server &
fi

# Optional k3s preparation and manifest apply helpers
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
mkdir -p logs
log_file="logs/fluxi.log"
if [[ ${RUN_SMOKE_TESTS:-0} -eq 1 ]]; then
  RUN_SMOKE_TESTS=0 ./fluxibri devstack --build 2>&1 | tee "$log_file" &
  devstack_pid=$!
  scripts/run_smoke_tests.sh --attach
  kill "$devstack_pid"
  wait "$devstack_pid" 2>/dev/null || true
else
  ./fluxibri devstack --build 2>&1 | tee "$log_file"
fi
