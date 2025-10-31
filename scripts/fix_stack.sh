#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Emergency stack fix script for Fluxibri
# This script diagnoses and fixes common stack startup issues

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${BLUE}ℹ️  $*${NC}"; }
log_success() { echo -e "${GREEN}✅ $*${NC}"; }
log_warn() { echo -e "${YELLOW}⚠️  $*${NC}"; }
log_error() { echo -e "${RED}❌ $*${NC}"; }

# Load environment
if [[ ! -f "$REPO_ROOT/deploy/compose/.env.compose" ]]; then
    log_error ".env.compose not found! Run ./scripts/quickstart.sh first."
    exit 1
fi

set -a
source "$REPO_ROOT/deploy/compose/.env.compose"
set +a

log_info "Fluxibri Stack Emergency Fix"
echo ""

# Step 1: Check current stack status
log_info "Step 1: Checking current stack status..."
docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" ps

# Step 2: Remove problematic config (WORKER_INSECURE causes startup deadlocks)
log_info "Step 2: Fixing configuration..."
if grep -q "^WORKER_INSECURE=" "$REPO_ROOT/.env.local" 2>/dev/null; then
    log_warn "Removing WORKER_INSECURE from .env.local (causes startup deadlock)"
    sed -i '/^WORKER_INSECURE=/d' "$REPO_ROOT/.env.local"
fi

if grep -q "^GRPC_SKIP_VERIFY=" "$REPO_ROOT/.env.local" 2>/dev/null; then
    log_warn "Removing GRPC_SKIP_VERIFY from .env.local"
    sed -i '/^GRPC_SKIP_VERIFY=/d' "$REPO_ROOT/.env.local"
fi

# Step 3: Stop all services
log_info "Step 3: Stopping all services..."
docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" down

# Step 4: Start services in order (dependencies first)
log_info "Step 4: Starting services in dependency order..."

log_info "Starting Redis..."
docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" up -d redis
sleep 3

log_info "Starting Ollama..."
docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" up -d ollama
sleep 3

log_info "Starting Retriever..."
docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" up -d retriever
sleep 5

log_info "Starting Orchestrator..."
docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" up -d orchestrator
sleep 10

log_info "Starting API Server..."
docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" up -d api_server
sleep 5

# Step 5: Check service health
log_info "Step 5: Checking service health..."
echo ""

check_service() {
    local service=$1
    local status=$(docker ps --filter "name=fluxibri-${service}" --format "{{.Status}}")
    if echo "$status" | grep -q "Up"; then
        log_success "$service: $status"
        return 0
    else
        log_error "$service: $status"
        return 1
    fi
}

FAILED=0
check_service "redis" || FAILED=1
check_service "ollama" || FAILED=1
check_service "retriever" || FAILED=1
check_service "orchestrator" || FAILED=1
check_service "api_server" || FAILED=1

echo ""
if [[ $FAILED -eq 0 ]]; then
    log_success "All services are running!"
    echo ""
    log_info "Testing API endpoint..."
    sleep 3
    
    if curl -s http://localhost:8100/v1/models | jq -e '.data | length > 0' >/dev/null 2>&1; then
        log_success "API server is responding correctly!"
        echo ""
        curl -s http://localhost:8100/v1/models | jq -r '.data[].id'
    else
        log_warn "API server is up but not responding correctly"
        log_info "Check logs: docker logs fluxibri-api_server-1 --tail=50"
    fi
else
    log_error "Some services failed to start. Check logs:"
    echo "  docker logs fluxibri-orchestrator-1 --tail=50"
    echo "  docker logs fluxibri-api_server-1 --tail=50"
    echo "  docker logs fluxibri-retriever-1 --tail=50"
    exit 1
fi
