#!/bin/bash
# FLUXIBRI COMPREHENSIVE TESTING SUITE - PHASE 1 CASCADE EXECUTION
# Purpose: Test new worker cascade approach with LocalAI + Ollama backends
# Date: October 23, 2025
# Status: PRODUCTION READY

set -e

PROJECT_DIR="/home/codeai/fluxibri_core"
cd "$PROJECT_DIR"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Logging functions
log_section() { echo -e "\n${BLUE}=== $1 ===${NC}"; }
log_success() { echo -e "${GREEN}✅ $1${NC}"; }
log_info() { echo -e "${BLUE}ℹ️  $1${NC}"; }
log_warning() { echo -e "${YELLOW}⚠️  $1${NC}"; }
log_error() { echo -e "${RED}❌ $1${NC}"; }

# Exit handler
trap 'echo -e "\n${YELLOW}Test interrupted. To restart:${NC} source $(basename "$0")"' INT

###############################################################################
# PART 1: ENVIRONMENT SETUP & VERIFICATION
###############################################################################

log_section "PART 1: Environment Verification"

log_info "Verifying project structure..."
test -f go.mod && log_success "go.mod found" || log_error "go.mod not found"
test -d pkg/orchestrator && log_success "pkg/orchestrator exists" || log_error "pkg/orchestrator missing"
test -d deploy/compose && log_success "deploy/compose exists" || log_error "deploy/compose missing"

log_info "Checking Go version..."
GO_VERSION=$(go version | awk '{print $3}')
log_success "Go version: $GO_VERSION"

log_info "Checking for required files..."
test -f pkg/orchestrator/worker_cascade.go && log_success "worker_cascade.go found" || log_error "worker_cascade.go missing"
test -f pkg/orchestrator/localai_client.go && log_success "localai_client.go found" || log_error "localai_client.go missing"
test -f pkg/orchestrator/inference_client.go && log_success "inference_client.go found" || log_error "inference_client.go missing"

###############################################################################
# PART 2: BUILD VERIFICATION
###############################################################################

log_section "PART 2: Build Status"

log_info "Cleaning build cache..."
go clean -cache -testcache 2>/dev/null || true

log_info "Running: go build ./..."
if go build ./...; then
    log_success "Build successful (0 errors)"
else
    log_error "Build failed - see above for errors"
    exit 1
fi

log_info "Building orchestrator binary..."
go build -o cmd/orchestrator/orchestrator ./cmd/orchestrator/
log_success "Orchestrator binary ready: $(ls -lh cmd/orchestrator/orchestrator | awk '{print $5}')"

log_info "Checking CLI binary..."
test -f fluxibri && log_success "CLI binary found" || log_warning "CLI binary not found (will build on demand)"

###############################################################################
# PART 3: BACKEND SERVICE VERIFICATION
###############################################################################

log_section "PART 3: Backend Services Status"

# Check Docker
if ! command -v docker &> /dev/null; then
    log_error "Docker not found - required for backend services"
    exit 1
fi
log_success "Docker available: $(docker --version)"

# Check Docker Compose
if ! command -v docker-compose &> /dev/null; then
    log_error "Docker Compose not found"
    exit 1
fi
log_success "Docker Compose available: $(docker-compose --version)"

log_info "Checking current Docker containers..."
if docker ps --format "table {{.Names}}\t{{.Status}}" | grep -q "localai\|ollama\|redis"; then
    log_success "Some backend services already running:"
    docker ps --filter "name=localai\|name=ollama\|name=redis" --format "table {{.Names}}\t{{.Status}}"
else
    log_warning "No backend services currently running"
fi

log_info "Checking Docker images..."
for image in "localai" "ollama" "redis"; do
    if docker images | grep -q "$image"; then
        IMG_SIZE=$(docker images | grep "$image" | awk '{print $7}' | head -1)
        log_success "$image image available (size: $IMG_SIZE)"
    else
        log_warning "$image image not found locally (will pull if needed)"
    fi
done

###############################################################################
# PART 4: ENVIRONMENT CONFIGURATION
###############################################################################

log_section "PART 4: Environment Configuration"

log_info "Checking .env files..."
if [ -f .env ]; then
    log_success ".env exists ($(wc -l < .env) lines)"
    log_info "Key variables:"
    grep "FLUXIBRI_BACKEND\|LOCALAI\|OLLAMA\|REDIS" .env | head -5 || log_warning "No backend config found in .env"
else
    log_warning ".env not found"
fi

if [ -f .env.local ]; then
    log_success ".env.local exists (local overrides)"
else
    log_info ".env.local not present (using defaults)"
fi

log_info "Environment variables currently set:"
echo "  FLUXIBRI_BACKEND=${FLUXIBRI_BACKEND:-not set}"
echo "  LOCALAI_ENDPOINT=${LOCALAI_ENDPOINT:-not set}"
echo "  OLLAMA_ENDPOINT=${OLLAMA_ENDPOINT:-not set}"
echo "  REDIS_URL=${REDIS_URL:-not set}"
echo "  LOG_LEVEL=${LOG_LEVEL:-not set}"

###############################################################################
# PART 5: RECOMMENDED TEST SCENARIOS
###############################################################################

log_section "PART 5: Testing Scenarios (Ready to Execute)"

cat << 'EOF'

=== SCENARIO 1: HEALTH CHECK ===
Purpose: Verify backend services and orchestrator connectivity
Command: 
  docker compose -f deploy/compose/docker-compose.yml up -d redis localai
  ./cmd/orchestrator/orchestrator &
  sleep 3
  ./fluxibri ask "system health check"

Expected Output:
  - Orchestrator starts on port 9000
  - LocalAI responds to query
  - Response indicates all systems ready

---

=== SCENARIO 2: SIMPLE QUERY (MICRO TIER) ===
Purpose: Test tier selection and micro worker routing
Query: "What is 2+2?"
Expected:
  - Routing to micro tier (low complexity)
  - Fast response (~4-5s)
  - Correct answer in output
  - Log shows [TIER_SELECTION] tier=micro

Command:
  ./fluxibri ask "What is 2+2?"

---

=== SCENARIO 3: MEDIUM QUERY (SMALL TIER) ===
Purpose: Test small tier routing
Query: "Explain how neural networks learn from training data"
Expected:
  - Routing to small tier (medium complexity)
  - Response time ~8-10s
  - Detailed but concise explanation
  - Log shows [TIER_SELECTION] tier=small

Command:
  ./fluxibri ask "Explain how neural networks learn from training data"

---

=== SCENARIO 4: COMPLEX QUERY (BIG TIER + CASCADE) ===
Purpose: Test cascade execution with big tier and potential escalation
Query: "Design a comprehensive real-time sentiment analysis system..."
Expected:
  - Initial routing to big tier
  - Cascade execution triggered if complexity detected
  - Multiple worker attempts with fallback logic
  - Response time ~15-30s
  - Log shows cascade progression

Command:
  ./fluxibri ask "Design a comprehensive real-time sentiment analysis system with multi-modal support (text, voice, video), edge deployment constraints, microservice architecture, and monitoring. Include data preprocessing, model selection, deployment strategy, scaling considerations, and failure handling."

---

=== SCENARIO 5: GERMAN QUERY (LOCALIZATION TEST) ===
Purpose: Test non-English language support
Query: "erstelle mir ein kurzes Gedicht bitte"
Expected:
  - System handles German input
  - Respects language in response
  - No encoding errors
  - Proper tier routing despite language

Command:
  ./fluxibri ask "erstelle mir ein kurzes Gedicht bitte"

---

=== SCENARIO 6: CASCADE MONITORING ===
Purpose: Monitor cascade metrics and performance
Expected:
  - Prometheus metrics available at :9000/metrics
  - Cascade counters and histograms visible
  - Tier selection distribution recorded

Command:
  # Terminal 1: Start services
  docker compose -f deploy/compose/docker-compose.yml up -d

  # Terminal 2: Start orchestrator
  ./cmd/orchestrator/orchestrator

  # Terminal 3: Query and monitor
  while true; do
    curl -s http://localhost:9000/metrics | grep "fluxibri_" | head -10
    sleep 5
  done

---

=== SCENARIO 7: STRESS TEST (10 CONCURRENT QUERIES) ===
Purpose: Test system under load with parallel requests
Expected:
  - All requests processed correctly
  - No crashes or timeouts
  - Metrics show load distribution
  - Response time degradation < 30%

Command:
  for i in {1..10}; do
    ./fluxibri ask "Query $i: What is the capital of France?" &
  done
  wait

---

=== SCENARIO 8: ERROR HANDLING (INVALID BACKEND) ===
Purpose: Test graceful error handling
Expected:
  - Fallback to alternative backend
  - Clear error messages
  - No system crash

Command:
  LOCALAI_ENDPOINT=http://invalid:9999 ./fluxibri ask "test"

---

=== SCENARIO 9: TIMEOUT HANDLING ===
Purpose: Test timeout behavior with slow responses
Expected:
  - Request timeout after configured duration
  - Clean error message
  - Cascade escalation if applicable

Command:
  # Simulate slow backend (requires test setup)
  ./fluxibri ask "very complex query" --timeout=5

---

=== SCENARIO 10: METRICS VALIDATION ===
Purpose: Verify all metrics are properly recorded
Expected:
  - fluxibri_tier_selections_total present
  - fluxibri_tier_complexity_score present
  - fluxibri_cascade_attempts present
  - All labels and buckets correct

Command:
  # After running some queries:
  curl -s http://localhost:9000/metrics | grep "fluxibri_" | sort

EOF

###############################################################################
# PART 6: QUICK START COMMANDS
###############################################################################

log_section "PART 6: Quick Start Commands"

cat << 'EOF'

🚀 FASTEST WAY TO TEST (3 steps):

  Step 1 - Start Backend Services:
    docker compose -f deploy/compose/docker-compose.yml up -d redis localai

  Step 2 - Start Orchestrator (in separate terminal):
    export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
    ./cmd/orchestrator/orchestrator

  Step 3 - Run Test Queries (in another terminal):
    # Simple query (micro tier)
    ./fluxibri ask "What is 2+2?"

    # Complex query (cascade test)
    ./fluxibri ask "Design a system for..."

    # Check metrics
    curl -s http://localhost:9000/metrics | grep fluxibri_

---

📊 MONITORING SETUP:

  # Terminal for metrics (run after orchestrator starts)
  watch 'curl -s http://localhost:9000/metrics | grep fluxibri_tier'

  # Terminal for logs (shows cascade decisions)
  docker logs -f fluxibri-orchestrator-1 | grep CASCADE

---

🔧 DEVELOPER TEST MODE:

  # Run with verbose output
  export LOG_LEVEL=debug
  ./cmd/orchestrator/orchestrator

  # Monitor in another terminal
  tail -f logs/orchestrator.log | grep -E "TIER_SELECTION|CASCADE|ERROR"

EOF

###############################################################################
# PART 7: TESTING UTILITY FUNCTIONS
###############################################################################

log_section "PART 7: Utility Functions"

cat << 'EOF'

# Function: Wait for service to be ready
wait_for_service() {
    local url=$1
    local max_attempts=30
    local attempt=0
    
    while [ $attempt -lt $max_attempts ]; do
        if curl -s "$url" > /dev/null 2>&1; then
            echo "✅ Service ready at $url"
            return 0
        fi
        attempt=$((attempt + 1))
        echo "⏳ Waiting for $url (attempt $attempt/$max_attempts)"
        sleep 1
    done
    
    echo "❌ Service not ready at $url"
    return 1
}

# Function: Test query and capture metrics
test_query() {
    local query=$1
    local tier=$2
    
    echo "Testing: $query"
    echo "Expected tier: $tier"
    
    response=$(./fluxibri ask "$query" 2>&1)
    
    if echo "$response" | grep -q "tier=$tier"; then
        echo "✅ Correct tier routing"
    else
        echo "⚠️ Tier mismatch (check logs)"
    fi
    
    echo "Response: $response"
}

# Function: Compare response times
benchmark_query() {
    local query=$1
    
    echo "Benchmarking: $query"
    
    start_time=$(date +%s%N)
    ./fluxibri ask "$query" > /dev/null
    end_time=$(date +%s%N)
    
    duration_ms=$(( (end_time - start_time) / 1000000 ))
    echo "Response time: ${duration_ms}ms"
}

# Usage examples:
# 
#   wait_for_service "http://localhost:8080/v1/models"
#   test_query "What is 2+2?" "micro"
#   benchmark_query "Explain AI"

EOF

###############################################################################
# PART 8: VERIFICATION CHECKLIST
###############################################################################

log_section "PART 8: Pre-Testing Checklist"

cat << 'EOF'

Before running tests, verify:

  ✅ System Requirements:
    □ Docker and Docker Compose installed
    □ At least 4GB available RAM
    □ 5GB available disk space
    □ Port 9000 available (orchestrator)
    □ Port 8080 available (LocalAI)
    □ Port 11434 available (Ollama)
    □ Port 6379 available (Redis)

  ✅ Build Status:
    □ go build ./... completes without errors
    □ Orchestrator binary compiles
    □ No linting errors

  ✅ Configuration:
    □ .env file exists
    □ FLUXIBRI_BACKEND set to "localai" or "ollama"
    □ Backend endpoints configured
    □ Models available/configured

  ✅ Backend Services:
    □ Docker daemon running
    □ Redis available (or will start)
    □ LocalAI available (or will pull image)
    □ Ollama available (if configured)

  ✅ Code Changes:
    □ worker_cascade.go present
    □ localai_client.go present
    □ inference_client.go present
    □ All cascade logic integrated

EOF

###############################################################################
# PART 9: PRINT SUMMARY
###############################################################################

log_section "PART 9: Summary & Next Steps"

log_success "Environment verification complete!"

cat << 'EOF'

📋 NEXT STEPS:

  1. Start backend services:
     docker compose -f deploy/compose/docker-compose.yml up -d

  2. Verify services are running:
     docker compose -f deploy/compose/docker-compose.yml ps

  3. Start orchestrator:
     ./cmd/orchestrator/orchestrator

  4. In another terminal, run test queries:
     ./fluxibri ask "What is 2+2?"

  5. Monitor cascade execution:
     curl http://localhost:9000/metrics | grep fluxibri_

  6. Check logs for cascade decisions:
     tail -f logs/orchestrator.log | grep CASCADE

📚 TESTING SCENARIOS AVAILABLE:

  - Scenario 1: Health Check
  - Scenario 2: Simple Query (Micro Tier)
  - Scenario 3: Medium Query (Small Tier)
  - Scenario 4: Complex Query (Cascade)
  - Scenario 5: German Language
  - Scenario 6: Metrics Monitoring
  - Scenario 7: Stress Test (10 concurrent)
  - Scenario 8: Error Handling
  - Scenario 9: Timeout Handling
  - Scenario 10: Metrics Validation

🎯 EXPECTED RESULTS:

  ✅ Build: 0 errors
  ✅ Services: All starting cleanly
  ✅ Queries: Processed with correct tier routing
  ✅ Cascade: Progressive escalation when needed
  ✅ Metrics: All recorded correctly
  ✅ Logs: Clear decision trail visible

Ready to test! Follow the commands above. 🚀

EOF

log_success "Testing script complete!"
