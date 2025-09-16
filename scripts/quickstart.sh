#!/usr/bin/env bash
# Simplified setup for Fluxibri
set -euo pipefail
ran_tests=0
GO_BIN=${GO_BINARY:-go}
PKGCONFIG_BIN=${PKG_CONFIG_BIN:-pkg-config}
cd "$(dirname "$0")/.."

start_model_server=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --start-model-server)
      start_model_server=1
      ;;
    *)
      echo "Usage: $0 [--start-model-server]" >&2
      exit 1
      ;;
  esac
  shift
done

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Silence mise warning about idiomatic version files
source "$script_dir/mise_silence.sh"

# 1) Ensure Go modules
echo "▶ go mod tidy"
$GO_BIN mod tidy

echo "▶ building fluxibri CLI"
CGO_ENABLED=1 $GO_BIN build -tags llama -o fluxibri ./cmd/fluxibri

# 2) Fetch submodules when missing
echo "▶ ensuring submodules"
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
if [[ ${FETCH_LATEST_LLAMA:-1} -eq 1 ]]; then
  echo "▶ updating submodules to latest revision"
  git submodule update --remote --recursive third_party/llama.cpp
fi

# 3) Install system prerequisites
echo "▶ installing prerequisites"
./fluxibri install --yes

# Optionally harden Redis (system or user service). The hardening script reads
# .env/.env.local itself, so we can run it even when variables aren't exported.
if [[ "${AUTO_HARDEN_REDIS:-}" == "1" ]]; then
  scripts/harden_system_redis.sh || true
else
  echo "Apply Redis password protection from .env now (system or user service)? [y/N] "
  read -r ans || true
  case "${ans:-N}" in
    y|Y) scripts/harden_system_redis.sh || true ;;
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
fi
pkgdir="third_party/llama.cpp/build/$arch/install/lib/pkgconfig"
if [[ -d $pkgdir ]]; then
  export PKG_CONFIG_PATH="$pkgdir${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
fi
mkdir -p local_env
$GO_BIN run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh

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

scripts/start_redis_stack.sh
if ! scripts/wait_for_redis.sh; then
  echo "❌ redis-stack did not become healthy" >&2
  exit 1
fi
# Summarise which Redis path is active (container or system)
name="${REDIS_CONTAINER_NAME:-redis-stack}"
host="${REDIS_HOST:-localhost}"
port="${REDIS_PORT:-6379}"
if docker ps --format '{{.Names}}' | grep -q "^$name$"; then
  echo "✅ Using Redis container '$name' on ${host}:${port}"
else
  echo "✅ Using system Redis on ${host}:${port}"
fi
make check-prereqs

# verify installed models
if ! ./fluxibri check --quiet; then
  echo "⛔ Prerequisites missing – downloading models…"
  ./fluxibri download-models --auto
  ./fluxibri check --quiet || exit 1
fi

# 6) Run unit tests
if (( ${ran_tests:-0} == 0 )); then
  NO_DOTENV=1 CGO_ENABLED=1 $GO_BIN test -tags llama ./...
fi

# 7) Build binaries
$GO_BIN build -tags llama -o llama_runner ./cmd/llama_runner

$GO_BIN build -tags llama -o menu ./cmd/menu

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

./fluxibri model env --download

# 10) Verify the CLI
./fluxibri --help

if (( start_model_server )); then
  echo "▶ starting model server"
  $GO_BIN run ./cmd/model_server &
fi

# 11) Start the development stack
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
