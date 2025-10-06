#!/usr/bin/env bash
# Common utilities shared by Fluxibri shell scripts

# Guard against multiple sourcing
if [[ -n "${__FLUX_COMMON_SOURCED:-}" ]]; then
  return 0
fi
__FLUX_COMMON_SOURCED=1

# shellcheck disable=SC2034
FLUX_COMMON_LIB_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FLUX_REPO_ROOT="${FLUX_REPO_ROOT:-$(cd "$FLUX_COMMON_LIB_DIR/../.." && pwd)}"

flux_repo_root() {
  printf '%s' "$FLUX_REPO_ROOT"
}

flux_log_info() {
  printf 'ℹ️  %s\n' "$*"
}

flux_log_warn() {
  printf '⚠️  %s\n' "$*" >&2
}

flux_log_error() {
  printf '❌ %s\n' "$*" >&2
}

flux_log_success() {
  printf '✅ %s\n' "$*"
}

flux_die() {
  flux_log_error "$*"
  exit 1
}

flux_require_command() {
  local missing=0 cmd
  for cmd in "$@"; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
      flux_log_error "Required command '$cmd' not found"
      missing=1
    fi
  done
  (( missing == 0 )) || exit 1
}

flux_require_sudo() {
  if [[ $(id -u) -ne 0 ]]; then
    if command -v sudo >/dev/null 2>&1; then
      sudo -v
    else
      flux_die "sudo not available"
    fi
  fi
}

# flux_detect_arch: Canonical architecture detection for Fluxibri
# Returns: arm64, amd64, or arm (normalized Go GOARCH values)
# Rationale: Go uses GOARCH for build tags, so we prefer go env GOARCH.
#            Fallback to uname -m for non-Go contexts, normalized to Go values.
#            This ensures consistent paths (build/arm64, build/amd64) across all scripts.
flux_detect_arch() {
  local arch=""
  
  # Prefer Go's GOARCH (matches build tags and Go's internal arch names)
  if command -v go >/dev/null 2>&1; then
    arch="$(go env GOARCH 2>/dev/null || true)"
  fi
  
  # Fallback to uname -m and normalize to Go GOARCH values
  if [[ -z "$arch" ]]; then
    case "$(uname -m)" in
      x86_64|amd64)
        arch="amd64"
        ;;
      aarch64|arm64)
        arch="arm64"
        ;;
      armv7l|armhf)
        arch="arm"
        ;;
      *)
        # Unknown architecture - return uname value as-is and warn
        arch="$(uname -m)"
        flux_log_warn "Unknown architecture: $arch (expected amd64, arm64, or arm)"
        ;;
    esac
  fi
  
  printf '%s' "$arch"
}

flux_script_dir() {
  local depth="${1:-0}"
  local src="${BASH_SOURCE[$depth]}"
  if [[ -z "$src" ]]; then
    printf '.'
    return 0
  fi
  cd "$(dirname "$src")" && pwd
}

flux_run_step() {
  local title="$1"; shift || true
  local start_ts
  start_ts=$(date +%s)
  printf '▶ %s\n' "$title"
  if [[ $# -eq 0 ]]; then
    flux_log_warn "flux_run_step called without a command"
    return 0
  fi
  
  # Check if FLUX_VERBOSE mode is enabled for live output streaming
  if [[ "${FLUX_VERBOSE:-0}" == "1" || "${VERBOSE:-0}" == "1" ]]; then
    # Live streaming mode: show all output in real-time
    local had_errexit=0
    case $- in
      *e*) had_errexit=1; set +e ;;
    esac
    
    "$@"
    local rc=$?
    
    if (( had_errexit )); then
      set -e
    fi
    
    local dur=$(( $(date +%s) - start_ts ))
    if (( rc == 0 )); then
      printf '   ✅ done in %ss\n' "$dur"
    else
      printf '   ❌ failed in %ss\n' "$dur"
    fi
    return "$rc"
  else
    # Original quiet mode with timer
    local had_errexit=0
    case $- in
      *e*) had_errexit=1; set +e ;;
    esac

    local output_log
    output_log=$(mktemp)

    ( "$@" >"$output_log" 2>&1 ) &
    local pid=$!
    
    while kill -0 "$pid" 2>/dev/null; do
      local elapsed=$(( $(date +%s) - start_ts ))
      printf '\r   Elapsed: %ss ' "$elapsed"
      sleep 1
    done

    wait "$pid"; local rc=$?
    if (( had_errexit )); then
      set -e
    fi
    
    local dur=$(( $(date +%s) - start_ts ))
    if (( rc == 0 )); then
      printf '\r   done in %ss\n' "$dur"
    else
      printf '\r   failed in %ss\n' "$dur"
      if [[ -s "$output_log" ]]; then
        flux_log_error "Command failed. Tailing last 10 lines of output:"
        tail -n 10 "$output_log" >&2
      fi
    fi
    
    rm -f "$output_log"
    
    return "$rc"
  fi
}

flux_run_step_sh() {
  local title="$1"; shift || true
  local cmd="$*"
  flux_run_step "$title" bash -lc "$cmd"
}

flux_silence_mise() {
  if command -v mise >/dev/null 2>&1; then
    mise settings add idiomatic_version_file_enable_tools python >/dev/null 2>&1 || true
  fi
}

flux_load_dotenv() {
  local file="${1:-.env}"
  if [[ -f "$file" ]]; then
    set +u
    set -o allexport
    # shellcheck disable=SC1090
    source "$file"
    set +o allexport
    set -u
  fi
}

flux_ensure_dir() {
  local dir="$1"
  mkdir -p "$dir"
}

flux_abs_path() {
  local target="$1"
  if command -v realpath >/dev/null 2>&1; then
    realpath "$target"
  else
    readlink -f "$target"
  fi
}

flux__python() {
  if command -v python3 >/dev/null 2>&1; then
    printf 'python3'
  elif command -v python >/dev/null 2>&1; then
    printf 'python'
  else
    flux_die "python3 not available; required for port helpers"
  fi
}

flux_port_is_free() {
  local port="$1"
  local py
  py="$(flux__python)"
  "$py" - "$port" <<'PY'
import socket, sys
port = int(sys.argv[1])
with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
    try:
        s.bind(("127.0.0.1", port))
    except OSError:
        sys.exit(1)
sys.exit(0)
PY
}

flux_find_free_port() {
  local py
  py="$(flux__python)"
  "$py" - <<'PY'
import socket
with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
    s.bind(("127.0.0.1", 0))
    print(s.getsockname()[1])
PY
}

flux_wait_for_http() {
  local url="$1"
  local timeout="${2:-15}"
  local start
  start=$(date +%s)
  while true; do
    if curl -fsS --max-time 2 -o /dev/null "$url" >/dev/null 2>&1; then
      return 0
    fi
    if (( $(date +%s) - start >= timeout )); then
      return 1
    fi
    sleep 0.2
  done
}
