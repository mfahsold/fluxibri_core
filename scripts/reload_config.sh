#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Streamlined configuration reload script for Fluxibri
# This script properly reloads environment variables from .env and .env.local
# Usage: ./scripts/reload_config.sh [service...]
# If no services specified, reloads all services

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${BLUE}ℹ️  $*${NC}"
}

log_success() {
    echo -e "${GREEN}✅ $*${NC}"
}

log_warn() {
    echo -e "${YELLOW}⚠️  $*${NC}"
}

log_error() {
    echo -e "${RED}❌ $*${NC}"
}

# Load .env.compose for REGISTRY and TAG
if [[ ! -f "$REPO_ROOT/deploy/compose/.env.compose" ]]; then
    log_error ".env.compose not found! Run ./scripts/quickstart.sh first."
    exit 1
fi

# Export variables for docker-compose
set -a
source "$REPO_ROOT/deploy/compose/.env.compose"
set +a

log_info "Configuration reload for Fluxibri stack"
log_info "REGISTRY=$REGISTRY, TAG=$TAG, BACKEND=$FLUXIBRI_BACKEND"

# Services to reload
SERVICES=("$@")
if [[ ${#SERVICES[@]} -eq 0 ]]; then
    # Default: reload core services that use .env configuration
    SERVICES=("orchestrator" "api_server" "retriever")
    log_info "No services specified, reloading: ${SERVICES[*]}"
fi

# Recreate containers with --force-recreate to pick up new env vars
# NOTE: --force-recreate is REQUIRED because env_file changes don't trigger recreation
log_info "Recreating containers to load updated .env and .env.local..."
docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" \
    up -d --force-recreate --no-deps "${SERVICES[@]}"

log_success "Configuration reloaded for: ${SERVICES[*]}"
log_info "Waiting 5 seconds for services to initialize..."
sleep 5

# Verify services are running
log_info "Verifying service status..."
for service in "${SERVICES[@]}"; do
    if docker compose -f "$REPO_ROOT/deploy/compose/docker-compose.yml" ps "$service" | grep -q "Up"; then
        log_success "$service is running"
    else
        log_error "$service failed to start!"
    fi
done

log_success "Configuration reload complete!"
echo ""
log_info "To verify configuration, run:"
echo "  docker inspect fluxibri-<service>-1 --format='{{range .Config.Env}}{{println .}}{{end}}' | grep OLLAMA"
echo ""
log_info "To test inference:"
echo "  curl -X POST http://localhost:8100/v1/chat/completions \\"
echo "    -H 'Content-Type: application/json' \\"
echo "    -d '{\"model\":\"llmd-coding\",\"messages\":[{\"role\":\"user\",\"content\":\"test\"}]}'"
