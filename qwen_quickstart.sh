#!/bin/bash
# QWEN2.5-CODER-3B QUICK START COMMANDS
# Run these commands once the model download completes

set -e

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║                                                                ║"
echo "║  QWEN2.5-CODER-3B DEPLOYMENT - READY TO RUN                   ║"
echo "║                                                                ║"
echo "╚════════════════════════════════════════════════════════════════╝"

# Configuration
MODEL_PATH="$HOME/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf"
SERVER_URL="http://localhost:8080"
TIMEOUT_LOAD=60
TIMEOUT_TEST=120

# Check if model exists
if [ ! -f "$MODEL_PATH" ]; then
    echo "❌ ERROR: Model file not found at $MODEL_PATH"
    echo "   Please wait for download to complete or check file path"
    exit 1
fi

MODEL_SIZE=$(du -h "$MODEL_PATH" | cut -f1)
echo "✓ Model found: $MODEL_SIZE"
echo ""

# Stop any existing servers
echo "Stopping any existing servers..."
pkill -f "axera_hybrid_server" 2>/dev/null || true
sleep 2

# Start server
echo "Starting Qwen2.5-Coder-3B HTTP server..."
cd /home/codeai/fluxibri_core

timeout $TIMEOUT_LOAD python3 cmd/axera_hybrid_server.py \
  --model "$MODEL_PATH" \
  --api-port 8080 \
  > /tmp/qwen_server.log 2>&1 &

SERVER_PID=$!
echo "✓ Server started (PID: $SERVER_PID)"

# Wait for server to be ready
echo "Waiting for model loading..."
sleep 10

# Verify server is responding
echo "Checking server health..."
if curl -s "$SERVER_URL/api/infer" > /dev/null 2>&1; then
    echo "✓ Server is responding"
else
    echo "⚠️  Server may still be loading model..."
    sleep 10
fi

# Build test binary
echo ""
echo "Building test framework..."
cd cmd/test_qwen_coder
go build -o /tmp/test_qwen_coder || {
    echo "❌ Build failed"
    exit 1
}
echo "✓ Test binary ready"

# Run tests
echo ""
echo "═════════════════════════════════════════════════════════════════"
echo "Running Qwen2.5-Coder-3B inference tests..."
echo "═════════════════════════════════════════════════════════════════"
echo ""

timeout $TIMEOUT_TEST /tmp/test_qwen_coder -server "$SERVER_URL"
TEST_RESULT=$?

echo ""
echo "═════════════════════════════════════════════════════════════════"

if [ $TEST_RESULT -eq 0 ]; then
    echo "✅ ALL TESTS PASSED!"
    echo ""
    echo "Real inference is working with Qwen2.5-Coder-3B"
    echo "Model: $MODEL_PATH"
    echo "Server: $SERVER_URL"
    echo "PID: $SERVER_PID"
    echo ""
    echo "Server will continue running. Use: pkill -f axera_hybrid_server"
    echo "to stop it when done."
else
    echo "⚠️  Some tests failed (exit code: $TEST_RESULT)"
    echo "Check logs: tail -50 /tmp/qwen_server.log"
fi

exit $TEST_RESULT
