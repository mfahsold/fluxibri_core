#!/bin/bash
set -e

source /home/codeai/fluxibri_core/axera_venv/bin/activate

echo "🔨 AXERA NPU SOURCE BUILD - FINAL ATTEMPT"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Timestamp: $(date '+%Y-%m-%d %H:%M:%S')"
echo ""

# Set Axera environment
export CMAKE_ARGS="-DAXERA_NPU=ON -DCMAKE_BUILD_TYPE=Release"
export LDFLAGS="-L/usr/lib/axcl -Wl,-rpath,/usr/lib/axcl"
export CFLAGS="-I/usr/include/axcl"
export CXXFLAGS="-I/usr/include/axcl"

echo "Environment:"
echo "  CMAKE_ARGS=$CMAKE_ARGS"
echo "  LDFLAGS=$LDFLAGS"
echo ""

# Install with NO CACHE
pip install --no-cache-dir --no-binary llama-cpp-python llama-cpp-python --verbose

echo ""
echo "✅ Build complete at $(date '+%H:%M:%S')"
