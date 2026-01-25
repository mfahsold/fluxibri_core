#!/usr/bin/env bash
# Fluxibri quickstart orchestrator – coordinates modular phases.
set -Eeuo pipefail

# Track the current phase for better error messages
current_phase="init"
log_file=""

# ══════════════════════════════════════════════════════════════════════════════
# Sudo Management (IDEMPOTENT)
# ══════════════════════════════════════════════════════════════════════════════
# Request sudo access ONCE at the start if system packages may need installation.
# This is cached for 5 minutes by sudo, avoiding repeated password prompts.
# Skip if:
#   - Running as root (EUID == 0)
#   - QUICKSTART_NO_SUDO=1 set (user opts out of system package installation)
#   - All required tools already installed (idempotent check)
# ══════════════════════════════════════════════════════════════════════════════

SUDO_CACHED=0

qs_ensure_sudo_cached() {
  # Skip if already cached or not needed
  (( SUDO_CACHED )) && return 0
  
  # Skip if running as root
  (( EUID == 0 )) && { SUDO_CACHED=1; return 0; }
  
  # Skip if user explicitly disabled sudo
  [[ "${QUICKSTART_NO_SUDO:-0}" == "1" ]] && {
    flux_log_debug "Sudo disabled via QUICKSTART_NO_SUDO=1"
    return 0
  }
  
  # Check if sudo is available
  if ! command -v sudo >/dev/null 2>&1; then
    flux_log_warn "sudo not available; system package installation may fail"
    return 0
  fi
  
  # Validate sudo with a quick -v (renews timestamp without running a command)
  flux_log_info "🔐 Requesting sudo access for system package installation (cached for 5 min)..."
  if sudo -v; then
    SUDO_CACHED=1
    flux_log_info "✅ Sudo access granted"
    return 0
  else
    flux_log_warn "⚠️  Sudo validation failed; system package installation may fail"
    return 1
  fi
}

qs_fail_summary() {
  local phase="${current_phase:-unknown}"
  local hint=""
  if [[ -n "$log_file" ]]; then
    hint="(log: $log_file)"
  fi
  case "$phase" in
    init)
      flux_log_error "Quickstart failed during initialization ${hint}"
      ;;
    prepare)
      flux_log_error "Quickstart failed in prepare phase ${hint}"
      flux_log_info "Try: ./fluxibri install --yes; then re-run scripts/quickstart.sh"
      ;;
    build)
      flux_log_error "Quickstart failed in build phase ${hint}"
      flux_log_info "Try: scripts/quickstart/build.sh --force --install-prereqs; then re-run quickstart"
      ;;
    preflight)
      flux_log_error "Quickstart failed in preflight phase ${hint}"
      flux_log_info "Try: scripts/checks/tui_preflight.sh; follow hints, then re-run quickstart"
      ;;
    quick-tests)
      flux_log_error "Quickstart failed in quick tests ${hint}"
      flux_log_info "Try: scripts/quickstart/test_quick.sh --force --timeout ${QUICKSTART_TEST_TIMEOUT:-900}"
      ;;
    smoke-tests)
      flux_log_error "Quickstart failed in smoke tests ${hint}"
      flux_log_info "Try: scripts/quickstart/test_smoke.sh --force --timeout ${QUICKSTART_SMOKE_TIMEOUT:-1800}"
      ;;
    launch)
      flux_log_error "Quickstart failed while launching the TUI ${hint}"
      flux_log_info "Try: ./fluxibri up --preflight; then ./fluxibri up"
      ;;
    *)
      flux_log_error "Quickstart failed (${phase}) ${hint}"
      ;;
  esac
}

trap 'echo "❌ ${BASH_SOURCE[0]}:${LINENO}: ${BASH_COMMAND}" >&2; qs_fail_summary' ERR

bootstrap_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
qs_dir="$bootstrap_dir/../quickstart"

# shellcheck disable=SC1091
source "$qs_dir/common.sh"

# Auto-build llama.cpp if missing (used by multiple functions)
# ARCHIVED (October 2025): Only triggered for llama.cpp backend (CGO workers)
# HTTP-only mode (localai/ollama) skips this entirely for faster startup
auto_build_llama_if_needed() {
  # In HTTP-only mode, llama.cpp artifacts are NOT needed
  local backend="${FLUXIBRI_BACKEND:-localai}"
  if [[ "$backend" != "llama.cpp" ]]; then
    flux_log_debug "HTTP-only backend ($backend) - skipping llama.cpp build"
    return 0
  fi
  
  if qs_llama_artifacts_ready; then
    return 0  # Already ready
  fi
  
  flux_log_info "🔧 CGO llama.cpp backend enabled - auto-building missing libraries..."
  if ! "$qs_dir/../bootstrap/setup_llama_cpp.sh" --force; then
    flux_log_error "Failed to auto-build llama.cpp libraries"
    return 1
  fi
  
  if ! qs_llama_artifacts_ready; then
    flux_log_error "llama.cpp auto-build completed but artifacts still not ready"
    return 1
  fi
  
  flux_log_info "✅ llama.cpp libraries built successfully"
  return 0
}

# Ensure HOME and cache roots are defined for child tools (docker/buildx, bake)
if [[ -z "${HOME:-}" ]]; then
  if h=$(getent passwd "$(id -u)" 2>/dev/null | cut -d: -f6); then
    export HOME="$h"
  else
    export HOME="$(cd ~ 2>/dev/null || echo /tmp)"
  fi
fi
# Prefer a repo-local cache root when XDG_CACHE_HOME is unset (helps CI/containers)
if [[ -z "${XDG_CACHE_HOME:-}" ]]; then
  export XDG_CACHE_HOME="$(qs_repo_root)/.cache"
fi
# Ask buildx/bake to write local caches so subsequent runs avoid importer warnings
export CACHE_LOCAL="${CACHE_LOCAL:-1}"

flux_silence_mise

preflight_pid=""
preflight_spawned=0

# Detect and apply architecture-specific defaults for the current run.
# Centralizes host/target decisions so all quickstart phases behave consistently.
qs_detect_host_arch() {
  local go_bin
  go_bin="$(qs_go_bin)"
  # Prefer Go’s view to match build tags; fall back to uname -m
  if arch="$($go_bin env GOARCH 2>/dev/null)" && [[ -n "$arch" ]]; then
    printf '%s' "$arch"
    return 0
  fi
  case "$(uname -m)" in
    x86_64)  printf 'amd64' ;;
    aarch64|arm64) printf 'arm64' ;;
    *) printf 'amd64' ;;
  esac
}

qs_detect_arm_baseline() {
  # Derive a safe ARM baseline; prefer dotprod when available.
  local flags
  flags="$(grep -m1 -i '^flags' /proc/cpuinfo 2>/dev/null || true)"
  # default baseline
  local base="armv8-a"
  # dot product (ARMv8.2-A)
  if grep -qiE '\b(asimddp|dotprod)\b' <<<"$flags"; then
    base="armv8.2-a+dotprod"
  fi
  # optional i8mm extension when present
  if grep -qiE '\bi8mm\b' <<<"$flags"; then
    base="${base}+i8mm"
  fi
  printf '%s' "$base"
}

qs_apply_arch_profile() {
  local host arch_platforms lto default_base backend
  host="$(qs_detect_host_arch)"
  arch_platforms="linux/${host}"
  export QUICKSTART_HOST_ARCH="$host"
  # Default platform list used by image builds unless explicitly overridden
  : "${QUICKSTART_STACK_PLATFORMS:=$arch_platforms}"
  export QUICKSTART_STACK_PLATFORMS

  # Only apply CGO-specific flags if using llama.cpp backend
  backend="${FLUXIBRI_BACKEND:-localai}"
  if [[ "$backend" == "llama.cpp" ]]; then
    case "$host" in
      arm64)
        # LTO safety: disable by default on ARM; user can override LLAMA_LTO
        if [[ -z "${LLAMA_LTO:-}" ]]; then
          export LLAMA_LTO=0
        fi
        # Choose a conservative-but-fast baseline unless overridden
        if [[ -z "${LLAMA_ARM_BASELINE:-}" ]]; then
          default_base="$(qs_detect_arm_baseline)"
          export LLAMA_ARM_BASELINE="$default_base"
        fi
        ;;
      amd64)
        # Keep upstream defaults on x86_64; allow opt-in LTO
        : "${LLAMA_LTO:=1}"
        export LLAMA_LTO
        ;;
    esac

    # Force conservative build for stability diagnostics
    if [[ "${LLAMA_NO_OPTIMIZATIONS:-0}" -eq 1 ]]; then
      flux_log_warn "Applying conservative build flags for stability (LLAMA_NO_OPTIMIZATIONS=1)"
      export GGML_NO_ACCEL=1
      export LLAMA_NO_K_QUANTS=1
    fi

    # Short log summary for transparency
    local msg=("Arch profile: host=$host" "platforms=$QUICKSTART_STACK_PLATFORMS")
    if [[ "$host" == "arm64" ]]; then
      msg+=("llama_baseline=${LLAMA_ARM_BASELINE:-unset}" "lto=${LLAMA_LTO:-0}")
    else
      msg+=("lto=${LLAMA_LTO:-1}")
    fi
    flux_log_info "${msg[*]}"
  else
    # HTTP-only mode: minimal arch logging (no CGO-specific flags)
    flux_log_info "Arch profile: host=$host (HTTP-only backend, no CGO flags)"
  fi

  # Use all CPUs for builds when MAKE_JOBS or CMAKE_BUILD_PARALLEL_LEVEL are unset or zero
  # (applies to both CGO and HTTP-only modes - needed for Go/Docker builds)
  local n_proc
  if command -v nproc >/dev/null 2>&1; then
    n_proc=$(nproc)
  else
    n_proc=1
  fi
  if [[ -z "${MAKE_JOBS:-}" ]] || ! [[ "${MAKE_JOBS}" =~ ^[0-9]+$ ]] || [[ "$MAKE_JOBS" -le 0 ]]; then
    export MAKE_JOBS=$n_proc
  fi
  if [[ -z "${CMAKE_BUILD_PARALLEL_LEVEL:-}" ]] || ! [[ "${CMAKE_BUILD_PARALLEL_LEVEL}" =~ ^[0-9]+$ ]] || [[ "$CMAKE_BUILD_PARALLEL_LEVEL" -le 0 ]]; then
    export CMAKE_BUILD_PARALLEL_LEVEL=$n_proc
  fi
}

# Apply the architecture profile before any phase spawns builds or checks.
qs_apply_arch_profile

trap qs_cleanup_phi_stub EXIT

qs_detect_gpu_vendor() {
  if [[ -d /sys/class/kgsl/kgsl-3d0 ]]; then
    printf 'adreno'
    return 0
  fi
  if command -v nvidia-smi >/dev/null 2>&1; then
    printf 'nvidia'
    return 0
  fi
  if command -v rocm-smi >/dev/null 2>&1 || command -v amd-smi >/dev/null 2>&1; then
    printf 'amd'
    return 0
  fi
  if command -v lspci >/dev/null 2>&1; then
    local info
    info=$(lspci -nn | grep -Ei '3d|display|vga' || true)
    if grep -qi nvidia <<<"$info"; then
      printf 'nvidia'
      return 0
    fi
    if grep -qiE 'amd|ati' <<<"$info"; then
      printf 'amd'
      return 0
    fi
    if grep -qiE 'qualcomm|adreno' <<<"$info"; then
      printf 'adreno'
      return 0
    fi
  fi
  printf 'unknown'
}

qs_first_apt_pkg() {
  local pattern="$1"
  if ! command -v apt-cache >/dev/null 2>&1; then
    return 1
  fi
  apt-cache --names-only search "$pattern" 2>/dev/null | awk 'NR==1 {print $1}'
}

qs_apt_install_pkg_if_available() {
  local pkg="$1"
  if [[ -z "$pkg" ]]; then
    return 1
  fi
  if ! command -v apt-get >/dev/null 2>&1; then
    return 1
  fi
  if ! apt-cache show "$pkg" >/dev/null 2>&1; then
    return 1
  fi
  local -a sudo_prefix=()
  if (( EUID != 0 )) && command -v sudo >/dev/null 2>&1; then
    sudo_prefix=(sudo)
  fi
  if "${sudo_prefix[@]}" apt-get install -y "$pkg"; then
    return 0
  fi
  return 1
}

qs_ensure_gpu_telemetry_tools() {
  # IDEMPOTENT: Only install if tools are missing and user allows installation
  local vendor
  vendor="$(qs_detect_gpu_vendor)"
  
  case "$vendor" in
    adreno)
      # Adreno uses KGSL sysfs - no packages needed, always succeeds
      flux_log_debug "GPU telemetry: using KGSL sysfs for Adreno (no packages required)"
      return 0
      ;;
    nvidia)
      # Check if nvidia-smi is already available (IDEMPOTENT)
      if command -v nvidia-smi >/dev/null 2>&1; then
        flux_log_debug "GPU telemetry: nvidia-smi present"
        return 0
      fi
      
      # Only attempt installation if with_install is set AND sudo is cached
      if (( with_install )) && (( SUDO_CACHED )); then
        local pkg=""
        pkg=$(qs_first_apt_pkg '^nvidia-utils-[0-9]+$')
        if [[ -z "$pkg" ]]; then
          pkg=$(qs_first_apt_pkg '^nvidia-utils$')
        fi
        if [[ -n "$pkg" ]] && qs_apt_install_pkg_if_available "$pkg"; then
          flux_log_info "Installed ${pkg} for NVIDIA telemetry"
          return 0
        fi
      fi
      flux_log_debug "nvidia-smi unavailable; install NVIDIA driver utilities to enable energy telemetry"
      return 0  # Not a fatal error
      ;;
    amd)
      # Check if AMD SMI tools are already available (IDEMPOTENT)
      if command -v rocm-smi >/dev/null 2>&1 || command -v amd-smi >/dev/null 2>&1; then
        flux_log_debug "GPU telemetry: AMD SMI available"
        return 0
      fi
      
      # Only attempt installation if with_install is set AND sudo is cached
      if (( with_install )) && (( SUDO_CACHED )); then
        local pkg=""
        pkg=$(qs_first_apt_pkg '^rocm-smi$')
        if [[ -z "$pkg" ]]; then
          pkg=$(qs_first_apt_pkg '^amd-smi$')
        fi
        if [[ -n "$pkg" ]] && qs_apt_install_pkg_if_available "$pkg"; then
          flux_log_info "Installed ${pkg} for AMD telemetry"
          return 0
        fi
      fi
      flux_log_warn "AMD telemetry tools not found; install rocm-smi/amd-smi manually for energy metrics"
      ;;
    *)
      flux_log_info "GPU telemetry: no dedicated GPU detected (vendor=${vendor})"
      ;;
  esac
}

# Optional thin-delegation mode: doctor -> devcontainer or Makefile tasks
# Default: auto-delegate when a sane task runner exists (devcontainer or make)
# unless explicitly disabled via QUICKSTART_NO_DELEGATE=1 or --no-delegate.
delegate=${QUICKSTART_DELEGATE:-}
doctor_only=0

# Resolve default delegation behaviour early so flags/env can override later
do_delegate_auto() {
  # Respect explicit opt-out
  [[ "${QUICKSTART_NO_DELEGATE:-0}" == "1" ]] && return 1
  # Prefer Dev Container if config exists, else Makefile
  if command -v devcontainer >/dev/null 2>&1 && [[ -d "$(qs_repo_root)/.devcontainer" ]]; then
    return 0
  fi
  if command -v make >/dev/null 2>&1; then
    return 0
  fi
  return 1
}

# If QUICKSTART_DELEGATE is unset, compute an auto default
# Default: do not delegate unless explicitly requested via
# QUICKSTART_DELEGATE=1 or --delegate. This avoids interactive prompts
# from doctor/check and keeps behaviour predictable.
if [[ -z "${delegate}" ]]; then
  delegate=0
fi

normalize_model_env() {
  local root="$(qs_repo_root)"
  local go_bin="$(qs_go_bin)"
  local exports
  
  # NOTE: cmd/tools/model_env_normalize is pure Go (no CGO) - doesn't need llama.cpp artifacts
  # Just run it directly; auto_build_llama_if_needed() is unnecessary here
  
  if ! exports=$(cd "$root" && "$go_bin" run ./cmd/tools/model_env_normalize --export); then
    flux_log_warn "Model environment normalization failed"
    return
  fi
  if [[ -n "$exports" ]]; then
    eval "$exports"
  fi
}

check_hf_login() {
  local token="${HF_TOKEN:-${HUGGINGFACE_TOKEN:-}}"
  local hf_cmd=""
  if command -v huggingface-cli >/dev/null 2>&1; then
    hf_cmd="huggingface-cli"
  elif command -v hf >/dev/null 2>&1; then
    hf_cmd="hf"
  fi

  if [[ -n "$hf_cmd" ]]; then
    if [[ "$hf_cmd" == "huggingface-cli" ]]; then
      if [[ -n "$token" ]]; then
        if "$hf_cmd" whoami --token "$token" >/dev/null 2>&1; then
          flux_log_info "Hugging Face token accepted (huggingface-cli whoami)."
          return 0
        fi
      elif "$hf_cmd" whoami >/dev/null 2>&1; then
        flux_log_info "Hugging Face CLI already logged in (huggingface-cli whoami)."
        return 0
      fi
    else
      if [[ -n "$token" ]]; then
        if HF_TOKEN="$token" "$hf_cmd" auth whoami >/dev/null 2>&1; then
          flux_log_info "Hugging Face token accepted (hf auth whoami)."
          return 0
        fi
      elif "$hf_cmd" auth whoami >/dev/null 2>&1; then
        flux_log_info "Hugging Face CLI already logged in (hf auth whoami)."
        return 0
      fi
    fi
  fi

  if [[ -z "$token" ]]; then
    flux_log_warn "HF_TOKEN is unset; skipping automatic Hugging Face authentication check."
    return 1
  fi

  local tmp status
  tmp=$(mktemp)
  set +e
  status=$(curl -s -o "$tmp" -w '%{http_code}' -H "Authorization: Bearer $token" https://huggingface.co/api/whoami-v2)
  local curl_rc=$?
  set -e
  if [[ "$curl_rc" -eq 0 && "$status" == "200" ]]; then
    local detail=""
    if command -v python3 >/dev/null 2>&1; then
      set +e
      detail=$(python3 - "$tmp" <<'PY'
import json, sys
with open(sys.argv[1], 'r', encoding='utf-8') as fh:
    data = json.load(fh)
user = data.get("name") or data.get("displayName") or "unknown user"
orgs = data.get("orgs") or []
if orgs:
    print(f"{user} (orgs: {', '.join(orgs)})")
else:
    print(user)
PY
 2>/dev/null)
      local parse_rc=$?
      set -e
      if (( parse_rc != 0 )); then
        detail=""
      fi
    fi
    rm -f "$tmp"
    if [[ -n "$detail" ]]; then
      flux_log_info "Hugging Face token accepted for ${detail}."
    else
      flux_log_info "Hugging Face token accepted by whoami-v2 endpoint."
    fi
    return 0
  fi

  local body=""
  if [[ -s "$tmp" ]]; then
    body=$(head -c 256 "$tmp" | tr '\n' ' ')
  fi
  rm -f "$tmp"
  if [[ "$status" == "401" ]]; then
    flux_log_warn "Hugging Face authentication failed (401 Unauthorized). Run 'huggingface-cli login' or update HF_TOKEN. ${body}"
  else
    flux_log_warn "Hugging Face authentication check failed (status ${status:-$curl_rc}). ${body}"
  fi
  return 1
}

prepare=1
build=1
run_quick=0  # Default: no tests (use --tests=quick to enable)
run_smoke=0
run_preflight=1
do_launch=0
with_redis=${QUICKSTART_WITH_REDIS:-0}
preflight_stack_build=${QUICKSTART_PREFLIGHT_STACK_BUILD:-0}
with_install=${QUICKSTART_WITH_INSTALL:-1}
build_install_prereqs=${QUICKSTART_BUILD_INSTALL_PREREQS:-$with_install}
build_check_env=1
build_stack_images=1
build_skip_cli=0
build_skip_llama=0
build_skip_go_mod=0
build_skip_whisper=0
skip_models=0
parallel_build=1
prebuild_all=1

# Only skip prebuilding if explicitly requested via --no-prebuild-all
if [[ "${QUICKSTART_PREBUILD_ALL:-}" == "0" ]]; then
  prebuild_all=0
fi

force_prepare=0
force_build=0
force_quick=0
force_smoke=0
force_preflight=0

quick_timeout=${QUICKSTART_TEST_TIMEOUT:-900}
smoke_timeout=${QUICKSTART_SMOKE_TIMEOUT:-1800}

[[ "${QUICKSTART_SKIP_TESTS:-}" == "1" ]] && run_quick=0 && run_smoke=0
[[ "${RUN_SMOKE_TESTS:-}" == "1" ]] && run_smoke=1
[[ "${QUICKSTART_SKIP_PREPARE:-}" == "1" ]] && prepare=0
[[ "${QUICKSTART_SKIP_BUILD:-}" == "1" ]] && build=0
[[ "${QUICKSTART_SKIP_PREFLIGHT:-}" == "1" ]] && run_preflight=0
[[ "${QUICKSTART_SKIP_REDIS:-}" == "1" ]] && with_redis=0
[[ "${QUICKSTART_FORCE_REDIS:-}" == "1" ]] && with_redis=1
[[ "${QUICKSTART_SKIP_WHISPER:-}" == "1" ]] && build_skip_whisper=1

usage() {
  cat <<'EOF'
Fluxibri quickstart orchestrator

Usage: quickstart.sh [options]

  --skip-prepare      Skip environment validation
  --skip-build        Skip artefact build checks
  --skip-tests        Skip quick tests (same as --tests=none)
  --tests=<mode>      Select tests: none|quick|smoke|all
  --smoke             Run smoke tests (alias for --tests=smoke if quick tests disabled)
  --skip-preflight    Skip TUI preflight (install/check without stack build)
  --preflight         Force running the TUI preflight phase
  --preflight-stack-build
                      Build Docker images during preflight (heavier, speeds up first TUI run)
  --parallel-build    Run build and preflight phases in parallel (default)
  --no-parallel-build Disable parallel execution of build and preflight
  --prebuild-all      Prebuild all artefacts even if cached (default on first run)
  --no-prebuild-all   Skip prebuilding cached artefacts
  --launch            Launch the Fluxibri TUI after the pipeline completes
  --no-launch         Skip launching the TUI (default)
  --delegate          Prefer doctor ➝ Dev Container/Makefile handoff (opt-in)
  --no-delegate       Force the built-in pipeline (disable delegation)
  --with-redis        Start Redis as part of the build phase
  --with-install      Automatically install missing system dependencies (default)
  --no-install        Skip automatic prerequisite installation
  --force             Force all phases to run
  --force-prepare     Force the prepare phase
  --force-build       Force builds regardless of cache
  --force-tests       Force quick tests
  --force-smoke       Force smoke tests
  --force-preflight   Force TUI preflight even if sources unchanged
  --quick-timeout N   Override quick test timeout (seconds)
  --smoke-timeout N   Override smoke test timeout (seconds)
  --skip-cli          Skip rebuilding the fluxibri CLI during build
  --skip-llama        Skip llama.cpp rebuild checks
  --skip-go-mod       Skip 'go mod tidy' during build
  --skip-whisper      Skip Whisper Mini setup (voice prerequisites)
  --skip-models       Skip all model downloads (manual setup later)
  --minimal-models    Download only minimal models for testing (default)
  --prepare-only      Run prepare phase and exit
  --build-only        Run build phase and exit
  --help              Show this help text

Environment toggles:
  QUICKSTART_NO_DELEGATE=1     Disable delegation even if available
  QUICKSTART_DELEGATE=1        Force delegation regardless of auto-detection
  QUICKSTART_SKIP_TESTS=1      Skip all tests
  QUICKSTART_SKIP_PREPARE=1    Skip prepare phase
  QUICKSTART_SKIP_BUILD=1      Skip build phase
  QUICKSTART_SKIP_PREFLIGHT=1  Skip TUI preflight
  QUICKSTART_SKIP_REDIS=1      Do not start Redis even if requested elsewhere
  QUICKSTART_WITH_REDIS=1      Start Redis during build
  QUICKSTART_WITH_INSTALL=1    Automatically install missing system dependencies
  QUICKSTART_SKIP_WHISPER=1    Skip Whisper Mini setup
  QUICKSTART_PREFLIGHT_STACK_BUILD=1  Build Docker images during preflight
  QUICKSTART_TEST_TIMEOUT=900  Quick test timeout (seconds)
  QUICKSTART_SMOKE_TIMEOUT=1800 Smoke test timeout (seconds)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --delegate)
      delegate=1
      ;;
    --doctor|--doctor-only)
      doctor_only=1
      ;;
    --skip-prepare|--no-prepare)
      prepare=0
      ;;
    --prepare-only)
      prepare=1
      build=0
      run_quick=0
      run_smoke=0
      do_launch=0
      ;;
    --skip-build|--no-build)
      build=0
      ;;
    --skip-preflight|--no-preflight)
      run_preflight=0
      ;;
    --build-only)
      prepare=0
      build=1
      run_quick=0
      run_smoke=0
      do_launch=0
      build_check_env=0  # Skip model downloads for build-only
      ;;
    --skip-tests|--no-tests)
      run_quick=0
      run_smoke=0
      ;;
    --tests=*)
      value="${1#*=}"
      case "$value" in
        none)
          run_quick=0
          run_smoke=0
          ;;
        quick)
          run_quick=1
          run_smoke=0
          ;;
        smoke)
          run_quick=0
          run_smoke=1
          ;;
        all|both|quick,smoke|smoke,quick)
          run_quick=1
          run_smoke=1
          ;;
        *)
          flux_die "Unknown --tests option: $value"
          ;;
      esac
      ;;
    --smoke)
      run_smoke=1
      ;;
    --delegate)
      delegate=1
      ;;
    --no-delegate)
      delegate=0
      ;;
    --preflight)
      run_preflight=1
      ;;
    --preflight-stack-build)
      preflight_stack_build=1
      ;;
    --parallel-build)
      parallel_build=1
      ;;
    --no-parallel-build)
      parallel_build=0
      ;;
    --prebuild-all)
      prebuild_all=1
      ;;
    --no-prebuild-all)
      prebuild_all=0
      ;;
    --launch)
      do_launch=1
      ;;
    --no-launch)
      do_launch=0
      ;;
    --with-redis|--redis)
      with_redis=1
      ;;
    --no-redis)
      with_redis=0
      ;;
    --with-install)
      with_install=1
      build_install_prereqs=1
      ;;
    --no-install)
      with_install=0
      build_install_prereqs=0
      ;;
    --force)
      force_prepare=1
      force_build=1
      force_quick=1
      force_smoke=1
      ;;
    --force-prepare)
      force_prepare=1
      ;;
    --force-build)
      force_build=1
      ;;
    --force-tests|--force-quick)
      force_quick=1
      ;;
    --force-smoke)
      force_smoke=1
      ;;
    --force-preflight)
      force_preflight=1
      ;;
    --quick-timeout)
      quick_timeout="$2"
      shift
      ;;
    --smoke-timeout)
      smoke_timeout="$2"
      shift
      ;;
    --skip-cli)
      build_skip_cli=1
      ;;
    --skip-llama)
      build_skip_llama=1
      ;;
    --skip-go-mod)
      build_skip_go_mod=1
      ;;
    --skip-whisper)
      build_skip_whisper=1
      ;;
    --skip-models)
      skip_models=1
      ;;
    --minimal-models)
      skip_models=0  # Download minimal models (default behavior)
      ;;
    --no-silero|--start-model-server|--webrtc|--k3s-prepare|--k3s-apply|--no-preflight|--energy-profile)
      flux_log_warn "Option '$1' is no longer handled by quickstart. Consult Script Atlas for updated workflows."
      [[ "$1" == "--energy-profile" ]] && shift || true
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    --version)
      echo "quickstart orchestrator"
      exit 0
      ;;
    *)
      flux_die "Unknown option: $1"
      ;;
  esac
  shift
done

if (( doctor_only )); then
  bash "$qs_dir/../doctor.sh"
  exit 0
fi

if (( delegate )); then
  flux_log_info "Delegating via doctor ➝ devcontainer/Makefile"
  if bash "$qs_dir/../doctor.sh"; then
    # Persist env normalizations (.env.local) even in delegate mode to avoid token/path mismatch
    bash "$qs_dir/prepare.sh" --no-install --skip-checks --skip-voice || true
    # Prefer Dev Container when CLI and config are present
    if command -v devcontainer >/dev/null 2>&1 && [[ -d "$(qs_repo_root)/.devcontainer" ]] && [[ "${QUICKSTART_NO_DEVCONTAINER:-0}" != "1" ]]; then
      flux_log_info "Launching Dev Container (devcontainer up)"
      if devcontainer up --workspace-folder "$(qs_repo_root)"; then
        # Always install prerequisites first inside the container to ensure cmake/compilers are present
        if ! devcontainer exec --workspace-folder "$(qs_repo_root)" bash -lc "if [ -x ./fluxibri ]; then ./fluxibri install --yes; else ${go_run_flux_cmd_str} install --yes; fi"; then
          flux_log_warn "CLI install inside Dev Container failed; builds may fail"
        fi
        if (( ${do_launch:-0} )); then
          flux_log_info "Running 'make build test' then launching interactive TUI inside Dev Container"
          devcontainer exec --workspace-folder "$(qs_repo_root)" make build test || flux_die "Devcontainer make build/test failed"
          # Prefer interactive TUI when available
          if devcontainer exec --workspace-folder "$(qs_repo_root)" make -n tui >/dev/null 2>&1; then
            exec devcontainer exec --workspace-folder "$(qs_repo_root)" make tui
          elif devcontainer exec --workspace-folder "$(qs_repo_root)" make -n tui-quick >/dev/null 2>&1; then
            exec devcontainer exec --workspace-folder "$(qs_repo_root)" make tui-quick
          else
            exec devcontainer exec --workspace-folder "$(qs_repo_root)" ./fluxibri up
          fi
        else
          flux_log_info "Running 'make build test' inside Dev Container"
          exec devcontainer exec --workspace-folder "$(qs_repo_root)" make build test
        fi
      else
        flux_log_warn "Dev Container failed to start; falling back to Makefile or built-in pipeline"
      fi
    fi
    # Fallback to Makefile tasks on the host
    if command -v make >/dev/null 2>&1; then
      # Run build+test and launch an interactive TUI when requested
      if (( do_launch )); then
        flux_log_info "Installing prerequisites via CLI, then 'make build test', then launching TUI"
        "$bootstrap_dir/install_system_prereqs.sh" || true
        if ! bash -lc "if [ -x ./fluxibri ]; then ./fluxibri install --yes; else ${go_run_flux_cmd_str} install --yes; fi"; then
          flux_log_warn "CLI install failed; proceeding to build"
        fi
        make build test || flux_die "Make build/test failed"
        if make -n tui >/dev/null 2>&1; then
          exec make tui
        elif make -n tui-quick >/dev/null 2>&1; then
          exec make tui-quick
        elif [[ -x "$(qs_repo_root)/fluxibri" ]]; then
          exec "$(qs_repo_root)/fluxibri" up
        else
          flux_die "fluxibri binary not found after build; cannot launch TUI"
        fi
      else
        flux_log_info "Running 'make build test'"
        exec make build test
      fi
    fi
  else
    flux_log_warn "Doctor detected missing prerequisites; using full quickstart pipeline with installers"
  fi
  # If we reach here, delegation was unavailable; continue with built-in phases
fi

if [[ "${QUICKSTART_LOG:-1}" == "1" ]]; then
  mkdir -p logs
  ts=$(date '+%Y%m%d-%H%M%S')
  log_file="logs/quickstart_${ts}.log"
  flux_log_info "Logging transcript to ${log_file}"
  exec > >(tee -a "$log_file") 2>&1
fi

repo_root="$(qs_repo_root)"

qs_prepare_go_run_flux_cmd
go_run_flux_cmd=("${QS_GO_RUN_FLUX_CMD[@]}")
go_run_flux_cmd_str=$(printf '%q ' "${QS_GO_RUN_FLUX_CMD[@]}")
go_run_flux_cmd_str=${go_run_flux_cmd_str% }

flux_load_dotenv "$repo_root/.env"
flux_load_dotenv "$repo_root/.env.local"
normalize_model_env
qs_maybe_start_phi_stub
check_hf_login || true

prepare_sources=(
  "$repo_root/scripts/quickstart/prepare.sh"
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/.env.example"
)

build_sources=(
  "$repo_root/scripts/quickstart/build.sh"
  "$repo_root/scripts/lib/build_helpers.sh"
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)

quick_sources=(
  "$repo_root/scripts/quickstart/test_quick.sh"
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/tests"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)

smoke_sources=(
  "$repo_root/scripts/quickstart/test_smoke.sh"
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/tests"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)

preflight_sources=(
  "$repo_root/scripts/checks/tui_preflight.sh"
  "$repo_root/cmd/fluxibri"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)

# Determine if preflight can run immediately (with auto-build if needed for CGO only)
can_run_preflight_now() { 
  # Only auto-build llama.cpp for CGO backend; HTTP-only modes skip this
  local backend="${FLUXIBRI_BACKEND:-localai}"
  if [[ "$backend" != "llama.cpp" ]]; then
    return 0  # HTTP-only mode: no build needed
  fi
  auto_build_llama_if_needed
}

ensure_llama_submodule() {
  local dir="$repo_root/third_party/llama.cpp"
  if [[ -e "$dir/.git" ]]; then
    return
  fi
  if [[ ! -d "$dir" ]]; then
    flux_log_info "Fetching llama.cpp submodule"
    git -C "$repo_root" submodule update --init --recursive third_party/llama.cpp
    return
  fi
  local total=0
  shopt -s nullglob dotglob
  local entries=("$dir"/*)
  local hidden1=("$dir"/.[!.]*)
  local hidden2=("$dir"/..?*)
  total=$(( ${#entries[@]} + ${#hidden1[@]} + ${#hidden2[@]} ))
  shopt -u dotglob nullglob
  if (( total == 0 )); then
    flux_log_info "Fetching llama.cpp submodule"
    git -C "$repo_root" submodule update --init --recursive third_party/llama.cpp
    return
  fi
  flux_log_warn "llama.cpp directory exists without git metadata; refreshing submodule"
  local backup="${dir}.backup.$(date +%Y%m%d-%H%M%S)"
  mv "$dir" "$backup"
  flux_log_info "Backed up stale llama.cpp to $backup"
  git -C "$repo_root" submodule update --init --recursive third_party/llama.cpp
}

# ══════════════════════════════════════════════════════════════════════════════
# System Prerequisites (IDEMPOTENT with early sudo caching)
# ══════════════════════════════════════════════════════════════════════════════
# Request sudo ONCE at the start if system packages may need installation.
# This avoids password prompts appearing mid-script during builds.
# Skip entirely if QUICKSTART_NO_SUDO=1 or running as root.
# ══════════════════════════════════════════════════════════════════════════════

if (( with_install )); then
  # Cache sudo credentials BEFORE running install script
  # This ensures password prompt happens at the beginning, not during build
  qs_ensure_sudo_cached || flux_log_warn "Sudo caching failed; package installation may require password"
  
  "$bootstrap_dir/install_system_prereqs.sh"
fi

# Skip GPU telemetry check if already installed or not needed (avoids sudo prompt on every run)
# For Adreno: no packages needed (uses KGSL sysfs)
# For NVIDIA/AMD: only check on first run or when explicitly requested
if [[ "${QUICKSTART_SKIP_GPU_CHECK:-0}" != "1" ]]; then
  # Only run if tools are actually missing
  gpu_vendor="$(qs_detect_gpu_vendor)"
  case "$gpu_vendor" in
    adreno)
      # No packages needed for Adreno, skip entirely
      ;;
    nvidia)
      if ! command -v nvidia-smi >/dev/null 2>&1; then
        qs_ensure_gpu_telemetry_tools
      fi
      ;;
    amd)
      if ! command -v rocm-smi >/dev/null 2>&1 && ! command -v amd-smi >/dev/null 2>&1; then
        qs_ensure_gpu_telemetry_tools
      fi
      ;;
    *)
      # Unknown GPU, skip check
      ;;
  esac
fi

ensure_llama_submodule

should_run_phase() {
  local force_flag="$1"; shift
  local phase="$1"; shift
  local stamp
  stamp="$(qs_stamp_path "$phase")"
  if (( force_flag )); then
    return 0
  fi
  if qs_sources_changed_since_stamp "$stamp" "$@"; then
    return 0
  fi
  return 1
}

phases_desc=()
(( prepare )) && phases_desc+=(prepare)
(( build )) && phases_desc+=(build)
(( run_preflight )) && phases_desc+=(preflight)
(( run_quick )) && phases_desc+=(quick-tests)
(( run_smoke )) && phases_desc+=(smoke-tests)
(( do_launch )) && phases_desc+=(launch)
flux_log_info "Selected quickstart phases: ${phases_desc[*]-none}"

run_prepare=0
if (( prepare )); then
  if should_run_phase "$force_prepare" "prepare" "${prepare_sources[@]}"; then
    run_prepare=1
  else
    qs_phase_skip "prepare" "cached results (use --force-prepare to rerun)" "Prepare environment"
  fi
fi

if (( run_prepare )); then
  current_phase="prepare"
  args=()
  (( force_prepare )) && args+=(--force)
  [[ "${QUICKSTART_SKIP_VOICE:-0}" == "1" ]] && args+=(--skip-voice)
  [[ "${QUICKSTART_SKIP_CHECKS:-0}" == "1" ]] && args+=(--skip-checks)
  if (( with_install )); then
    args+=(--with-install)
  else
    args+=(--no-install)
  fi
  if (( skip_models )); then
    args+=(--skip-models)
  fi
  "$qs_dir/prepare.sh" "${args[@]}"
fi

# GPU detection and automatic setup (after prepare phase)
# TODO: Implement scripts/detect_gpu.sh for automatic GPU detection
# For now, GPU support (Vulkan/OpenCL) is auto-detected by setup_llama_cpp.sh
if false && (( run_prepare )) && [[ "${QUICKSTART_SKIP_GPU_SETUP:-0}" != "1" ]]; then
  flux_log_info "🔍 Detecting GPU hardware..."
  
  # Run detection (ignore exit code, capture output)
  gpu_info=$("$repo_root/scripts/detect_gpu.sh" 2>/dev/null || true)
  
  if [[ -n "$gpu_info" ]]; then
    # Parse GPU info
    eval "$gpu_info"
    
    if [[ "${GPU_VENDOR:-none}" != "none" ]]; then
      flux_log_info "Detected ${GPU_VENDOR} GPU: ${GPU_MODEL} (driver: ${GPU_DRIVER})"
      
      # Get GPU-specific setup script
      gpu_script=$("$repo_root/scripts/detect_gpu.sh" script 2>/dev/null || true)
      
      if [[ -n "$gpu_script" && -x "$gpu_script" ]]; then
        flux_log_info "Running ${GPU_VENDOR} GPU setup script..."
        
        # Run setup script (non-blocking, user can skip if it hangs)
        if timeout 60 "$gpu_script" 2>&1 | tee -a "${log_file:-/dev/null}"; then
          flux_log_info "✅ ${GPU_VENDOR} GPU setup completed"
        else
          flux_log_warn "GPU setup timed out or failed (non-critical, continuing)"
        fi
      else
        flux_log_info "ℹ️  GPU detected but setup script not yet implemented"
        flux_log_info "   See docs/technical/guides/GPU_Auto_Detection.md for manual setup"
      fi
    else
      flux_log_info "No GPU detected, using CPU-only mode"
    fi
  else
    flux_log_info "GPU detection unavailable, using CPU-only mode"
  fi
fi

run_build=0
if (( build )); then
  if should_run_phase "$force_build" "build" "${build_sources[@]}"; then
    run_build=1
  else
    qs_phase_skip "build" "cached results (use --force-build to rerun)" "Build artefacts"
  fi
fi

if (( run_build == 0 && build )); then
  if [[ ! -x "$repo_root/fluxibri" ]]; then
    run_build=1
  fi
  go_bin="$(qs_go_bin)"
  arch="$($go_bin env GOARCH 2>/dev/null || echo '')"
  if [[ -n "$arch" ]]; then
    # Only check for llama.cpp artifacts if using CGO backend
    # HTTP-only modes (localai, ollama) don't need these libraries
    local backend="${FLUXIBRI_BACKEND:-localai}"
    if [[ "$backend" == "llama.cpp" ]]; then
      for lib in libllama.a libggml-cpu.a libggml.a libggml-base.a; do
        [[ -f "$repo_root/third_party/llama.cpp/build/$arch/$lib" ]] || { run_build=1; break; }
      done
    fi
  fi
fi

## Decide if preflight should run and whether to start it in parallel
run_pf=0
if (( run_preflight )); then
  if should_run_phase "$force_preflight" "preflight" "${preflight_sources[@]}"; then
    run_pf=1
  else
    qs_phase_skip "preflight" "cached results (use --force-preflight to rerun)" "Preflight TUI prerequisites"
  fi
fi

# If preflight is requested and stack-image build is requested but build phase is skipped,
# build only the stack images up front to speed up the first TUI run.
if (( run_pf )) && (( preflight_stack_build )) && (( run_build == 0 )); then
  flux_log_info "Preflight requested stack image build (no build phase)"
  "$qs_dir/build.sh" --build-stack --skip-cli --skip-llama --skip-go-mod || flux_log_warn "Stack image prebuild failed; continuing"
fi

# Launch preflight in the background when allowed and beneficial — do this
# before starting the (potentially long) build step when artefacts are ready.
if (( run_pf )) && (( parallel_build )) && (( run_build )); then
  if can_run_preflight_now; then
    flux_log_info "Running TUI preflight in parallel"
    current_phase="preflight"
    ( "$repo_root/scripts/checks/tui_preflight.sh" ) &
    preflight_pid=$!
    preflight_spawned=1
  fi
fi

if (( run_build )); then
  current_phase="build"
  args=()
  (( force_build )) && args+=(--force)
  (( with_redis )) && args+=(--with-redis)
  (( build_skip_cli )) && args+=(--skip-cli)
  (( build_skip_llama )) && args+=(--skip-llama)
  (( build_skip_go_mod )) && args+=(--skip-go-mod)
  (( build_skip_whisper )) && args+=(--skip-whisper)
  (( prebuild_all )) && args+=(--prebuild-all)
  (( build_install_prereqs )) && args+=(--install-prereqs)
  (( build_check_env )) && args+=(--check-env)
  (( build_stack_images )) && args+=(--build-stack)
  flux_log_info "🔧 Debug: build_check_env=$build_check_env, args=(${args[*]})"
  "$qs_dir/build.sh" "${args[@]}"
fi

if (( run_pf )) && (( preflight_spawned == 0 )); then
  current_phase="preflight"
  args=()
  # Build phase already handled all prerequisites
  "$repo_root/scripts/checks/tui_preflight.sh" "${args[@]}"
fi

if (( run_quick )); then
  current_phase="quick-tests"
  args=(--timeout "$quick_timeout")
  (( force_quick )) && args+=(--force)
  "$qs_dir/test_quick.sh" "${args[@]}"
fi

if (( run_smoke )); then
  current_phase="smoke-tests"
  args=(--timeout "$smoke_timeout")
  (( force_smoke )) && args+=(--force)
  "$qs_dir/test_smoke.sh" "${args[@]}"
fi

# Wait for parallel preflight if running
if [[ -n "${preflight_pid:-}" ]]; then
  flux_log_info "Waiting for parallel preflight to complete"
  wait "$preflight_pid"
fi

if (( do_launch )); then
  current_phase="launch"
  "$qs_dir/launch.sh"
else
  flux_log_info "Quickstart finished provisioning. Run './fluxibri up' to launch the TUI."
fi

flux_log_success "Quickstart pipeline complete"

# Show timing summary (from common.sh)
qs_print_timing_summary
