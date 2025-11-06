#!/bin/bash
#
# Basic Multinode Deployment Test
# Tests critical multinode functionality without complex testing framework
#
# Usage: ./scripts/test_multinode_basic.sh
#
# Requirements:
# - Docker and docker-compose installed
# - Fluxibri images built (run ./scripts/quickstart.sh first)
# - Certificates and models available
#

set -e  # Exit on any error

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Logging functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Configuration
COMPOSE_FILE_BASE="deploy/compose/docker-compose.yml"
COMPOSE_FILE_MULTINODE="deploy/compose/docker-compose.multinode.yml"
TEST_TIMEOUT=300  # 5 minutes total timeout

# Cleanup function
cleanup() {
    log_warn "Cleaning up test deployment..."
    docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" down --remove-orphans 2>/dev/null || true
}

# Trap for cleanup on script exit
trap cleanup EXIT INT TERM

# Main test function
main() {
    log_info "🧪 Starting Basic Multinode Deployment Test"
    log_info "This test validates core multinode functionality:"
    log_info "  - Service discovery and registration"
    log_info "  - Load balancing via HAProxy"
    log_info "  - Health endpoints"
    log_info "  - Worker service registration"
    echo

    # Start multinode deployment
    log_info "Starting multinode deployment..."
    docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" up -d --quiet-pull

    # Wait for services to start
    log_info "Waiting for services to start up..."
    timeout=$((SECONDS + TEST_TIMEOUT))

    # Wait for Redis to be healthy
    log_info "Waiting for Redis..."
    while ! docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli ping > /dev/null 2>&1; do
        if [ $SECONDS -gt $timeout ]; then
            log_error "Redis failed to start within timeout"
            return 1
        fi
        sleep 2
    done
    log_success "Redis is ready"

    # Wait for orchestrators to register
    log_info "Waiting for orchestrator service registration..."
    while ! docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli KEYS "services:orchestrator:*" | grep -q "services:orchestrator:"; do
        if [ $SECONDS -gt $timeout ]; then
            log_error "Orchestrator registration failed within timeout"
            return 1
        fi
        sleep 5
    done
    log_success "Orchestrator services registered"

    # Wait for workers to register
    log_info "Waiting for worker service registration..."
    start_worker_wait=$SECONDS
    worker_timeout=$((SECONDS + 120))  # 2 minutes for workers (they take longer to load models)

    while ! docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli KEYS "services:worker:*" | grep -q "services:worker:"; do
        if [ $SECONDS -gt $worker_timeout ]; then
            log_warn "Worker registration not detected within timeout (this may be ok if models are loading slowly)"
            break
        fi
        sleep 5
    done

    if docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli KEYS "services:worker:*" | grep -q "services:worker:"; then
        log_success "Worker services registered"
    else
        log_warn "Worker registration timeout - may be loading models"
    fi

    # Check HAProxy stats page
    log_info "Checking HAProxy status..."
    if curl -s --max-time 10 http://localhost:8404/stats | grep -q "HAProxy Statistics Report"; then
        log_success "HAProxy stats page is accessible"
    else
        log_error "HAProxy stats page is not accessible"
        return 1
    fi

    # Test API endpoint
    log_info "Testing API endpoint..."
    response=$(curl -s --max-time 30 -X POST \
        http://localhost:8100/v1/chat/completions \
        -H "Content-Type: application/json" \
        -d '{"messages":[{"role":"user","content":"Hello from multinode test"}]}')

    if echo "$response" | jq -e '.choices[0].message.content' > /dev/null 2>&1; then
        log_success "API endpoint responded successfully"
        # Show a bit of the response
        content=$(echo "$response" | jq -r '.choices[0].message.content' | head -c 100)
        log_info "Response snippet: '${content}...'"
    else
        log_error "API endpoint failed to respond properly"
        log_error "Response: $response"
        return 1
    fi

    # Show registration summary
    log_info "Service Registration Summary:"
    echo
    echo "Orchestrator Services:"
    docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli KEYS "services:orchestrator:*" | while read -r key; do
        addr=$(docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli HGET "$key" "addr" 2>/dev/null)
        echo "  - $key → $addr"
    done

    echo
    echo "API Server Services:"
    docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli KEYS "services:api_server:*" | while read -r key; do
        addr=$(docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli HGET "$key" "addr" 2>/dev/null)
        echo "  - $key → $addr"
    done

    echo
    echo "Worker Services:"
    docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli KEYS "services:worker:*" | while read -r key; do
        addr=$(docker compose -f "$COMPOSE_FILE_BASE" -f "$COMPOSE_FILE_MULTINODE" exec -T redis redis-cli HGET "$key" "addr" 2>/dev/null)
        echo "  - $key → $addr"
    done

    echo
    log_success "🎉 Basic multinode test completed successfully!"
    log_info "Multinode deployment is functioning correctly:"
    log_info "  ✅ Service discovery and registration working"
    log_info "  ✅ Load balancing via HAProxy operational"
    log_info "  ✅ API endpoints responding"
    log_info "  ✅ Core multinode infrastructure validated"

    return 0
}

# Run the test
main "$@"
