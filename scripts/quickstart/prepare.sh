#!/usr/bin/env bash
# Quickstart prepare phase: load env, validate prerequisites, and surface
# missing dependencies without performing system installs.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/common.sh"

force=0
skip_checks=0
skip_voice=${QUICKSTART_SKIP_VOICE:-0}

usage() {
  cat <<'EOF'
Usage: prepare.sh [--force] [--skip-checks] [--skip-voice]

Validates the local environment for Fluxibri without mutating system state.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --force)
      force=1
      ;;
    --skip-checks)
      skip_checks=1
      ;;
    --skip-voice)
      skip_voice=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      flux_die "Unknown prepare option: $1"
      ;;
  esac
  shift
done

phase_id="prepare"
phase_label="Prepare environment"
qs_phase_start "$phase_id" "$phase_label"

repo_root="$(qs_repo_root)"
cd "$repo_root"

flux_load_dotenv .env
flux_load_dotenv .env.local

if [[ ! -f .env ]] && [[ -f .env.example ]]; then
  flux_log_info "Copying .env.example to .env"
  cp .env.example .env
fi

touch .env.local

# Ensure llama backend default is recorded for downstream services.
if ! grep -q '^FLUXIBRI_BACKEND=' .env.local; then
  echo 'FLUXIBRI_BACKEND=llama.cpp' >> .env.local
fi

flux_cmd=("./fluxibri")
if [[ ! -x ./fluxibri ]]; then
  flux_cmd=(go run ./cmd/fluxibri)
fi

if (( skip_checks == 0 )); then
  if ! "${flux_cmd[@]}" check --strict -v; then
    flux_log_warn "Prerequisite check reported issues. Run './fluxibri install --yes' or rerun quickstart with '--with-install' to address them."
  fi
fi

warn_missing_packages() {
  local manager="$1"; shift || true
  local -a pkgs=("$@")
  (( ${#pkgs[@]} )) || return 0
  case "$manager" in
    apt)
      flux_log_warn "Missing apt packages: ${pkgs[*]}"
      flux_log_info "Install with: sudo apt-get install -y ${pkgs[*]}"
      ;;
    dnf)
      flux_log_warn "Missing dnf packages: ${pkgs[*]}"
      flux_log_info "Install with: sudo dnf install -y ${pkgs[*]}"
      ;;
    brew)
      flux_log_warn "Missing Homebrew packages: ${pkgs[*]}"
      flux_log_info "Install with: brew install ${pkgs[*]}"
      ;;
  esac
}

check_memvid_packages() {
  local missing=()
  if command -v dpkg >/dev/null 2>&1 && command -v apt-get >/dev/null 2>&1; then
    local deb_pkgs=(libqrencode-dev libzbar-dev)
    for pkg in "${deb_pkgs[@]}"; do
      dpkg -s "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    warn_missing_packages apt "${missing[@]}"
  elif command -v dnf >/dev/null 2>&1; then
    local rpm_pkgs=(qrencode-devel zbar-devel)
    for pkg in "${rpm_pkgs[@]}"; do
      rpm -q "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    warn_missing_packages dnf "${missing[@]}"
  elif command -v brew >/dev/null 2>&1; then
    local brew_pkgs=(qrencode zbar)
    for pkg in "${brew_pkgs[@]}"; do
      brew list --versions "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    warn_missing_packages brew "${missing[@]}"
  fi
}

check_webrtc_packages() {
  local missing=()
  if command -v dpkg >/dev/null 2>&1 && command -v apt-get >/dev/null 2>&1; then
    local deb_pkgs=(libopus0 libopus-dev)
    for pkg in "${deb_pkgs[@]}"; do
      dpkg -s "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    warn_missing_packages apt "${missing[@]}"
  elif command -v dnf >/dev/null 2>&1; then
    local rpm_pkgs=(opusfile opus-devel)
    for pkg in "${rpm_pkgs[@]}"; do
      rpm -q "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    warn_missing_packages dnf "${missing[@]}"
  elif command -v brew >/dev/null 2>&1; then
    local brew_pkgs=(opus)
    for pkg in "${brew_pkgs[@]}"; do
      brew list --versions "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
    done
    warn_missing_packages brew "${missing[@]}"
  fi
}

check_memvid_packages

if [[ "${QUICKSTART_ENABLE_WEBRTC:-1}" == "1" ]]; then
  check_webrtc_packages
fi

if (( skip_voice == 0 )); then
  if [[ -z "${WHISPER_BIN:-}" || ! -x "${WHISPER_BIN:-}" ]]; then
    flux_log_warn "WHISPER_BIN is unset or not executable. See docs/technical/guides/Whisper_Mini_Setup.md"
  fi
  if [[ -z "${WHISPER_MODEL_PATH:-}" || ! -f "${WHISPER_MODEL_PATH:-}" ]]; then
    flux_log_warn "WHISPER_MODEL_PATH is missing. Run scripts/bootstrap/setup_whisper_mini.sh or provide your own model."
  fi
fi

qs_phase_complete "$phase_id" "$phase_label"
