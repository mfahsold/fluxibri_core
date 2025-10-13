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
  
  # Check if FLUX_VERBOSE mode is enabled for full live output streaming
  # In this mode, all output goes directly to stdout/stderr (no progress parsing)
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
    # Smart streaming mode: show progress indicators while preserving log
    local had_errexit=0
    case $- in
      *e*) had_errexit=1; set +e ;;
    esac

    local output_log
    output_log=$(mktemp)
    local last_line=""
    local show_progress=0

    # Run command and capture output
    "$@" >"$output_log" 2>&1 &
    local pid=$!
    
    # Monitor progress with intelligent line extraction
    while kill -0 "$pid" 2>/dev/null; do
      local elapsed=$(( $(date +%s) - start_ts ))
      
      # Try to extract latest meaningful line from output
      if [[ -s "$output_log" ]]; then
        # Get last few non-empty lines and pick the most informative one
        local new_line
        new_line=$(tail -n 5 "$output_log" 2>/dev/null | grep -v '^[[:space:]]*$' | tail -n 1 | tr -d '\r' | sed 's/\x1b\[[0-9;]*m//g' || true)
        
        if [[ -n "$new_line" && "$new_line" != "$last_line" ]]; then
          last_line="$new_line"
          show_progress=1
          
          # Parse and display progress indicators
          # CMake: [ 45%] Building CXX object ...
          if [[ "$new_line" =~ \[\ *([0-9]+)%\] ]]; then
            local pct="${BASH_REMATCH[1]}"
            local rest
            rest=$(echo "$new_line" | sed 's/\[.*%\] //' | cut -c1-55)
            printf '\r   [%3s%%] %-55s' "$pct" "$rest"
            show_progress=0
          # Docker buildx: #7 [api_server 3/8] RUN ...
          elif [[ "$new_line" =~ \#[0-9]+\ \[([^]]+)\ ([0-9]+)/([0-9]+)\] ]]; then
            local target="${BASH_REMATCH[1]}"
            local cur="${BASH_REMATCH[2]}"
            local tot="${BASH_REMATCH[3]}"
            printf '\r   [%s: %s/%s] Building...       ' "$target" "$cur" "$tot"
            show_progress=0
          # Go build: # github.com/mfahsold/fluxibri_core/pkg/...
          elif [[ "$new_line" =~ ^#\ github\.com/mfahsold/fluxibri_core/ ]]; then
            local pkg
            pkg=$(echo "$new_line" | sed 's/^# //' | sed 's|github.com/mfahsold/fluxibri_core/||' | cut -c1-55)
            printf '\r   Compiling: %-55s' "$pkg"
            show_progress=0
          # Generic progress: (150/200) or Building target xyz
          elif [[ "$new_line" =~ \(([0-9]+)/([0-9]+)\) ]]; then
            local cur="${BASH_REMATCH[1]}"
            local tot="${BASH_REMATCH[2]}"
            local pct=$(( cur * 100 / tot ))
            local rest
            rest=$(echo "$new_line" | sed 's/(.*)//' | cut -c1-45)
            printf '\r   [%3d%%] %s/%s %s       ' "$pct" "$cur" "$tot" "$rest"
            show_progress=0
          elif [[ "$new_line" =~ (Building|Compiling|Linking|Installing|Configuring|Running) ]]; then
            local action
            action=$(echo "$new_line" | grep -oE '(Building|Compiling|Linking|Installing|Configuring|Running)' | head -n1)
            local target
            target=$(echo "$new_line" | cut -c1-60)
            printf '\r   %s...%-60s' "$action" "                    "
            printf '\r   %-70s' "$target"
            show_progress=0
          fi
        fi
      fi
      
      # Fallback: show simple elapsed timer if no progress line detected
      if (( show_progress )); then
        printf '\r   ⏱  %ss           ' "$elapsed"
      fi
      
      sleep 0.5
    done

    wait "$pid"; local rc=$?
    
    if (( had_errexit )); then
      set -e
    fi
    
    local dur=$(( $(date +%s) - start_ts ))
    printf '\r'
    if (( rc == 0 )); then
      printf '   ✅ done in %ss                                        \n' "$dur"
    else
      printf '   ❌ failed in %ss                                      \n' "$dur"
      if [[ -s "$output_log" ]]; then
        flux_log_error "Command failed. Tailing last 20 lines of output:"
        tail -n 20 "$output_log" >&2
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

# flux_spinner: Show progress indicator while background process runs
# Usage: long_command & flux_spinner $! "Building images"
# Output: Animated spinner in interactive mode, static message in non-interactive
flux_spinner() {
  local pid="$1"
  local message="${2:-Working}"
  local spin='⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏'
  local spinlen=${#spin}
  local i=0
  
  # Check if output is to a terminal (interactive)
  if [[ ! -t 1 ]]; then
    # Non-interactive mode: just print message and wait
    flux_log_info "${message}..."
    wait "$pid"
    return $?
  fi
  
  # Interactive mode: show animated spinner
  printf '%s ' "${message}" >&2
  
  while kill -0 "$pid" 2>/dev/null; do
    i=$(( (i+1) % spinlen ))
    printf '\b%s' "${spin:$i:1}" >&2
    sleep 0.1
  done
  
  # Wait for process and get exit code
  wait "$pid"
  local exit_code=$?
  
  # Show result
  if (( exit_code == 0 )); then
    printf '\b✅\n' >&2
  else
    printf '\b❌\n' >&2
  fi
  
  return $exit_code
}
