#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

echo "🧪 Fluxibri Full Stack Test with All Features"
echo "=============================================="
echo ""

# Load environment
if [ -f .env ]; then
    set -a
    source .env
    set +a
    echo "✅ Loaded .env"
else
    echo "❌ .env file not found!"
    exit 1
fi

# Check prerequisites
echo ""
echo "📋 Checking prerequisites..."
command -v docker >/dev/null 2>&1 || { echo "❌ docker not found"; exit 1; }
command -v curl >/dev/null 2>&1 || { echo "❌ curl not found"; exit 1; }
command -v jq >/dev/null 2>&1 || { echo "⚠️  jq not found (optional)"; }
echo "✅ Prerequisites OK"

# Start stack
echo ""
echo "🚀 Starting stack with 'single' profile..."
docker compose -f deploy/compose/docker-compose.yml \
  -f deploy/compose/docker-compose.override.yml \
  --profile single up -d

echo ""
echo "⏳ Waiting for services to be ready (30s)..."
sleep 30

# Run self-check
echo ""
echo "🔍 Running self-check..."
if ./fluxibri self-check; then
    echo "✅ Self-check passed"
else
    echo "❌ Self-check failed"
    echo "Showing logs..."
    docker compose -f deploy/compose/docker-compose.yml logs --tail 50
    exit 1
fi

# Test API with simple query
echo ""
echo "💬 Testing API with simple query..."
response=$(curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "messages": [{"role": "user", "content": "Say only: Hello from Fluxibri!"}],
    "max_tokens": 20,
    "temperature": 0.3
  }' 2>&1)

if echo "$response" | grep -q "error\|timeout\|refused"; then
    echo "❌ API test failed"
    echo "Response: $response"
    echo ""
    echo "Worker logs:"
    docker compose -f deploy/compose/docker-compose.yml logs worker_small --tail 30
else
    echo "✅ API responding"
    if command -v jq >/dev/null 2>&1; then
        echo "$response" | jq -r '.choices[0].message.content // .response // .' 2>/dev/null || echo "$response"
    else
        echo "$response"
    fi
fi

# Check service status
echo ""
echo "📊 Service Status:"
docker compose -f deploy/compose/docker-compose.yml ps --format "table {{.Name}}\t{{.Status}}\t{{.Ports}}"

# Show active features
echo ""
echo "🎯 Active Features:"
echo "  • Web Research: ${WEB_RESEARCH_ENABLED:-0}"
echo "  • Rerank Provider: ${RERANK_PROVIDER:-llama-server}"
echo "  • Warp Refinement: ${WARP_REFINEMENT_MODE:-pq_then_ycbr}"
echo "  • Log Level: ${LOG_LEVEL:-INFO}"
echo "  • Debug Mode: ${FLUXIBRI_DEBUG:-0}"
echo "  • Self-Verify: ${SELF_VERIFY_SYNC_RETRY:-0}"
echo "  • CTX_TOP_K: ${CTX_TOP_K:-4}"
echo "  • PII Filter: ${WEB_RESEARCH_ENABLE_PII_FILTER:-0}"

# Show monitoring endpoints
echo ""
echo "🔧 Monitoring Endpoints:"
echo "  • API: http://localhost:8100"
echo "  • Prometheus: http://localhost:${PROM_PORT:-8000}"
if [ "${ENABLE_PPROF:-false}" = "true" ]; then
    echo "  • pprof: http://localhost:${PPROF_PORT:-6060}/debug/pprof/"
fi

echo ""
echo "✅ Full stack test complete!"
echo ""
echo "Next steps:"
echo "  - Run: docker compose -f deploy/compose/docker-compose.yml logs -f"
echo "  - Test: curl -X POST http://localhost:8100/v1/chat/completions ..."
echo "  - Monitor: tail -f logs/fluxi.log"
