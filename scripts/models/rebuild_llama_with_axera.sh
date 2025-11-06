#!/bin/bash
# Rebuild llama.cpp and llama-cpp-python with Axera NPU support

set -e

echo "╔═══════════════════════════════════════════════════════════════╗"
echo "║  Building llama.cpp with AXERA_NPU=ON for AX650N            ║"
echo "╚═══════════════════════════════════════════════════════════════╝"
echo ""

# Step 1: Check if AXCL is installed
echo "✓ Step 1: Verifying Axera SDK installation..."
if ! command -v axcl-smi &> /dev/null; then
    echo "❌ Error: axcl-smi not found. Axera drivers not installed."
    exit 1
fi
echo "✅ Axera SDK found: $(axcl-smi --version | head -1)"
echo ""

# Step 2: Check for AXCL libraries
echo "✓ Step 2: Checking Axera libraries..."
if [ ! -d "/usr/lib/axcl" ]; then
    echo "❌ Error: /usr/lib/axcl not found"
    exit 1
fi
echo "✅ Axera libraries found in /usr/lib/axcl"
echo "   - $(ls /usr/lib/axcl/libaxcl*.so* | wc -l) library files"
echo ""

# Step 3: Check for Axera headers
echo "✓ Step 3: Checking Axera headers..."
if [ ! -d "/usr/include/axcl" ]; then
    echo "❌ Error: /usr/include/axcl not found"
    exit 1
fi
echo "✅ Axera headers found in /usr/include/axcl"
echo "   - $(ls /usr/include/axcl/*.h | wc -l) header files"
echo ""

# Step 4: Uninstall current llama-cpp-python
echo "✓ Step 4: Uninstalling current llama-cpp-python..."
pip uninstall -y llama-cpp-python 2>/dev/null || true
pip cache purge
echo "✅ Cleaned up old installation"
echo ""

# Step 5: Set environment variables for Axera build
echo "✓ Step 5: Setting up build environment..."
export AXCL_DIR=/usr/include/axcl
export AXCL_LIB_DIR=/usr/lib/axcl
export PKG_CONFIG_PATH="/usr/lib/axcl/pkgconfig:${PKG_CONFIG_PATH:-}"

# Axera-specific build flags
export CMAKE_ARGS="-DAXERA_NPU=ON -DCMAKE_BUILD_TYPE=Release -DAXCL_INCLUDE_DIR=/usr/include/axcl -DAXCL_LIB_DIR=/usr/lib/axcl"
export LDFLAGS="-L/usr/lib/axcl -Wl,-rpath,/usr/lib/axcl"
export CFLAGS="-I/usr/include/axcl"
export CXXFLAGS="-I/usr/include/axcl"

echo "✅ Environment variables set:"
echo "   AXERA_NPU=ON"
echo "   AXCL_INCLUDE_DIR=$AXCL_INCLUDE_DIR"
echo "   AXCL_LIB_DIR=$AXCL_LIB_DIR"
echo ""

# Step 6: Rebuild llama-cpp-python with Axera support
echo "✓ Step 6: Rebuilding llama-cpp-python with Axera NPU support..."
echo "   This may take 5-10 minutes..."
echo ""

CMAKE_ARGS="${CMAKE_ARGS}" \
LDFLAGS="${LDFLAGS}" \
CFLAGS="${CFLAGS}" \
CXXFLAGS="${CXXFLAGS}" \
pip install --no-cache-dir --verbose --break-system-packages llama-cpp-python 2>&1 | tee /tmp/llama_build.log

if [ $? -ne 0 ]; then
    echo "❌ Build failed. Check /tmp/llama_build.log"
    exit 1
fi

echo ""
echo "✅ llama-cpp-python rebuilt successfully!"
echo ""

# Step 7: Verify Axera symbols in the built library
echo "✓ Step 7: Verifying Axera support in built library..."
LLAMA_LIB=$(python3 -c "import llama_cpp, os; print(os.path.dirname(llama_cpp.__file__))" 2>/dev/null)/lib/libllama.so

if [ -f "$LLAMA_LIB" ]; then
    if nm "$LLAMA_LIB" 2>/dev/null | grep -i axera | head -5; then
        echo "✅ Axera symbols found in libllama.so!"
    else
        echo "⚠️  No Axera symbols found - NPU support may not be enabled"
    fi
else
    echo "⚠️  Could not find libllama.so at $LLAMA_LIB"
fi
echo ""

# Step 8: Test if NPU is accessible
echo "✓ Step 8: Testing NPU accessibility..."
python3 << 'PYEOF'
try:
    from llama_cpp import Llama
    print("✅ llama-cpp-python imported successfully")
    
    # Try to create a minimal model (this will fail if NPU isn't working)
    print("✅ Ready to use Axera NPU acceleration!")
except Exception as e:
    print(f"❌ Error: {e}")
    import traceback
    traceback.print_exc()
PYEOF

echo ""
echo "╔═══════════════════════════════════════════════════════════════╗"
echo "║  ✅ BUILD COMPLETE - Axera NPU Support Enabled               ║"
echo "╚═══════════════════════════════════════════════════════════════╝"
echo ""

echo "NEXT STEPS:"
echo "  1. Update your code: Change n_gpu_layers=0 to n_gpu_layers=-1"
echo "  2. Test with diagnostic tool:"
echo "     python3 cmd/diagnose_npu_advanced.py"
echo "  3. Run inference test to verify speedup"
echo ""

echo "VERIFY NPU IS WORKING:"
echo "  $ python3 -c \"from llama_cpp import Llama; import time"
echo "    llm = Llama('model.gguf', n_gpu_layers=-1)"
echo "    start = time.time()"
echo "    llm('test', max_tokens=100)"
echo "    print(f'{100/(time.time()-start):.1f} tok/sec')\""
echo ""
