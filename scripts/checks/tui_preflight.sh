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

if [[ $# -gt 0 ]]; then
  case "$1" in
    -h|--help)
      cat <<'EOF'
Usage: scripts/checks/tui_preflight.sh

Verifies that required build artefacts exist before launching the Fluxibri TUI.
Run './scripts/quickstart.sh --build-only' to (re)build artefacts when checks fail.
EOF
      exit 0
      ;;
    *)
      flux_die "Unknown option: $1"
      ;;
  esac
fi

flux_log_info "Starting Fluxibri TUI preflight (log: $LOG_FILE)"

# Preflight only verifies artefacts; provisioning stays in quickstart.sh

# Optional phi-mini stub for warp store warmup
phi_stub_pid=""
cleanup_stub() {
  if [[ -n "${phi_stub_pid:-}" ]]; then
    if kill -0 "$phi_stub_pid" >/dev/null 2>&1; then
      kill "$phi_stub_pid" >/dev/null 2>&1 || true
    fi
    wait "$phi_stub_pid" 2>/dev/null || true
    phi_stub_pid=""
  fi
}
trap cleanup_stub EXIT

# Check if builds are present
if [[ ! -x ./fluxibri ]]; then
  flux_die "fluxibri CLI not found. Run './scripts/quickstart.sh --build-only' to rebuild the binary."
fi

# Check llama libs
arch="$(go env GOARCH)"
libdir="third_party/llama.cpp/build/$arch"
for lib in libllama.a libggml-cpu.a libggml.a libggml-base.a; do
  if [[ ! -f "$libdir/$lib" ]]; then
    flux_die "Llama library $lib not found in $libdir. Run './scripts/quickstart.sh --build-only' to rebuild llama.cpp."
  fi
done

# Check llama_env.sh
if [[ ! -f local_env/llama_env.sh ]]; then
  flux_die "local_env/llama_env.sh not found. Run './scripts/quickstart.sh --build-only' to regenerate CGO flags."
fi

# Check .env
if [[ ! -f .env ]]; then
  flux_die ".env file not found. Run './scripts/quickstart.sh --prepare-only' to copy defaults."
fi

# Load environment to inspect CTX_STORE and docs path
flux_load_dotenv .env
flux_load_dotenv .env.local

# Security nudge: highlight missing Redis password like the HF token check
if [[ -z "${REDIS_PASSWORD:-}" ]]; then
  flux_log_warn "REDIS_PASSWORD is unset; the local Redis will run without authentication. Set REDIS_PASSWORD in .env to secure your dev stack."
fi

maybe_start_phi_stub() {
  local store="${CTX_STORE:-}"
  store="${store,,}"
  local disable="${PHI_MINI_STUB_DISABLE:-}"
  disable="${disable,,}"
  if [[ "$disable" == "1" || "$disable" == "true" ]]; then
    if [[ -n "${PHI_MINI_ENDPOINT:-}" ]]; then
      export WARP_EMBED_ENDPOINT="${WARP_EMBED_ENDPOINT:-$PHI_MINI_ENDPOINT}"
    fi
    return
  fi
  if [[ "$store" != "warp" ]]; then
    if [[ -n "${PHI_MINI_ENDPOINT:-}" ]]; then
      export WARP_EMBED_ENDPOINT="${WARP_EMBED_ENDPOINT:-$PHI_MINI_ENDPOINT}"
    fi
    return
  fi
  if [[ -n "${PHI_MINI_ENDPOINT:-}" ]]; then
    export WARP_EMBED_ENDPOINT="${WARP_EMBED_ENDPOINT:-$PHI_MINI_ENDPOINT}"
    return
  fi
  local port="${PHI_MINI_STUB_PORT:-8123}"
  if ! flux_port_is_free "$port"; then
    port="$(flux_find_free_port)"
  fi
  if [[ -z "$port" ]]; then
    flux_log_warn "Unable to determine free port for phi-mini stub"
    return
  fi
  local addr="http://127.0.0.1:${port}"
  local stub_log="logs/phi_mini_stub_preflight_$(date +%Y%m%d-%H%M%S).log"
  flux_log_info "Starting phi-mini stub on ${addr} (log: ${stub_log})"
  go run ./cmd/phi_mini_embed_server --addr ":${port}" >"${stub_log}" 2>&1 &
  phi_stub_pid=$!
  if ! flux_wait_for_http "${addr}/healthz" 15; then
    flux_log_warn "phi-mini stub failed to respond (see ${stub_log})"
    cleanup_stub
    return
  fi
  export PHI_MINI_ENDPOINT="$addr"
  export WARP_EMBED_ENDPOINT="${WARP_EMBED_ENDPOINT:-$addr}"
  flux_log_info "Using phi-mini stub at ${addr}"
}

maybe_start_phi_stub

flux_log_info "All prerequisites present. Launch './fluxibri up' to start the stack."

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
  # Only enable embedding if an embed endpoint is reachable. Respect
  # WARP_EMBED_ENDPOINT when set; otherwise skip embedding in preflight
  # to avoid noisy connection-refused logs on fresh setups.
  embed_ep="${WARP_EMBED_ENDPOINT:-${PHI_MINI_ENDPOINT:-}}"
  if [[ -n "$embed_ep" ]]; then
    embed_ok=0
    if curl -fsS --max-time 2 "$embed_ep/healthz" >/dev/null 2>&1 || \
       curl -fsS --max-time 2 "$embed_ep/health" >/dev/null 2>&1; then
      embed_ok=1
    else
      payload='{"text":"ping"}'
      if curl -fsS --max-time 2 -H 'Content-Type: application/json' \
        -d "$payload" "$embed_ep/embed" >/dev/null 2>&1; then
        embed_ok=1
      fi
    fi
    if (( embed_ok )); then
      flux_run_step "Building Warp-Core index (preflight warmup)" env CTX_ONESHOT=1 CTX_BUILD_WARP=1 go run ./cmd/context_builder || flux_log_warn "Warp-Core warmup failed; TUI will attempt on startup"
    else
      flux_log_warn "Warp embed endpoint unreachable ($embed_ep); warming index without embedding"
      flux_run_step "Building context index (no embed)" env CTX_ONESHOT=1 go run ./cmd/context_builder || flux_log_warn "Context warmup failed; TUI will attempt on startup"
    fi
  else
    flux_log_info "No WARP_EMBED_ENDPOINT set; warming context index without embedding"
    flux_run_step "Building context index (no embed)" env CTX_ONESHOT=1 go run ./cmd/context_builder || flux_log_warn "Context warmup failed; TUI will attempt on startup"
  fi
fi
