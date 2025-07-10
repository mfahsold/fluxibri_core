#!/usr/bin/env bash
# ------------------------------------------------------------------------------
# bootstrap_worker_node.sh - Automate initial worker setup on Ubuntu
# ------------------------------------------------------------------------------
set -euo pipefail
if [[ $(id -u) -ne 0 ]]; then
  if command -v sudo >/dev/null; then
    exec sudo "$0" "$@"
  else
    echo "This script requires root privileges" >&2
    exit 1
  fi
fi

BUILD_USER=${BUILD_USER:-build}
REPO_URL=${REPO_URL:-https://github.com/mfahsold/llm_local.git}
REPO_DIR=/home/${BUILD_USER}/llm_local

NO_NETWORK_SETUP=0
NO_BUILDX=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-network-setup)
      NO_NETWORK_SETUP=1
      shift
      ;;
    --no-buildx)
      NO_BUILDX=1
      shift
      ;;
    -h|--help)
      echo "Usage: $0 [--no-network-setup] [--no-buildx]" >&2
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 1
      ;;
  esac
done

log(){ echo "[$(date +%H:%M:%S)] $*"; }

log "Installing base packages"
apt-get update -y
DEBIAN_FRONTEND=noninteractive apt-get install -y \
  docker.io docker-buildx-plugin docker-compose-plugin \
  build-essential cmake golang-go git gh redis-stack-server netcat-openbsd \
  gcc-aarch64-linux-gnu curl python3

log "Ensuring build user ${BUILD_USER}"
if ! id -u "$BUILD_USER" >/dev/null 2>&1; then
  adduser --disabled-password --gecos "" "$BUILD_USER"
fi
usermod -aG docker "$BUILD_USER"


log "Cloning repository"
if [[ ! -d "$REPO_DIR" ]]; then
  su - "$BUILD_USER" -c "git clone --depth 1 $REPO_URL $REPO_DIR"
else
  su - "$BUILD_USER" -c "git -C $REPO_DIR pull --ff-only"
fi

log "Configuring Docker daemon for TCP access"
mkdir -p /etc/docker
if [[ ! -f /etc/docker/daemon.json ]] || ! grep -q 2375 /etc/docker/daemon.json; then
  cat >/etc/docker/daemon.json <<'JSON'
{
  "hosts": ["unix:///var/run/docker.sock", "tcp://0.0.0.0:2375"]
}
JSON
fi
systemctl restart docker

if command -v ko >/dev/null 2>&1; then
  log "ko version: $(ko version | head -n1)"
else
  echo "warning: ko not found in PATH" >&2
fi

if command -v k3s >/dev/null 2>&1; then
  log "k3s version: $(k3s --version | head -n1)"
else
  echo "warning: k3s not found in PATH" >&2
fi

log "Installed $(docker --version | cut -d',' -f1)"
log "Repository at $REPO_DIR"

log "Bootstrap complete"

if [[ $NO_NETWORK_SETUP -eq 0 ]]; then
  log "Running network setup"
  su - "$BUILD_USER" -c "cd $REPO_DIR && go run ./cmd/network_setup --detect"
else
  log "Skipping network setup"
fi

if [[ $NO_BUILDX -eq 0 ]]; then
  log "Joining Buildx builder"
  su - "$BUILD_USER" -c "cd $REPO_DIR && bash scripts/setup_buildx_builder.sh"
else
  log "Skipping Buildx builder setup"
fi

log "All done"
