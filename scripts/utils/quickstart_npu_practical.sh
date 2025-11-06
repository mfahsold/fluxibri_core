#!/bin/bash
# Practical Quick Start: ax-llm + NPU without complex builds
# Use Docker or pre-built binaries to get inference running FAST

set -euo pipefail

echo "==================================================================="
echo "  ax-llm + Fluxibri NPU Integration - Quick Practical Path"
echo "==================================================================="
echo ""

# Check prerequisites
echo "[1/5] Checking prerequisites..."

# Check for Docker (easiest path for ax-llm)
if command -v docker &> /dev/null; then
    echo "✓ Docker found (will use for ax-llm API server)"
    DOCKER_AVAILABLE=1
else
    echo "⚠ Docker not found (alternative: build locally with CMake)"
    DOCKER_AVAILABLE=0
fi

# Check for curl (for API testing)
if ! command -v curl &> /dev/null; then
    echo "✗ curl not found. Install it: apt install curl"
    exit 1
fi
echo "✓ curl found"

# Check for Python (for integration tests)
if ! command -v python3 &> /dev/null; then
    echo "✗ Python3 not found. Install it: apt install python3"
    exit 1
fi
echo "✓ Python3 found"

# Step 2: Ensure Go backend files exist
echo ""
echo "[2/5] Verifying Go backend files..."

BACKEND_FILE="pkg/worker/backends/axera_llm_wrapper.go"
if [ ! -f "$BACKEND_FILE" ]; then
    echo "✗ Backend wrapper not found: $BACKEND_FILE"
    exit 1
fi
echo "✓ Go backend wrapper exists ($BACKEND_FILE)"

# Step 3: Setup models directory
echo ""
echo "[3/5] Setting up models directory..."

mkdir -p models/ax_llm
echo "✓ models/ax_llm directory ready"

# Step 4: Show Docker option
echo ""
echo "[4/5] NPU API Server Options..."
echo ""
echo "Option A: Use Docker (Easiest)"
if [ "$DOCKER_AVAILABLE" -eq 1 ]; then
    echo "  docker run -p 8000:8000 \\
            -v \$(pwd)/models/ax_llm:/models \\
            axera/ax-llm \\
            main_api --model /models/qwen2.5-1.5b.onnx --port 8000"
else
    echo "  Docker not installed. Install with: apt install docker.io"
fi

echo ""
echo "Option B: Build locally (requires AXCL SDK)"
echo "  cd ../ax-llm"
echo "  cmake -B build -DCMAKE_BUILD_TYPE=Release"
echo "  make -j\$(nproc) -C build"
echo "  ./build/install/bin/main_api --model ../models/ax_llm/qwen2.5-1.5b.onnx"

# Step 5: Show testing command
echo ""
echo "[5/5] Integration Testing..."
echo ""
echo "After starting ax-llm server on port 8000, test with:"
echo ""
echo "  # Direct curl test:"
echo "  curl -X POST http://localhost:8000/completion \\"
echo "    -H 'Content-Type: application/json' \\"
echo "    -d '{\"prompt\": \"What is Python?\", \"max_tokens\": 50}'"
echo ""
echo "  # Python demo:"
echo "  python3 scripts/test/demo_npu_direct.py"
echo ""
echo "  # Integration tests:"
echo "  python3 scripts/test/test_ax_llm_integration.py"

echo ""
echo "==================================================================="
echo ""
echo "Next steps:"
echo "  1. Choose Option A (Docker) or Option B (build locally)"
echo "  2. Start ax-llm server on port 8000"
echo "  3. Run the test commands above"
echo "  4. Build Fluxibri: ./scripts/quickstart.sh"
echo "  5. Deploy: ./fluxibri up"
echo ""
echo "Expected Performance:"
echo "  - TTFT (Time to First Token): ~539ms"
echo "  - Token Rate: 10.6 tok/s"
echo "  - Power: 2-4W (NPU only)"
echo ""
