#!/usr/bin/env bash
# Shared helpers for the modular quickstart pipeline.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

qs_repo_root() {
  flux_repo_root
}

qs_stamp_path() {
  local phase="$1"
  printf '%s\n' "$(qs_repo_root)/logs/.qs_${phase}_stamp"
}

qs_phase_start() {
  local phase="$1" label="${2:-$1}"
  flux_log_info "▶ ${label}"
}

qs_phase_complete() {
  local phase="$1" label="${2:-$1}"
  local stamp
  stamp="$(qs_stamp_path "$phase")"
  mkdir -p "$(dirname "$stamp")"
  date -u '+%Y-%m-%dT%H:%M:%SZ' >"$stamp"
  flux_log_info "✅ ${label}"
}

qs_phase_skip() {
  local phase="$1" reason="${2:-already satisfied}" label="${3:-$1}"
  flux_log_info "↺ ${label} (${reason})"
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
