#!/usr/bin/env bash
# ------------------------------------------------------------------------------
# bootstrap_worker_node.sh - Automate initial worker setup on Ubuntu
# ------------------------------------------------------------------------------
set -euo pipefail

if [[ $(id -u) -ne 0 ]]; then
  echo "This script must run as root. Use sudo." >&2
  exit 1
fi

BUILD_USER=${BUILD_USER:-build}
REPO_URL=${REPO_URL:-https://github.com/mfahsold/llm_local.git}
REPO_DIR=/home/${BUILD_USER}/llm_local

log(){ echo "[$(date +%H:%M:%S)] $*"; }

log "Installing base packages"
apt-get update -y
DEBIAN_FRONTEND=noninteractive apt-get install -y \
  docker.io docker-buildx-plugin docker-compose-plugin \
  build-essential cmake golang-go git gh redis-server \
  gcc-aarch64-linux-gnu curl python3

log "Ensuring build user ${BUILD_USER}"
if ! id -u "$BUILD_USER" >/dev/null 2>&1; then
  adduser --disabled-password --gecos "" "$BUILD_USER"
fi
usermod -aG docker "$BUILD_USER"

log "Installing Poetry for ${BUILD_USER}"
if ! su - "$BUILD_USER" -c "command -v poetry" >/dev/null 2>&1; then
  su - "$BUILD_USER" -c "curl -sSL https://install.python-poetry.org | python3 -"
fi

log "Cloning repository"
if [[ ! -d "$REPO_DIR" ]]; then
  su - "$BUILD_USER" -c "git clone $REPO_URL $REPO_DIR"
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
  log "ko not found (optional, used for container builds)"
fi

if command -v k3s >/dev/null 2>&1; then
  log "k3s version: $(k3s --version | head -n1)"
else
  log "k3s not found (optional for Kubernetes setups)"
fi

log "Installed $(docker --version | cut -d',' -f1)"
log "Poetry version: $(su - "$BUILD_USER" -c "poetry --version" 2>/dev/null || echo 'not found')"
log "Repository at $REPO_DIR"

log "Bootstrap complete"
echo "Run network_setup.py and setup_buildx_builder.sh from the repo to finish."
