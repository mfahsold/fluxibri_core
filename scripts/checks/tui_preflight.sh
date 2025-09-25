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

# Preflight now only checks for artifacts; builds are handled by quickstart.sh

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

# Load environment to inspect CTX_STORE and docs path
flux_load_dotenv .env
flux_load_dotenv .env.local

flux_log_info "All prerequisites present. TUI can start the stack."

# Optional: Warm a Warp-Core index so the first TUI run is snappy when CTX_STORE=warp
store="${CTX_STORE:-}"
store="${store,,}"
if [[ "$store" == "warp" ]]; then
  doc_dir="${CTX_DOC_DIR:-context_builder/documents}"
  # Seed minimal docs if the directory is empty of .txt files
  if [[ ! -d "$doc_dir" ]] || ! find "$doc_dir" -maxdepth 1 -type f -name '*.txt' -print -quit | grep -q .; then
    flux_log_info "Seeding minimal context documents in $doc_dir"
    mkdir -p "$doc_dir"
    printf '%s\n' "Fluxibri flutters with local power." >"$doc_dir/Intro_Fluxibri.txt"
    printf '%s\n' "Keep your hummingbird's wings warm." >"$doc_dir/Usage_Tips.txt"
    printf '%s\n' "Fluxibri thrives on efficient energy." >"$doc_dir/Energy_Manifest.txt"
  fi
  flux_run_step "Building Warp-Core index (preflight warmup)" env CTX_ONESHOT=1 CTX_BUILD_WARP=1 go run ./cmd/context_builder || flux_log_warn "Warp-Core warmup failed; TUI will attempt on startup"
fi
