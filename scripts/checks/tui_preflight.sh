#!/usr/bin/env bash
# Preflight helper to prep Fluxibri TUI prerequisites without duplicating TUI flows
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
cd "$(flux_repo_root)"

LOG_DIR="logs"
flux_ensure_dir "$LOG_DIR"
LOG_FILE="${LOG_DIR}/tui_preflight_$(date +%Y%m%d-%H%M%S).log"
exec > >(tee -a "$LOG_FILE") 2>&1

skip_build=0
install_prereqs=0
check_env=0
skip_stack_build=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --skip-build)
      skip_build=1
      ;;
    --install-prereqs)
      install_prereqs=1
      ;;
    --check-env)
      check_env=1
      ;;
    --skip-stack-build)
      skip_stack_build=1
      ;;
    *)
      flux_die "Unknown option: $1"
      ;;
  esac
  shift
done

flux_log_info "Starting Fluxibri TUI preflight (log: $LOG_FILE)"

if (( skip_build == 0 )); then
  flux_log_info "Step 1: Building fluxibri CLI"
  CGO_ENABLED=1 go build -tags llama -o fluxibri ./cmd/fluxibri
  flux_log_info "✔ CLI build ready"
else
  flux_log_info "⚠️  Skipping CLI build (--skip-build)"
fi

if (( install_prereqs )); then
  flux_log_info "Step 2: Installing prerequisites"
  ./fluxibri install --yes
  flux_log_info "✔ Prerequisites installed"
fi

if (( check_env )); then
  flux_log_info "Step 3: Verifying environment"
  ./fluxibri check --strict -v
  flux_log_info "✔ Environment verified"
fi

if (( skip_stack_build == 0 )); then
  flux_log_info "Step 4: Building stack images"
  ./fluxibri install stack --mode docker --build --compose=false --push=false -v
  flux_log_info "✔ Stack images built"
else
  flux_log_info "⚠️  Skipping stack image build (--skip-stack-build)"
fi

# Check if builds are present
if [[ ! -x ./fluxibri ]]; then
  flux_die "fluxibri CLI not found. Run './scripts/quickstart.sh' to build it."
fi

# Check llama libs
arch="$(go env GOARCH)"
libdir="third_party/llama.cpp/build/$arch"
for lib in libllama.a libggml-cpu.a libggml.a libggml-base.a; do
  if [[ ! -f "$libdir/$lib" ]]; then
    flux_die "Llama library $lib not found in $libdir. Run './scripts/quickstart.sh' to build it."
  fi
done

# Check llama_env.sh
if [[ ! -f local_env/llama_env.sh ]]; then
  flux_die "local_env/llama_env.sh not found. Run './scripts/quickstart.sh' to generate it."
fi

# Check .env
if [[ ! -f .env ]]; then
  flux_die ".env file not found. Run './scripts/quickstart.sh' to create it."
fi

flux_log_info "All prerequisites present. TUI can start the stack."
