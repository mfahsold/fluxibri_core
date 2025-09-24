#!/usr/bin/env bash
# Install baseline system packages required for Quickstart builds.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

DRY_RUN=0
REDIS_REPO_CODENAME=""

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

ensure_redis_repo() {
  if ! command -v apt-get >/dev/null 2>&1; then
    return
  fi
  if command -v apt-cache >/dev/null 2>&1 && apt-cache show redis-stack-server >/dev/null 2>&1; then
    return
  fi

  local codename=""
  if command -v lsb_release >/dev/null 2>&1; then
    codename=$(lsb_release -cs 2>/dev/null || true)
  fi
  if [[ -z $codename && -f /etc/os-release ]]; then
    codename=$(grep -E '^VERSION_CODENAME=' /etc/os-release | cut -d'=' -f2)
  fi
  if [[ -z $codename ]]; then
    codename="jammy"
  fi

  local supported=(bookworm bullseye buster focal jammy noble)
  local fallback="jammy"
  local supported_flag=0
  for item in "${supported[@]}"; do
    if [[ $item == "$codename" ]]; then
      supported_flag=1
      break
    fi
  done
  if (( supported_flag == 0 )); then
    flux_log_warn "Redis packages not published for '${codename}'; using '${fallback}' repository instead"
    codename="$fallback"
  elif [[ $codename == "noble" ]]; then
    # packages.redis.io currently lacks Ubuntu noble builds (2025-09); fall back to jammy
    flux_log_warn "Redis packages for 'noble' not yet available; using 'jammy' repository"
    codename="jammy"
  fi

  REDIS_REPO_CODENAME="$codename"

  flux_log_info "Adding packages.redis.io repository for Redis (${codename})"

  local keyring="/usr/share/keyrings/redis-archive-keyring.gpg"
  local list_file="/etc/apt/sources.list.d/redis.list"
  local -a sudo_prefix=()
  if (( EUID != 0 )) && command -v sudo >/dev/null 2>&1; then
    sudo_prefix=(sudo)
  fi

  if (( DRY_RUN )); then
    flux_log_info "  Would install Redis apt key into ${keyring}"
    flux_log_info "  Would add packages.redis.io source list ${list_file}"
  else
    if [[ ! -f $keyring ]]; then
      if command -v curl >/dev/null 2>&1; then
        curl -fsSL https://packages.redis.io/gpg | "${sudo_prefix[@]}" gpg --dearmor -o "$keyring"
      else
        flux_log_warn "curl missing – cannot fetch Redis GPG key"
      fi
    fi
    if [[ ! -f $list_file ]]; then
      echo "deb [signed-by=${keyring}] https://packages.redis.io/deb ${codename} main" | "${sudo_prefix[@]}" tee "$list_file" >/dev/null
    fi
  fi
}

install_apt() {
  local -a required=(build-essential pkg-config cmake ffmpeg libcurl4-openssl-dev git git-lfs ccache redis-stack-server)
  local -a missing=()
  for pkg in "${required[@]}"; do
    dpkg -s "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
  done
  if (( ${#missing[@]} == 0 )); then
    flux_log_info "apt prerequisites already satisfied"
    return 0
  fi

  local need_redis_repo=0
  for pkg in "${missing[@]}"; do
    if [[ $pkg == "redis-stack-server" ]]; then
      need_redis_repo=1
      break
    fi
  done

  if (( need_redis_repo )); then
    ensure_redis_repo
  fi

  local -a sudo_prefix=()
  if (( EUID != 0 )) && command -v sudo >/dev/null 2>&1; then
    sudo_prefix=(sudo)
  fi
  run_cmd "${sudo_prefix[@]}" apt-get update -qq

  local -a install_pkgs=("${missing[@]}")
  for i in "${!install_pkgs[@]}"; do
    if [[ ${install_pkgs[$i]} == "redis-stack-server" ]]; then
      if command -v apt-cache >/dev/null 2>&1 && apt-cache show redis-stack-server >/dev/null 2>&1; then
        continue
      fi
      if dpkg -s redis-server >/dev/null 2>&1; then
        flux_log_info "redis-stack-server unavailable; redis-server already installed"
        unset 'install_pkgs[$i]'
        continue
      fi
      flux_log_warn "redis-stack-server unavailable on this distribution; falling back to redis-server"
      install_pkgs[$i]="redis-server"
    fi
  done

  if (( ${#install_pkgs[@]} == 0 )); then
    flux_log_info "apt prerequisites already satisfied"
    return 0
  fi

  log_install "apt" "${install_pkgs[@]}"
  run_cmd "${sudo_prefix[@]}" apt-get install -y "${install_pkgs[@]}"
}

install_dnf() {
  local -a required=(gcc-c++ pkgconf-pkg-config cmake ffmpeg libcurl-devel git git-lfs ccache redis)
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
  local -a required=(cmake pkg-config ffmpeg curl git git-lfs ccache redis)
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
