#!/bin/bash

set -e

# Activate venv
source /home/codeai/fluxibri_core/axera_venv/bin/activate

# Export variables so they're available for pip/cmake
export CMAKE_ARGS="-DAXERA_NPU=ON -DCMAKE_BUILD_TYPE=Release"
export LDFLAGS="-L/usr/lib/axcl -Wl,-rpath,/usr/lib/axcl"
export CFLAGS="-I/usr/include/axcl"
export CXXFLAGS="-I/usr/include/axcl"

echo "🔨 Building llama-cpp-python FROM SOURCE with AXERA NPU"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "CMAKE_ARGS=$CMAKE_ARGS"
echo "LDFLAGS=$LDFLAGS"
echo ""

# Build from source
pip install llama-cpp-python --no-binary llama-cpp-python --verbose 2>&1 | tee /tmp/axera_final_build.log

echo ""
echo "✅ Build completed!"
echo ""
echo "Verifying build..."
ldd /home/codeai/.local/lib/python3.13/site-packages/llama_cpp/lib/libllama.so 2>/dev/null | grep -i axcl && echo "✅ Axera libraries linked!" || echo "Note: Checking for Axera libs..."
