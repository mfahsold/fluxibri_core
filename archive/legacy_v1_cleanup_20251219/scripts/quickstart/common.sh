#!/usr/bin/env bash
# Shared helpers for the modular quickstart pipeline.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

# Global arrays for phase timing
declare -g -A QS_PHASE_START_TIMES
declare -g -a QS_PHASE_TIMINGS

qs_repo_root() {
  flux_repo_root
}

qs_stamp_path() {
  local phase="$1"
  printf '%s\n' "$(qs_repo_root)/logs/.qs_${phase}_stamp"
}

qs_phase_start() {
  local phase="$1" label="${2:-$1}"
  # Initialize arrays if needed (defensive programming)
  if [[ -z "${QS_PHASE_START_TIMES+x}" ]]; then
    declare -g -A QS_PHASE_START_TIMES=()
  fi
  if [[ -z "${QS_PHASE_TIMINGS+x}" ]]; then
    declare -g -a QS_PHASE_TIMINGS=()
  fi
  # Record start time for this phase
  QS_PHASE_START_TIMES["$phase"]=$(date +%s)
  flux_log_info "▶ ${label}"
}

qs_phase_end() {
  local phase="$1" label="${2:-$1}"
  # Initialize arrays if needed
  if [[ -z "${QS_PHASE_START_TIMES+x}" ]]; then
    declare -g -A QS_PHASE_START_TIMES=()
  fi
  if [[ -z "${QS_PHASE_TIMINGS+x}" ]]; then
    declare -g -a QS_PHASE_TIMINGS=()
  fi
  
  local start_time="${QS_PHASE_START_TIMES[$phase]:-$(date +%s)}"
  local end_time; end_time=$(date +%s)
  local duration=$((end_time - start_time))
  
  # Record timing for this phase
  QS_PHASE_TIMINGS+=("${label}:${duration}s")
  
  if (( duration < 1 )); then
    flux_log_info "   ✅ done in <1s"
  else
    flux_log_info "   ✅ done in ${duration}s"
  fi
}

qs_phase_skip() {
  local phase="$1" reason="${2:-already satisfied}" label="${3:-$1}"
  # Record skip with 0s duration (initialize array if needed)
  if [[ -z "${QS_PHASE_TIMINGS+x}" ]]; then
    declare -g -a QS_PHASE_TIMINGS=()
  fi
  QS_PHASE_TIMINGS+=("${label}:0s (skipped)")
  flux_log_info "↺ ${label} (${reason})"
}

# Alias for qs_phase_end (used by newer quickstart scripts)
qs_phase_complete() {
  qs_phase_end "$@"
}

# Print timing summary at end of quickstart
qs_print_timing_summary() {
  # Initialize array if needed
  if [[ -z "${QS_PHASE_TIMINGS+x}" ]]; then
    declare -g -a QS_PHASE_TIMINGS=()
  fi
  
  if (( ${#QS_PHASE_TIMINGS[@]} > 0 )); then
    flux_log_info ""
    flux_log_info "📊 Phase Timings:"
    local total_time=0
    for timing in "${QS_PHASE_TIMINGS[@]}"; do
      flux_log_info "   ${timing}"
      # Extract duration for total (if not skipped)
      if [[ "$timing" =~ :([0-9]+)s ]]; then
        total_time=$((total_time + BASH_REMATCH[1]))
      fi
    done
    flux_log_info "   ────────────────"
    flux_log_info "   Total: ${total_time}s"
  fi
}

qs_sources_changed_since_stamp() {
  local stamp="$1"; shift
  [[ ! -f "$stamp" ]] && return 0
  local path
  for path in "$@"; do
    if [[ -d "$path" ]]; then
      if find "$path" -type f -newer "$stamp" -print -quit | grep -q .; then
        return 0
      fi
    elif [[ -f "$path" ]]; then
      [[ "$path" -nt "$stamp" ]] && return 0
    else
      continue
    fi
  done
  return 1
}

qs_timeout_cmd() {
  local seconds="$1"; shift
  if command -v timeout >/dev/null 2>&1; then
    timeout "$seconds" "$@"
  else
    "$@"
  fi
}

qs_go_bin() {
  printf '%s\n' "${GO_BINARY:-go}"
}

qs_collect_build_tags() {
  if [[ -n "${QS_BUILD_TAGS_CACHE:-}" ]]; then
    printf '%s\n' "$QS_BUILD_TAGS_CACHE"
    return 0
  fi
  local go_bin tags
  go_bin="$(qs_go_bin)"
  
  # Check if llama.cpp libraries are available before trying to run Go tools that depend on them
  if ! qs_llama_libraries_ready; then
    # Return basic tags if llama libraries not ready - this allows basic builds to continue
    QS_BUILD_TAGS_CACHE=""
    printf '%s\n' "$QS_BUILD_TAGS_CACHE"
    return 0
  fi
  
  # If libraries are ready but binary is missing, return default llama tag for builds
  if ! qs_fluxibri_binary_ready; then
    QS_BUILD_TAGS_CACHE="llama"
    printf '%s\n' "$QS_BUILD_TAGS_CACHE"
    return 0
  fi
  
  if ! tags=$("$go_bin" run ./cmd/build_tags); then
    return 1
  fi
  QS_BUILD_TAGS_CACHE="$tags"
  printf '%s\n' "$QS_BUILD_TAGS_CACHE"
}

qs_prepare_go_run_flux_cmd() {
  local go_bin
  go_bin="$(qs_go_bin)"
  QS_GO_RUN_FLUX_CMD=()
  QS_GO_RUN_FLUX_CMD+=("$go_bin" "run")
  if tags="$(qs_collect_build_tags)"; then
    if [[ -n "$tags" ]]; then
      QS_GO_RUN_FLUX_CMD+=(-tags "$tags")
    fi
  else
    flux_log_warn "Unable to collect build tags; continuing without dynamic tags"
  fi
  QS_GO_RUN_FLUX_CMD+=(./cmd/fluxibri)
}

qs_up_to_date() {
  local bin="$1"; shift || true
  [[ -x "$bin" ]] || return 1
  local candidate
  for candidate in "$@"; do
    if [[ -d "$candidate" ]]; then
      if find "$candidate" -type f \( -name '*.go' -o -name 'go.mod' -o -name 'go.sum' \) -newer "$bin" -print -quit | grep -q .; then
        return 1
      fi
    elif [[ -f "$candidate" ]]; then
      [[ "$candidate" -nt "$bin" ]] && return 1
    else
      continue
    fi
  done
  return 0
}

qs_build_go_bin() {
  local title="$1"; shift
  local out="$1"; shift
  local tags="$1"; shift
  local pkg="$1"; shift
  local go_bin
  go_bin="$(qs_go_bin)"
  local cmd=("$go_bin" build -o "$out")
  if [[ -n "$tags" ]]; then
    cmd=("$go_bin" build -tags "$tags" -o "$out")
  fi
  flux_run_step "$title" "${cmd[@]}" "$pkg"
}

# Check whether llama.cpp libraries are present for the host arch.
# Returns 0 when ready, 1 otherwise.
qs_llama_libraries_ready() {
  local root="$(qs_repo_root)"
  [[ -f "$root/config/env/llama_env.sh" ]] || return 1
  local go_bin arch libdir lib
  go_bin="$(qs_go_bin)"
  arch="$($go_bin env GOARCH 2>/dev/null || echo '')"
  [[ -n "$arch" ]] || return 1
  libdir="$root/third_party/llama.cpp/build/$arch"
  for lib in libllama.a libggml-cpu.a libggml.a libggml-base.a; do
    [[ -f "$libdir/$lib" ]] || return 1
  done
  return 0
}

# Check whether fluxibri binary exists and is executable.
# Returns 0 when ready, 1 otherwise.
qs_fluxibri_binary_ready() {
  local root="$(qs_repo_root)"
  [[ -x "$root/fluxibri" ]] || return 1
  return 0
}

# Check whether llama artifacts are present for the host arch and the CLI exists.
# Returns 0 when ready, 1 otherwise.
qs_llama_artifacts_ready() {
  qs_llama_libraries_ready && qs_fluxibri_binary_ready
}

# Centralized intelligent Go build for tools that may depend on llama.cpp
# Returns 0 on success, 1 if llama.cpp needed but not ready, 2 on build failure
# Usage: qs_go_build_smart [-o output] [-tags tags] ./cmd/toolname
qs_go_build_smart() {
  local output_file="" build_tags="" cmd_path="" go_bin
  local -a args=()
  
  # Parse arguments
  while [[ $# -gt 0 ]]; do
    case $1 in
      -o)
        output_file="$2"
        args+=("-o" "$2")
        shift 2
        ;;
      -tags)
        build_tags="$2"
        args+=("-tags" "$2")
        shift 2
        ;;
      ./cmd/*)
        cmd_path="$1"
        args+=("$1")
        shift
        ;;
      *)
        args+=("$1")
        shift
        ;;
    esac
  done
  
  # Detect if this command needs llama.cpp (based on build tags or command name)
  local needs_llama=0
  if [[ "$build_tags" == *"llama"* ]] || 
     [[ "$cmd_path" == *"check_llama_env"* ]] || 
     [[ "$cmd_path" == *"fluxibri"* ]] || 
     [[ "$cmd_path" == *"llama_flags"* ]]; then
    needs_llama=1
  fi
  
  # If llama.cpp is needed but libraries not ready, skip gracefully
  if (( needs_llama )) && ! qs_llama_libraries_ready; then
    if [[ -n "$output_file" ]]; then
      flux_log_warn "Skipping build of $output_file: llama.cpp libraries not ready"
    else
      flux_log_warn "Skipping build of $cmd_path: llama.cpp libraries not ready"
    fi
    return 1
  fi
  
  # Build the tool
  go_bin="$(qs_go_bin)"
  GOTOOLCHAIN=auto "$go_bin" build "${args[@]}"
}

# Dev-only: Start a local phi-mini embed HTTP stub when CTX_STORE=warp and no endpoint is set.
# Sets QS_PHI_STUB_PID and exports PHI_MINI_ENDPOINT/WARP_EMBED_ENDPOINT on success.
# Note: Internal system communication should use gRPC; this HTTP stub is limited to local dev.
qs_maybe_start_phi_stub() {
  # If a gRPC embedding address is configured, do not start the HTTP stub
  if [[ -n "${EMBED_GRPC_ADDR:-}" ]]; then
    return 0
  fi
  local store="${CTX_STORE:-}"
  store="${store,,}"
  local disable="${PHI_MINI_STUB_DISABLE:-}"
  disable="${disable,,}"
  if [[ "$disable" == "1" || "$disable" == "true" ]]; then
    if [[ -n "${PHI_MINI_ENDPOINT:-}" ]]; then
      export WARP_EMBED_ENDPOINT="${WARP_EMBED_ENDPOINT:-$PHI_MINI_ENDPOINT}"
    fi
    return 0
  fi
  if [[ "$store" != "warp" ]]; then
    if [[ -n "${PHI_MINI_ENDPOINT:-}" ]]; then
      export WARP_EMBED_ENDPOINT="${WARP_EMBED_ENDPOINT:-$PHI_MINI_ENDPOINT}"
    fi
    return 0
  fi
  if [[ -n "${PHI_MINI_ENDPOINT:-}" ]]; then
    export WARP_EMBED_ENDPOINT="${WARP_EMBED_ENDPOINT:-$PHI_MINI_ENDPOINT}"
    return 0
  fi

  local port="${PHI_MINI_STUB_PORT:-8123}"
  if ! flux_port_is_free "$port"; then
    port="$(flux_find_free_port)"
  fi
  if [[ -z "$port" ]]; then
    flux_log_warn "Unable to determine a free port for phi-mini stub"
    return 0
  fi

  local addr="http://127.0.0.1:${port}"
  local root="$(qs_repo_root)"
  flux_ensure_dir "$root/logs"
  local stub_log="$root/logs/phi_mini_stub_$(date +%Y%m%d-%H%M%S).log"
  flux_log_info "Starting phi-mini stub on ${addr} (log: ${stub_log})"
  (
    cd "$root"
    go run ./cmd/phi_mini_embed_server --addr ":${port}"
  ) >"${stub_log}" 2>&1 &
  QS_PHI_STUB_PID=$!

  if ! flux_wait_for_http "${addr}/healthz" 15; then
    flux_log_warn "phi-mini stub failed to start (see ${stub_log})"
    qs_cleanup_phi_stub || true
    return 0
  fi

  export PHI_MINI_ENDPOINT="$addr"
  export WARP_EMBED_ENDPOINT="${WARP_EMBED_ENDPOINT:-$addr}"
  flux_log_info "Using phi-mini stub at ${addr}"
  return 0
}

qs_cleanup_phi_stub() {
  if [[ -n "${QS_PHI_STUB_PID:-}" ]]; then
    if kill -0 "$QS_PHI_STUB_PID" >/dev/null 2>&1; then
      kill "$QS_PHI_STUB_PID" >/dev/null 2>&1 || true
    fi
    wait "$QS_PHI_STUB_PID" 2>/dev/null || true
    unset QS_PHI_STUB_PID
  fi
}
