#!/usr/bin/env bash
# Worker Node Setup Script
# Purpose: One-command setup for Fluxibri remote worker nodes
# Usage: bash setup_worker_node.sh
#
# What it does:
#   1. Creates directory structure
#   2. Detects worker node IP
#   3. Syncs certificates from coordinator
#   4. Pulls Docker image
#   5. Starts worker container
#
# Prerequisites:
#   - Docker installed on this machine
#   - SSH access to coordinator
#   - Coordinator IP and Redis password known

set -euo pipefail

# =============================================================================
# Configuration
# =============================================================================
COORDINATOR_IP="${COORDINATOR_IP:-192.168.2.113}"
COORDINATOR_USER="${COORDINATOR_USER:-$(whoami)}"
COORDINATOR_PATH="${COORDINATOR_PATH:-~/fluxibri_core}"
WORKER_DIR="${WORKER_DIR:-~/fluxibri_worker}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# =============================================================================
# Helper Functions
# =============================================================================
log_info() {
    echo -e "${GREEN}✓${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}⚠${NC} $1"
}

log_error() {
    echo -e "${RED}✗${NC} $1"
}

# =============================================================================
# Checks
# =============================================================================
echo "🚀 Fluxibri Worker Node Setup"
echo "===================================="
echo ""

# Check Docker installed
if ! command -v docker &> /dev/null; then
    log_error "Docker not installed!"
    echo "Install with: curl -fsSL https://get.docker.com | sh"
    exit 1
fi
log_info "Docker installed: $(docker --version | head -1)"

# Check Docker running
if ! docker ps &> /dev/null; then
    log_error "Docker daemon not running!"
    echo "Start with: sudo systemctl start docker"
    exit 1
fi
log_info "Docker daemon running"

# =============================================================================
# Directory Setup
# =============================================================================
echo ""
echo "📁 Creating directory structure..."
mkdir -p "${WORKER_DIR}"/{certs,models,logs}
log_info "Directories created: ${WORKER_DIR}/{certs,models,logs}"

# =============================================================================
# Network Detection
# =============================================================================
echo ""
echo "🌐 Detecting network configuration..."
WORKER_NODE_IP=$(hostname -I | awk '{print $1}')
if [[ -z "$WORKER_NODE_IP" ]]; then
    log_error "Could not detect worker node IP!"
    echo "Manually set with: export WORKER_NODE_IP=192.168.2.XXX"
    exit 1
fi
log_info "Worker node IP: ${WORKER_NODE_IP}"

# Test coordinator reachability
if ping -c 1 -W 1 "$COORDINATOR_IP" &> /dev/null; then
    log_info "Coordinator reachable: ${COORDINATOR_IP}"
else
    log_warn "Coordinator not reachable via ping (may be firewalled)"
fi

# =============================================================================
# File Sync from Coordinator
# =============================================================================
echo ""
echo "🔄 Syncing files from coordinator..."

# Check SSH access
if ! ssh -o ConnectTimeout=5 "${COORDINATOR_USER}@${COORDINATOR_IP}" "exit" &> /dev/null; then
    log_error "Cannot SSH to coordinator: ${COORDINATOR_USER}@${COORDINATOR_IP}"
    echo "Set up SSH keys with: ssh-copy-id ${COORDINATOR_USER}@${COORDINATOR_IP}"
    exit 1
fi
log_info "SSH access confirmed"

# Sync certificates
echo "  ├─ Syncing certificates..."
if rsync -az "${COORDINATOR_USER}@${COORDINATOR_IP}:${COORDINATOR_PATH}/certs/" "${WORKER_DIR}/certs/"; then
    log_info "Certificates synced ($(ls -1 ${WORKER_DIR}/certs/ | wc -l) files)"
else
    log_error "Failed to sync certificates!"
    exit 1
fi

# Copy docker-compose.worker.yml
echo "  ├─ Copying docker-compose.worker.yml..."
if scp "${COORDINATOR_USER}@${COORDINATOR_IP}:${COORDINATOR_PATH}/deploy/compose/docker-compose.worker.yml" \
    "${WORKER_DIR}/docker-compose.yml"; then
    log_info "Docker Compose file copied"
else
    log_error "Failed to copy docker-compose.worker.yml!"
    exit 1
fi

# Copy .env.worker.example
echo "  └─ Copying .env.worker.example..."
if scp "${COORDINATOR_USER}@${COORDINATOR_IP}:${COORDINATOR_PATH}/.env.worker.example" \
    "${WORKER_DIR}/.env.worker.example"; then
    log_info "Environment template copied"
else
    log_warn "Failed to copy .env.worker.example (not critical)"
fi

# =============================================================================
# Environment Configuration
# =============================================================================
echo ""
echo "⚙️  Configuring environment..."

if [[ -f "${WORKER_DIR}/.env.worker" ]]; then
    log_warn ".env.worker already exists, skipping creation"
else
    # Get Redis password from coordinator
    echo "  ├─ Fetching Redis password from coordinator..."
    REDIS_PASSWORD=$(ssh "${COORDINATOR_USER}@${COORDINATOR_IP}" \
        "grep REDIS_PASSWORD ${COORDINATOR_PATH}/.env.multinode | cut -d'=' -f2" 2>/dev/null || echo "")

    if [[ -z "$REDIS_PASSWORD" ]]; then
        log_warn "Could not fetch REDIS_PASSWORD automatically"
        read -p "Enter Redis password from coordinator .env.multinode: " REDIS_PASSWORD
    fi

    # Get Docker TAG from coordinator's environment with enhanced parsing
    echo "  ├─ Fetching Docker TAG from coordinator..."

    # Enhanced TAG retrieval with proper comment trimming and source tracking
    TAG_SSH_OUTPUT=$(ssh "${COORDINATOR_USER}@${COORDINATOR_IP}" "
        # Try .env.local first (highest priority)
        if grep -q '^TAG=' ${COORDINATOR_PATH}/.env.local 2>/dev/null; then
            echo 'SOURCE:.env.local'
            grep '^TAG=' ${COORDINATOR_PATH}/.env.local 2>/dev/null | cut -d'=' -f2 | sed 's/#.*$//' | tr -d '\t '
        # Fallback to .env
        elif grep -q '^TAG=' ${COORDINATOR_PATH}/.env 2>/dev/null; then
            echo 'SOURCE:.env'
            grep '^TAG=' ${COORDINATOR_PATH}/.env 2>/dev/null | cut -d'=' -f2 | sed 's/#.*$//' | tr -d '\t '
        # Last resort: git hash
        elif git --git-dir=${COORDINATOR_PATH}/.git rev-parse --short HEAD &>/dev/null; then
            echo 'SOURCE:git'
            git --git-dir=${COORDINATOR_PATH}/.git rev-parse --short HEAD
        else
            echo 'SOURCE:none'
            echo 'unknown'
        fi
    ")

    # Parse the SSH output
    TAG_SOURCE=$(grep "^SOURCE:" <<< "$TAG_SSH_OUTPUT" | cut -d':' -f2)
    TAG=$(grep -v "^SOURCE:" <<< "$TAG_SSH_OUTPUT" | head -1 | tr -d '\n\r')

    # Validate and warn about TAG=latest (never allowed in workers)
    if [[ "$TAG" == "latest" ]]; then
        TAG="unknown"
        log_warn "❌ Coordinator configured TAG=latest, forcing unknown - update coordinator first!"
    elif [[ "$TAG" == "unknown" && "$TAG_SOURCE" == "none" ]]; then
        log_warn "⚠️  No TAG configured on coordinator - using unknown version"
    elif [[ -z "$TAG" ]]; then
        TAG="unknown"
        log_warn "⚠️  Failed to retrieve TAG from coordinator - using unknown version"
    elif [[ "$TAG_SOURCE" == "git" ]]; then
        log_warn "⚠️  TAG not explicitly set, using coordinator git hash: ${TAG}"
    else
        log_info "✅ TAG='${TAG}' (sourced from coordinator ${TAG_SOURCE})"
    fi

    # Create .env.worker with TAG source documentation
    cat > "${WORKER_DIR}/.env.worker" << EOF
# Worker Node Environment (Auto-generated on $(date))
# TAG (${TAG}) sourced from: coordinator ${TAG_SOURCE}
WORKER_NODE_IP=${WORKER_NODE_IP}
COORDINATOR_IP=${COORDINATOR_IP}
REDIS_PASSWORD=${REDIS_PASSWORD}
WORKER_NODE_ID=worker_small_${WORKER_NODE_IP}
MODEL_CACHE=${WORKER_DIR}/models
SMALL_MODEL_PATH=/models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf
REGISTRY=${COORDINATOR_IP}:5000
TAG=${TAG}
WORKER_HEALTH_PORT=8080
WORKER_HEALTH_ADDR=${WORKER_NODE_IP}:8080
LLAMA_N_THREADS=0
LLAMA_BATCH_SIZE=2048
LLAMA_N_GPU_LAYERS=0
LOG_LEVEL=info
LOG_FORMAT=json
EOF
    log_info ".env.worker created"
fi

# =============================================================================
# Model Download
# =============================================================================
echo ""
echo "📦 Model setup..."
MODEL_DIR="${WORKER_DIR}/models/tinyllama-1.1b-chat"
MODEL_FILE="${MODEL_DIR}/tinyllama-1.1b-chat-v1.0.Q4_0.gguf"

if [[ -f "$MODEL_FILE" ]]; then
    log_info "Model already exists: $MODEL_FILE ($(du -h "$MODEL_FILE" | cut -f1))"
else
    echo "Model not found. Choose download method:"
    echo "  1) Download from Hugging Face (recommended if good internet)"
    echo "  2) Sync from coordinator (recommended if slow internet)"
    echo "  3) Skip (I'll do it manually later)"
    read -p "Choice [1-3]: " CHOICE
    
    case $CHOICE in
        1)
            if command -v huggingface-cli &> /dev/null; then
                mkdir -p "$MODEL_DIR"
                huggingface-cli download TinyLlama/TinyLlama-1.1B-Chat-v1.0 \
                    --local-dir "$MODEL_DIR" \
                    --include "*.gguf"
                log_info "Model downloaded from Hugging Face"
            else
                log_error "huggingface-cli not installed!"
                echo "Install with: pip install huggingface-hub"
                exit 1
            fi
            ;;
        2)
            mkdir -p "$MODEL_DIR"
            rsync -avz --progress \
                "${COORDINATOR_USER}@${COORDINATOR_IP}:${COORDINATOR_PATH}/models/tinyllama-1.1b-chat/" \
                "$MODEL_DIR/"
            log_info "Model synced from coordinator"
            ;;
        3)
            log_warn "Skipping model download. Remember to download before starting worker!"
            ;;
        *)
            log_error "Invalid choice!"
            exit 1
            ;;
    esac
fi

# =============================================================================
# Docker Image Pull
# =============================================================================
echo ""
echo "🐳 Pulling Docker image..."
REGISTRY_URL="${COORDINATOR_IP}:5000/fluxibri-worker_small:${TAG}"

# Test registry access
if curl -sf "http://${COORDINATOR_IP}:5000/v2/_catalog" &> /dev/null; then
    log_info "Docker registry accessible"
else
    log_warn "Docker registry not accessible (coordinator registry may be down)"
fi

# Pull image
if docker pull "$REGISTRY_URL"; then
    log_info "Docker image pulled: $REGISTRY_URL"
else
    log_error "Failed to pull Docker image!"
    echo "Check coordinator registry: docker logs flux-registry"
    echo "TAG used: ${TAG}"
    exit 1
fi

# =============================================================================
# Firewall Configuration
# =============================================================================
echo ""
echo "🔥 Firewall configuration..."
if command -v ufw &> /dev/null && sudo ufw status | grep -q "Status: active"; then
    echo "UFW firewall is active. Configuring rules..."
    sudo ufw allow from "${COORDINATOR_IP}" to any port 8080 comment 'Fluxibri Worker Health'
    log_info "Firewall rule added: Allow coordinator access to port 8080"
else
    log_warn "UFW not active or not installed (firewall configuration skipped)"
fi

# =============================================================================
# Start Worker
# =============================================================================
echo ""
echo "🚀 Starting worker container..."
cd "${WORKER_DIR}"

if docker compose -f docker-compose.yml up -d; then
    log_info "Worker container started"
else
    log_error "Failed to start worker container!"
    echo "Check logs: docker compose -f ${WORKER_DIR}/docker-compose.yml logs"
    exit 1
fi

# Wait for health check
echo "  └─ Waiting for health check..."
sleep 5
if docker ps | grep -q fluxibri-worker_small; then
    log_info "Worker container running"
else
    log_error "Worker container not running!"
    echo "Check logs: docker logs fluxibri-worker_small"
    exit 1
fi

# =============================================================================
# Verification
# =============================================================================
echo ""
echo "✅ Setup complete!"
echo ""
echo "📊 Verification steps:"
echo "  1. Check worker logs:"
echo "     cd ${WORKER_DIR} && docker compose logs -f"
echo ""
echo "  2. Test health endpoint:"
echo "     curl http://${WORKER_NODE_IP}:8080/health"
echo ""
echo "  3. Verify registration (on coordinator):"
echo "     docker exec compose-redis-1 redis-cli -a '\${REDIS_PASSWORD}' KEYS 'services:worker_small:*'"
echo ""
echo "  4. Test inference (from coordinator):"
echo "     ./fluxibri ask 'What is 2+2?' --tier small"
echo ""
echo "🔧 Configuration:"
echo "  Worker directory: ${WORKER_DIR}"
echo "  Worker IP: ${WORKER_NODE_IP}"
echo "  Coordinator IP: ${COORDINATOR_IP}"
echo "  Registry: ${COORDINATOR_IP}:5000"
echo ""
echo "📝 Next steps:"
echo "  - Monitor logs: docker logs -f fluxibri-worker_small"
echo "  - Scale up: Copy this setup to Worker Node 2"
echo "  - Add more workers: docker compose up --scale worker_small=2"
echo ""
