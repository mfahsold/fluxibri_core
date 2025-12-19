#!/usr/bin/env bash
# Coordinator Node Setup for Multi-Node Deployment
# Purpose: Prepare coordinator for accepting remote worker connections
# Usage: bash setup_coordinator_multinode.sh
#
# What it does:
#   1. Merges .env.multinode into .env.local
#   2. Regenerates TLS certificates with network IPs
#   3. Configures firewall for worker access
#   4. Rebuilds stack images if needed
#   5. Starts coordinator services

set -euo pipefail

# =============================================================================
# Configuration
# =============================================================================
COORDINATOR_IP="${COORDINATOR_IP:-192.168.2.113}"
NETWORK_CIDR="${NETWORK_CIDR:-192.168.2.0/24}"
PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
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

log_step() {
    echo -e "${BLUE}▶${NC} $1"
}

# =============================================================================
# Checks
# =============================================================================
echo "🎯 Fluxibri Coordinator Multi-Node Setup"
echo "=========================================="
echo ""

cd "$PROJECT_ROOT"

# Check running as correct user (not root)
if [[ $EUID -eq 0 ]]; then
   log_error "Do not run this script as root!"
   echo "Run as regular user; sudo will be used only when needed."
   exit 1
fi

# Check .env.multinode exists
if [[ ! -f ".env.multinode" ]]; then
    log_error ".env.multinode not found!"
    echo "Expected at: ${PROJECT_ROOT}/.env.multinode"
    exit 1
fi
log_info ".env.multinode found"

# Check .env.local exists
if [[ ! -f ".env.local" ]]; then
    log_warn ".env.local not found, copying from .env.example"
    cp .env.example .env.local
fi
log_info ".env.local exists"

# =============================================================================
# Network Configuration
# =============================================================================
echo ""
log_step "Detecting network configuration..."

# Detect coordinator IP
DETECTED_IP=$(hostname -I | awk '{print $1}')
if [[ -n "$DETECTED_IP" ]]; then
    log_info "Detected IP: ${DETECTED_IP}"
    if [[ "$DETECTED_IP" != "$COORDINATOR_IP" ]]; then
        log_warn "Detected IP differs from COORDINATOR_IP in .env.multinode"
        echo "  .env.multinode: ${COORDINATOR_IP}"
        echo "  Detected:       ${DETECTED_IP}"
        read -p "Use detected IP? [y/N]: " USE_DETECTED
        if [[ "$USE_DETECTED" =~ ^[Yy]$ ]]; then
            COORDINATOR_IP="$DETECTED_IP"
            # Update .env.multinode
            sed -i "s/COORDINATOR_IP=.*/COORDINATOR_IP=${COORDINATOR_IP}/" .env.multinode
            log_info "Updated COORDINATOR_IP to ${COORDINATOR_IP}"
        fi
    fi
else
    log_warn "Could not detect IP, using configured: ${COORDINATOR_IP}"
fi

# =============================================================================
# Merge .env.multinode into .env.local
# =============================================================================
echo ""
log_step "Merging multinode configuration..."

# Check if already merged
if grep -q "# MULTINODE CONFIG" .env.local 2>/dev/null; then
    log_warn "Multinode config already merged into .env.local"
    read -p "Re-merge (will overwrite multinode section)? [y/N]: " REMERGE
    if [[ ! "$REMERGE" =~ ^[Yy]$ ]]; then
        log_info "Skipping merge"
    else
        # Remove old multinode section
        sed -i '/# MULTINODE CONFIG START/,/# MULTINODE CONFIG END/d' .env.local
        log_info "Removed old multinode config"
    fi
fi

if [[ ! "$REMERGE" =~ ^[Yy]$ ]] && ! grep -q "# MULTINODE CONFIG" .env.local 2>/dev/null; then
    # Append multinode config
    {
        echo ""
        echo "# MULTINODE CONFIG START (auto-merged on $(date))"
        cat .env.multinode
        echo "# MULTINODE CONFIG END"
    } >> .env.local
    log_info "Multinode config merged into .env.local"
fi

# =============================================================================
# TLS Certificate Regeneration
# =============================================================================
echo ""
log_step "Checking TLS certificates..."

CERT_DIR="${PROJECT_ROOT}/certs"
CA_CERT="${CERT_DIR}/ca.crt"
NEED_REGEN=false

if [[ ! -f "$CA_CERT" ]]; then
    log_warn "CA certificate not found"
    NEED_REGEN=true
else
    # Check if cert includes network IP in SAN
    if openssl x509 -in "$CA_CERT" -noout -text | grep -q "IP Address:${COORDINATOR_IP}"; then
        log_info "CA certificate includes network IP"
    else
        log_warn "CA certificate missing network IP in SAN"
        NEED_REGEN=true
    fi
fi

if [[ "$NEED_REGEN" == true ]]; then
    log_step "Regenerating TLS certificates with network IPs..."
    if [[ -x "scripts/setup_tls.sh" ]]; then
        # Backup old certs
        if [[ -d "$CERT_DIR" ]]; then
            BACKUP_DIR="${CERT_DIR}.backup.$(date +%s)"
            mv "$CERT_DIR" "$BACKUP_DIR"
            log_info "Old certificates backed up to ${BACKUP_DIR}"
        fi
        
        # Generate new certs with network IP
        export TLS_SAN_IP="${COORDINATOR_IP}"
        bash scripts/setup_tls.sh
        log_info "New certificates generated with SAN IP: ${COORDINATOR_IP}"
    else
        log_error "scripts/setup_tls.sh not found or not executable!"
        exit 1
    fi
else
    log_info "TLS certificates OK"
fi

# =============================================================================
# Firewall Configuration
# =============================================================================
echo ""
log_step "Configuring firewall..."

if command -v ufw &> /dev/null; then
    if sudo ufw status | grep -q "Status: active"; then
        log_info "UFW firewall is active"
        
        # Add rules for worker access
        echo "  ├─ Adding rules for worker network..."
        sudo ufw allow from "${NETWORK_CIDR}" to any port 6379 comment 'Fluxibri Redis (workers)' || true
        sudo ufw allow from "${NETWORK_CIDR}" to any port 9000 comment 'Fluxibri Orchestrator gRPC' || true
        sudo ufw allow from "${NETWORK_CIDR}" to any port 9001 comment 'Fluxibri Retriever gRPC' || true
        sudo ufw allow from "${NETWORK_CIDR}" to any port 5000 comment 'Fluxibri Docker Registry' || true
        log_info "Firewall rules added for ${NETWORK_CIDR}"
        
        # Show rules
        echo ""
        echo "Current UFW rules:"
        sudo ufw status numbered | grep -E 'Fluxibri|192.168.2' || true
    else
        log_warn "UFW installed but not active"
        read -p "Enable UFW firewall? [y/N]: " ENABLE_UFW
        if [[ "$ENABLE_UFW" =~ ^[Yy]$ ]]; then
            sudo ufw --force enable
            # Re-run firewall config
            bash "$0" && exit 0
        fi
    fi
else
    log_warn "UFW not installed (firewall configuration skipped)"
    echo "Workers will be able to connect if no other firewall is active."
fi

# =============================================================================
# Redis Configuration Check
# =============================================================================
echo ""
log_step "Checking Redis configuration..."

# Ensure Redis binds to network interface
REDIS_BIND=$(grep REDIS_BIND_HOST .env.local | cut -d'=' -f2 || echo "")
if [[ "$REDIS_BIND" == "0.0.0.0" ]]; then
    log_info "Redis configured to bind to 0.0.0.0 (network accessible)"
else
    log_warn "Redis bind address: ${REDIS_BIND:-not set}"
    echo "For remote workers, Redis must bind to 0.0.0.0"
    echo "Setting REDIS_BIND_HOST=0.0.0.0 in .env.local"
    if grep -q "REDIS_BIND_HOST" .env.local; then
        sed -i 's/REDIS_BIND_HOST=.*/REDIS_BIND_HOST=0.0.0.0/' .env.local
    else
        echo "REDIS_BIND_HOST=0.0.0.0" >> .env.local
    fi
    log_info "Redis bind updated"
fi

# =============================================================================
# Docker Registry Check
# =============================================================================
echo ""
log_step "Checking Docker registry..."

if docker ps --filter "name=flux-registry" --format '{{.Names}}' | grep -q flux-registry; then
    log_info "Docker registry is running"
    
    # Test registry access
    if curl -sf "http://localhost:5000/v2/_catalog" &> /dev/null; then
        log_info "Registry accessible at http://localhost:5000"
    else
        log_warn "Registry running but not accessible"
    fi
else
    log_warn "Docker registry not running"
    echo "Workers need registry to pull images."
    read -p "Start registry now? [Y/n]: " START_REGISTRY
    if [[ ! "$START_REGISTRY" =~ ^[Nn]$ ]]; then
        docker compose -f docker-compose.registry.yml up -d
        sleep 2
        log_info "Registry started"
    fi
fi

# =============================================================================
# Build/Rebuild Stack Images
# =============================================================================
echo ""
log_step "Checking stack images..."

NEED_BUILD=false
for SERVICE in orchestrator retriever worker_small worker_big api_server; do
    IMAGE="localhost:5000/fluxibri-${SERVICE}:latest"
    if docker images --format '{{.Repository}}:{{.Tag}}' | grep -q "^${IMAGE}$"; then
        echo "  ├─ ${SERVICE}: ✓"
    else
        echo "  ├─ ${SERVICE}: ✗ (not found)"
        NEED_BUILD=true
    fi
done

if [[ "$NEED_BUILD" == true ]]; then
    log_warn "Some images missing or outdated"
    read -p "Run quickstart.sh to build images? [Y/n]: " RUN_BUILD
    if [[ ! "$RUN_BUILD" =~ ^[Nn]$ ]]; then
        bash scripts/quickstart.sh --build-only
        log_info "Images built"
    else
        log_warn "Skipping build. Workers may fail to pull images!"
    fi
else
    log_info "All stack images present"
fi

# =============================================================================
# Start Coordinator Stack
# =============================================================================
echo ""
log_step "Starting coordinator stack..."

read -p "Start coordinator now? [Y/n]: " START_NOW
if [[ ! "$START_NOW" =~ ^[Nn]$ ]]; then
    # Check if already running
    if ./fluxibri status &> /dev/null && ./fluxibri status | grep -q "orchestrator.*running"; then
        log_warn "Stack already running"
        read -p "Restart stack with new config? [y/N]: " RESTART
        if [[ "$RESTART" =~ ^[Yy]$ ]]; then
            ./fluxibri down
            sleep 2
            ./fluxibri up --quick --non-interactive &
            STACK_PID=$!
            log_info "Stack restarted (PID: $STACK_PID)"
        fi
    else
        ./fluxibri up --quick --non-interactive &
        STACK_PID=$!
        log_info "Stack starting (PID: $STACK_PID)"
    fi
    
    # Wait for services
    echo "  └─ Waiting for services to start..."
    sleep 10
    
    # Verify
    if docker ps | grep -q "compose-orchestrator"; then
        log_info "Orchestrator container running"
    else
        log_error "Orchestrator not running!"
        echo "Check logs: docker logs compose-orchestrator-1"
    fi
else
    log_info "Skipping stack start"
    echo "Start manually with: ./fluxibri up --quick"
fi

# =============================================================================
# Verification Steps
# =============================================================================
echo ""
echo "✅ Coordinator setup complete!"
echo ""
echo "📊 Verification steps:"
echo "  1. Check coordinator services:"
echo "     ./fluxibri status"
echo ""
echo "  2. Verify Redis accessible from network:"
echo "     redis-cli -h ${COORDINATOR_IP} -a \"\$(grep REDIS_PASSWORD .env.multinode | cut -d'=' -f2)\" PING"
echo ""
echo "  3. Test gRPC orchestrator (from another machine):"
echo "     grpcurl -insecure ${COORDINATOR_IP}:9000 list"
echo ""
echo "  4. Check Docker registry catalog:"
echo "     curl http://${COORDINATOR_IP}:5000/v2/_catalog"
echo ""
echo "🔧 Configuration summary:"
echo "  Coordinator IP: ${COORDINATOR_IP}"
echo "  Network CIDR: ${NETWORK_CIDR}"
echo "  Redis port: 6379"
echo "  Orchestrator gRPC: 9000"
echo "  Retriever gRPC: 9001"
echo "  Registry HTTP: 5000"
echo "  API HTTP: 8100"
echo ""
echo "📝 Next steps:"
echo "  1. Copy worker setup script to remote nodes:"
echo "     scp scripts/setup_worker_node.sh user@worker1:~/"
echo ""
echo "  2. Run worker setup on each node:"
echo "     ssh worker1 'bash ~/setup_worker_node.sh'"
echo ""
echo "  3. Verify workers register:"
echo "     docker exec compose-redis-1 redis-cli -a '\${REDIS_PASSWORD}' KEYS 'services:worker_*:*'"
echo ""
echo "  4. Test multi-node inference:"
echo "     ./fluxibri ask 'What is 2+2?' --tier small"
echo ""

