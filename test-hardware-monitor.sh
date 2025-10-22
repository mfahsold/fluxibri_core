#!/bin/bash
# Quick test of Phase 1 hardware monitoring
# This runs the full pipeline and tests the REST endpoint

set -euo pipefail

cd "$(dirname "$(readlink -f "$0")")"

echo "========================================="
echo "Phase 1 Hardware Monitoring - Full Test"
echo "========================================="
echo ""

# Step 1: Enable hardware monitoring
echo "Step 1: Enable hardware monitoring in .env.local..."
echo "FLUXIBRI_MULTINODE_ENABLED=1" >> .env.local
echo "FLUXIBRI_NODE_ID=test-node-1" >> .env.local
echo "✅ Hardware monitoring enabled"
echo ""

# Step 2: Build
echo "Step 2: Building Fluxibri stack..."
if ./scripts/quickstart.sh --skip-tests; then
    echo "✅ Build successful"
else
    echo "❌ Build failed"
    exit 1
fi
echo ""

# Step 3: Start stack
echo "Step 3: Starting Fluxibri stack..."
echo "(Running in background - check logs in another terminal with: ./fluxibri logs)"
./fluxibri up --quick &
FLUXIBRI_PID=$!
echo "✅ Stack started (PID: $FLUXIBRI_PID)"
echo ""

# Step 4: Wait for services to stabilize
echo "Step 4: Waiting for services to stabilize (30 seconds)..."
sleep 30
echo "✅ Services should be ready"
echo ""

# Step 5: Test REST endpoint
echo "Step 5: Testing REST endpoint..."
echo "GET http://localhost:9000/api/multinode/hardware"
echo ""

if curl -s http://localhost:9000/api/multinode/hardware | jq .; then
    echo ""
    echo "✅ REST endpoint working!"
else
    echo "❌ REST endpoint test failed"
    kill $FLUXIBRI_PID || true
    exit 1
fi
echo ""

# Step 6: Watch metrics
echo "Step 6: Watching metrics update (Ctrl+C to stop)..."
echo ""
echo "Memory usage percentage (should update every 5 seconds):"
watch -n 2 'curl -s http://localhost:9000/api/multinode/hardware | jq .MemoryUsagePercent' || true

echo ""
echo "========================================="
echo "Test complete!"
echo "========================================="
echo ""
echo "To stop the stack, press Ctrl+C or run:"
echo "  ./fluxibri down"
