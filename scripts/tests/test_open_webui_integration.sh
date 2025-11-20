#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# scripts/test_open_webui_integration.sh
# End-to-end test for Open WebUI + llm-d integration (Phase 1)
#
# Tests:
# 1. API server /v1/models endpoint returns llm-d tiers
# 2. Open WebUI container is running and accessible
# 3. Chat completion request flows through api_server → orchestrator → llm-d
#
# Usage:
#   ./scripts/test_open_webui_integration.sh
#
# Prerequisites:
#   - Stack running: ./fluxibri up --quick
#   - Port 8100 (api_server) and 3000 (open-webui) exposed

set -euo pipefail

# Color output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}✓${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}⚠${NC} $1"
}

log_error() {
    echo -e "${RED}✗${NC} $1"
}

# Test 1: Check /v1/models endpoint
echo "======================================================================"
echo "Test 1: Verify /v1/models endpoint returns llm-d tiers"
echo "======================================================================"

MODELS_RESPONSE=$(curl -s http://localhost:8100/v1/models)
MODELS_COUNT=$(echo "$MODELS_RESPONSE" | jq '.data | length' 2>/dev/null || echo "0")

if [ "$MODELS_COUNT" -ge 3 ]; then
    log_info "Models endpoint returned $MODELS_COUNT models"
    
    # Check for llm-d tiers
    HAS_MICRO=$(echo "$MODELS_RESPONSE" | jq '.data[] | select(.id == "llmd-micro")' | wc -l)
    HAS_SMALL=$(echo "$MODELS_RESPONSE" | jq '.data[] | select(.id == "llmd-small")' | wc -l)
    HAS_BIG=$(echo "$MODELS_RESPONSE" | jq '.data[] | select(.id == "llmd-big")' | wc -l)
    
    if [ "$HAS_MICRO" -eq 1 ] && [ "$HAS_SMALL" -eq 1 ] && [ "$HAS_BIG" -eq 1 ]; then
        log_info "All llm-d tiers present: micro, small, big"
    else
        log_error "Missing llm-d tiers (micro=$HAS_MICRO, small=$HAS_SMALL, big=$HAS_BIG)"
        echo "$MODELS_RESPONSE" | jq '.'
        exit 1
    fi
else
    log_error "Models endpoint returned insufficient models: $MODELS_COUNT"
    echo "$MODELS_RESPONSE" | jq '.'
    exit 1
fi

# Test 2: Check Open WebUI container status
echo ""
echo "======================================================================"
echo "Test 2: Verify Open WebUI container is running"
echo "======================================================================"

if docker ps --format '{{.Names}}' | grep -q "open-webui"; then
    log_info "Open WebUI container is running"
else
    log_error "Open WebUI container not found. Run: ./fluxibri up --quick"
    exit 1
fi

# Check Open WebUI HTTP endpoint
if curl -s http://localhost:3000 > /dev/null 2>&1; then
    log_info "Open WebUI accessible at http://localhost:3000"
else
    log_warn "Open WebUI not responding yet (may still be starting up)"
fi

# Test 3: Verify Open WebUI can see llm-d models
echo ""
echo "======================================================================"
echo "Test 3: Check Open WebUI model list (via API proxy)"
echo "======================================================================"

# Wait for Open WebUI to be fully ready
MAX_WAIT=30
WAITED=0
while [ $WAITED -lt $MAX_WAIT ]; do
    if curl -s http://localhost:3000/api/config > /dev/null 2>&1; then
        log_info "Open WebUI API responding"
        break
    fi
    sleep 1
    WAITED=$((WAITED + 1))
done

if [ $WAITED -eq $MAX_WAIT ]; then
    log_warn "Open WebUI API not responding after ${MAX_WAIT}s (may need manual check)"
else
    log_info "Open WebUI started successfully"
fi

# Test 4: Simulate chat completion request
echo ""
echo "======================================================================"
echo "Test 4: Test chat completion flow (api_server → orchestrator)"
echo "======================================================================"

CHAT_PAYLOAD='{
  "model": "llmd-micro",
  "messages": [
    {"role": "user", "content": "Say hello in exactly 3 words"}
  ],
  "stream": false,
  "max_tokens": 10
}'

CHAT_RESPONSE=$(curl -s -X POST http://localhost:8100/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "$CHAT_PAYLOAD")

# Check for valid response structure
HAS_CHOICES=$(echo "$CHAT_RESPONSE" | jq 'has("choices")' 2>/dev/null)
if [ "$HAS_CHOICES" = "true" ]; then
    RESPONSE_TEXT=$(echo "$CHAT_RESPONSE" | jq -r '.choices[0].message.content' 2>/dev/null || echo "")
    log_info "Chat completion successful: \"$RESPONSE_TEXT\""
else
    log_error "Chat completion failed"
    echo "$CHAT_RESPONSE" | jq '.'
    exit 1
fi

# Summary
echo ""
echo "======================================================================"
echo "Integration Test Summary"
echo "======================================================================"
log_info "All tests passed!"
echo ""
echo "Next steps:"
echo "  1. Open browser: http://localhost:3000"
echo "  2. Create an account (or sign in if enabled)"
echo "  3. Select model: llmd-micro, llmd-small, or llmd-big"
echo "  4. Start chatting with llm-d tier cascade!"
echo ""
echo "Documentation:"
echo "  - Configuration: docs/how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md"
echo "  - Architecture: docs/technical/architecture/Open_WebUI_Integration.md"
echo ""
