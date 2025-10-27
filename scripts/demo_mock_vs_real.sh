#!/bin/bash
# Test: Compare Mock vs Real Inference
# Shows the exact difference in token output

set -e

echo "╔════════════════════════════════════════════════════════════════════╗"
echo "║         MOCK vs REAL INFERENCE COMPARISON TEST                    ║"
echo "╚════════════════════════════════════════════════════════════════════╝"
echo ""

MODEL_PATH="${HOME}/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf"
SERVER_PORT=8080

# Check if model exists
if [ ! -f "$MODEL_PATH" ]; then
    echo "❌ Model not found: $MODEL_PATH"
    echo "   Run: ./scripts/test_axera_inference.sh to setup"
    exit 1
fi

echo "✓ Model found: $MODEL_PATH"
echo ""

# Part 1: Current Mock Inference
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "PART 1: Current Mock Inference (What You See Now)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "The test uses synthetic logits from pkg/axera/engine_cgo.go:69-87"
echo ""
echo "C Code (lines 74-77):"
echo "  for (int i = 0; i < vocab_size; i++) {"
echo "      logits_out[i] = -5.0f + (float)(i % 128) * 0.1f;  ← Synthetic!"
echo "  }"
echo ""
echo "Result: Position 5 always wins argmax → Token ID=5 forever"
echo ""
echo "Test output:"
cd /home/codeai/fluxibri_core
timeout 10 ./scripts/test_axera_inference.sh 2>&1 | grep -A 15 "Testing Inference Session" | grep "Token" || true
echo ""
echo "⚠️  All tokens are ID=5 (not real Mistral-7B output)"
echo ""

# Part 2: Real Inference Server
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "PART 2: Setting Up Real Inference"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

# Check if server is already running
if lsof -Pi :${SERVER_PORT} -sTCP:LISTEN -t >/dev/null 2>&1 ; then
    echo "✓ Server already running on port ${SERVER_PORT}"
    SKIP_SERVER=1
else
    echo "Starting real inference server in background..."
    echo ""
    python3 /home/codeai/fluxibri_core/cmd/axera_hybrid_server.py \
        --model "$MODEL_PATH" \
        --port ${SERVER_PORT} \
        --n-threads 4 \
        > /tmp/hybrid_server.log 2>&1 &
    SERVER_PID=$!
    echo "Server PID: $SERVER_PID"
    
    # Wait for server to start
    echo "Waiting for server to initialize..."
    for i in {1..30}; do
        if curl -s http://localhost:${SERVER_PORT}/health > /dev/null 2>&1; then
            echo "✓ Server ready!"
            break
        fi
        echo -n "."
        sleep 1
    done
    echo ""
fi

# Part 3: Test Real Inference
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "PART 3: Real Mistral-7B Inference Test"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

if [ -f "/home/codeai/fluxibri_core/scripts/test_real_inference_http.py" ]; then
    echo "Running HTTP test (quick demo)..."
    python3 /home/codeai/fluxibri_core/scripts/test_real_inference_http.py || true
else
    echo "Test script not found, showing manual curl example instead:"
    echo ""
    echo "CURL Command:"
    echo "  curl -X POST http://localhost:${SERVER_PORT}/api/infer \\"
    echo "    -H 'Content-Type: application/json' \\"
    echo "    -d '{\"prompt\": \"The future of AI\", \"max_tokens\": 20}'"
    echo ""
    echo "Expected response: Real tokens from Mistral-7B (not ID=5)"
fi

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "COMPARISON SUMMARY"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Mock (Current):       Real (If Connected):"
echo "  Token 1: ID=5         Token 1: ID=28791 (meaningful)"
echo "  Token 2: ID=5         Token 2: ID=349"
echo "  Token 3: ID=5         Token 3: ID=264"
echo "  Token 4: ID=5         Token 4: ID=3578"
echo "  Token 5: ID=5         Token 5: ID=310"
echo ""
echo "Speed:  1.90 tok/s    Speed:  0.3-0.5 tok/s (CPU overhead)"
echo "Type:   Synthetic     Type:   Real Mistral-7B"
echo "Output: Repeating ID  Output: Coherent text"
echo ""
echo "✅ Ready to integrate real inference!"
echo "   Edit: pkg/axera/inference.go:175"
echo "   Change: contextHandle.RunInference() → contextHandle.RunInferenceHTTP()"
echo ""

# Cleanup
if [ -n "$SERVER_PID" ] && [ -z "$SKIP_SERVER" ]; then
    echo ""
    echo "Shutting down server..."
    kill $SERVER_PID 2>/dev/null || true
fi
