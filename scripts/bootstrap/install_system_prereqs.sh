#!/usr/bin/env bash
# Install baseline system packages required for Quickstart builds.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

DRY_RUN=0

usage() {
  cat <<'EOF'
Usage: install_system_prereqs.sh [--dry-run]

Detects the available package manager (apt, dnf, or Homebrew) and installs
the core build prerequisites for Fluxibri Quickstart. Use --dry-run to print
the commands without executing them.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dry-run)
      DRY_RUN=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      flux_die "Unknown option: $1"
      ;;
  esac
  shift
done

flux_silence_mise
cd "$(flux_repo_root)"

log_install() {
  local manager="$1"; shift
  local -a pkgs=("$@")
  (( ${#pkgs[@]} )) || return 0
  flux_log_info "Installing ${manager} packages: ${pkgs[*]}"
}

run_cmd() {
  if (( DRY_RUN )); then
    printf '  %s\n' "$*"
  else
    "$@"
  fi
}

install_apt() {
  local -a required=(build-essential pkg-config cmake ffmpeg libcurl4-openssl-dev git git-lfs)
  local -a missing=()
  for pkg in "${required[@]}"; do
    dpkg -s "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
  done
  if (( ${#missing[@]} == 0 )); then
    flux_log_info "apt prerequisites already satisfied"
    return 0
  fi

  log_install "apt" "${missing[@]}"
  if command -v sudo >/dev/null 2>&1; then
    run_cmd sudo apt-get update -qq
    run_cmd sudo apt-get install -y "${missing[@]}"
  else
    run_cmd apt-get update -qq
    run_cmd apt-get install -y "${missing[@]}"
  fi
}

install_dnf() {
  local -a required=(gcc-c++ pkgconf-pkg-config cmake ffmpeg libcurl-devel git git-lfs)
  local -a missing=()
  for pkg in "${required[@]}"; do
    rpm -q "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
  done
  if (( ${#missing[@]} == 0 )); then
    flux_log_info "dnf prerequisites already satisfied"
    return 0
  fi

  log_install "dnf" "${missing[@]}"
  if command -v sudo >/dev/null 2>&1; then
    run_cmd sudo dnf install -y "${missing[@]}"
    else
    run_cmd dnf install -y "${missing[@]}"
  fi
}

install_brew() {
  local -a required=(cmake pkg-config ffmpeg curl git git-lfs)
  local -a missing=()
  for pkg in "${required[@]}"; do
    brew list --versions "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
  done
  if (( ${#missing[@]} == 0 )); then
    flux_log_info "Homebrew prerequisites already satisfied"
    return 0
  fi

  log_install "brew" "${missing[@]}"
  run_cmd brew install "${missing[@]}"
}

if command -v apt-get >/dev/null 2>&1; then
  install_apt
elif command -v dnf >/dev/null 2>&1; then
  install_dnf
elif command -v brew >/dev/null 2>&1; then
  install_brew
else
  flux_log_warn "No supported package manager detected; skipping system package install"
fi

if (( DRY_RUN )); then
  flux_log_info "Dry-run complete"
fi
