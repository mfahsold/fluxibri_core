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

flux_log_info "Starting Fluxibri TUI preflight (log: $LOG_FILE)"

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
