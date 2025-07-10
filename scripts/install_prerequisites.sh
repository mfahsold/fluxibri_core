#!/usr/bin/env bash
# install_prerequisites.sh - Install core packages for Fluxibri
# Usage: scripts/install_prerequisites.sh [--yes] [--verbose]
set -euo pipefail

cd "$(dirname "$0")/.."

AUTO_YES=0
VERBOSE=0
for arg in "$@"; do
  case $arg in
    --yes)
      AUTO_YES=1
      ;;
    --verbose)
      VERBOSE=1
      ;;
  esac
done

if (( VERBOSE )); then
  set -x
fi

confirm(){
  if (( AUTO_YES )); then
    return 0
  fi
  read -rp "Install required packages using $1? [y/N] " ans
  [[ $ans =~ ^[Yy]$ ]]
}

os=$(uname)

if [[ $os == Darwin* ]]; then
  if ! command -v brew >/dev/null 2>&1; then
    echo "Homebrew not found. Install it from https://brew.sh first." >&2
    exit 1
  fi
  pkgs=(git git-lfs go cmake pkg-config redis curl)
  brew_flags=()
  if (( VERBOSE )); then
    brew_flags+=( -v )
  fi
  if confirm "brew"; then
    brew update "${brew_flags[@]}"
    brew install "${brew_flags[@]}" "${pkgs[@]}"
  else
    echo "Installation aborted" >&2
    exit 1
  fi
else
  script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  source "$script_dir/sudo_prompt.sh"
  require_sudo
  pkgs=(docker.io docker-buildx-plugin \
    build-essential cmake libcurl4-openssl-dev pkg-config golang-go git git-lfs \
    curl gh gnupg redis-stack-server netcat-openbsd file gcc-aarch64-linux-gnu)
  if ! apt-cache show redis-stack-server >/dev/null 2>&1; then
    codename=$(lsb_release -cs 2>/dev/null || echo jammy)
    echo "▶ Adding packages.redis.io repository for Redis (${codename})"
    curl -fsSL https://packages.redis.io/gpg \
      | sudo gpg --dearmor -o /usr/share/keyrings/redis-archive-keyring.gpg
    echo "deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] https://packages.redis.io/deb ${codename} main" \
      | sudo tee /etc/apt/sources.list.d/redis.list
    sudo apt-get update -y
  fi

  if apt-cache show docker-compose-plugin >/dev/null 2>&1; then
    pkgs+=(docker-compose-plugin)
  elif apt-cache show docker-compose-v2 >/dev/null 2>&1; then
    pkgs+=(docker-compose-v2)
  fi
  apt_bin=apt-get
  if [[ $(id -u) -ne 0 ]]; then
    apt_bin="sudo apt-get"
  fi

  if ! apt-cache show redis-stack-server >/dev/null 2>&1; then
    curl -fsSL https://packages.redis.io/gpg \
      | sudo gpg --dearmor -o /usr/share/keyrings/redis-archive-keyring.gpg
    echo "deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] \
      https://packages.redis.io/deb $(. /etc/os-release && echo $VERSION_CODENAME) main" \
      | sudo tee /etc/apt/sources.list.d/redis.list
    $apt_bin update
  fi
  apt_flags=(update)
  install_flags=(-y)
  if (( VERBOSE )); then

    apt_flags+=( -o Debug::pkgProblemResolver=yes )
    install_flags+=( -o Debug::pkgProblemResolver=yes )

  fi
  if confirm "apt"; then
    $apt_bin "${apt_flags[@]}"
    if ! apt-cache show redis-stack-server >/dev/null 2>&1; then
      echo "⚠ redis-stack-server not found. Falling back to redis-server." >&2
      echo "   Install RediSearch manually via scripts/setup_redisearch.sh" >&2
      pkgs=("${pkgs[@]/redis-stack-server/redis-server}")
    fi
    DEBIAN_FRONTEND=noninteractive $apt_bin install "${install_flags[@]}" "${pkgs[@]}"
  else
    echo "Installation aborted" >&2
    exit 1
  fi
fi

# ensure Docker is running and accessible for the invoking user
user=${SUDO_USER:-$USER}
if command -v docker >/dev/null 2>&1; then
  if ! id -nG "$user" | grep -qw docker; then
    echo "▶ Adding $user to docker group"
    sudo usermod -aG docker "$user"
    echo "ℹ️  Please log out and back in for group changes to take effect"
  fi
  if ! sudo systemctl is-active --quiet docker; then
    echo "▶ Starting Docker"
    sudo systemctl start docker
  fi
fi
