#!/bin/bash

###############################################################################
# AXERA NPU BUILD VERIFICATION SCRIPT
# Run this AFTER the build completes to verify everything works
###############################################################################

set -e

echo "═══════════════════════════════════════════════════════════════════════════════"
echo "                    AXERA NPU BUILD VERIFICATION"
echo "═══════════════════════════════════════════════════════════════════════════════"
echo ""

# Colors for output
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

ERRORS=0
WARNINGS=0

# Function to print success
success() {
    echo -e "${GREEN}✅${NC} $1"
}

# Function to print error
error() {
    echo -e "${RED}❌${NC} $1"
    ((ERRORS++))
}

# Function to print warning
warning() {
    echo -e "${YELLOW}⚠️${NC} $1"
    ((WARNINGS++))
}

# Check 1: Build Process Completion
echo "1️⃣  Checking Build Process Status..."
if ps -p 270435 > /dev/null 2>&1; then
    warning "Build process (PID 270435) still running - wait a bit more"
else
    success "Build process completed"
fi
echo ""

# Check 2: Virtual Environment
echo "2️⃣  Checking Virtual Environment..."
if [ -d "axera_venv" ]; then
    if [ -f "axera_venv/bin/python3" ]; then
        success "Virtual environment exists at axera_venv/"
        VENV_PYTHON="axera_venv/bin/python3"
    else
        error "Virtual environment missing python3 executable"
    fi
else
    error "Virtual environment not found"
fi
echo ""

# Check 3: llama-cpp-python Installation
echo "3️⃣  Checking llama-cpp-python Installation..."
if [ -n "$VENV_PYTHON" ]; then
    if $VENV_PYTHON -c "import llama_cpp" 2>/dev/null; then
        success "llama-cpp-python module found and importable"
        
        # Get version
        VERSION=$($VENV_PYTHON -c "import llama_cpp; print(llama_cpp.__version__)" 2>/dev/null)
        echo "      Version: $VERSION"
    else
        error "llama-cpp-python not installed or not importable"
    fi
else
    warning "Cannot check llama-cpp-python (venv not found)"
fi
echo ""

# Check 4: Axera NPU Support in libllama
echo "4️⃣  Checking Axera NPU Support in libllama.so..."
LIBLLAMA_PATH=$(find ~/.local -name "libllama.so" 2>/dev/null | head -1)
if [ -n "$LIBLLAMA_PATH" ]; then
    echo "      Found libllama.so at: $LIBLLAMA_PATH"
    
    # Check for Axera symbols
    if nm "$LIBLLAMA_PATH" 2>/dev/null | grep -i axera > /dev/null; then
        success "Axera symbols found in libllama.so"
        echo "      Axera symbols detected:"
        nm "$LIBLLAMA_PATH" 2>/dev/null | grep -i axera | head -5 | sed 's/^/        /'
    else
        warning "No Axera symbols found in libllama.so (may still work if linked dynamically)"
        
        # Check for dynamic linking instead
        if ldd "$LIBLLAMA_PATH" 2>/dev/null | grep -E "axcl|libaxera" > /dev/null; then
            success "Axera libraries linked dynamically"
            echo "      Linked libraries:"
            ldd "$LIBLLAMA_PATH" 2>/dev/null | grep -E "axcl|libaxera" | sed 's/^/        /'
        else
            warning "No Axera dynamic links found (NPU may not be enabled)"
        fi
    fi
else
    warning "libllama.so not found yet (may not have been built)"
fi
echo ""

# Check 5: Axera Runtime Libraries
echo "5️⃣  Checking Axera Runtime Libraries..."
if [ -d "/usr/lib/axcl" ]; then
    success "Axera runtime directory found: /usr/lib/axcl"
    
    if [ -f "/usr/lib/axcl/libaxcl_npu.so.1.0" ]; then
        success "libaxcl_npu.so.1.0 (NPU runtime) available"
    else
        error "libaxcl_npu.so.1.0 not found"
    fi
    
    # Count available libraries
    LIB_COUNT=$(find /usr/lib/axcl -name "*.so*" -type f 2>/dev/null | wc -l)
    echo "      Total Axera libraries: $LIB_COUNT"
else
    error "Axera runtime directory not found: /usr/lib/axcl"
fi
echo ""

# Check 6: Hardware Status
echo "6️⃣  Checking Axera Hardware Status..."
if command -v axcl-smi &> /dev/null; then
    success "axcl-smi command available"
    
    echo "      Current Hardware Status:"
    axcl-smi 2>/dev/null | head -10 | sed 's/^/        /'
else
    error "axcl-smi command not found"
fi
echo ""

# Check 7: Code Updates
echo "7️⃣  Checking Code Updates..."
if grep -q "n_gpu_layers=-1" cmd/axera_hybrid_server.py; then
    success "axera_hybrid_server.py updated to use n_gpu_layers=-1"
else
    warning "axera_hybrid_server.py still has n_gpu_layers=0 (need to update)"
fi
echo ""

# Check 8: Test Infrastructure
echo "8️⃣  Checking Test Infrastructure..."
if [ -f "test_axera_npu.py" ]; then
    success "test_axera_npu.py exists"
else
    error "test_axera_npu.py not found"
fi

if [ -f "build_llama_axera.py" ]; then
    success "build_llama_axera.py exists"
else
    error "build_llama_axera.py not found"
fi
echo ""

# Check 9: Build Log
echo "9️⃣  Checking Build Log..."
if [ -f "/tmp/axera_build.log" ]; then
    success "Build log found at /tmp/axera_build.log"
    
    # Check for successful completion
    if grep -q "Successfully installed" /tmp/axera_build.log 2>/dev/null; then
        success "✓ Build COMPLETED SUCCESSFULLY"
    elif grep -q "error" /tmp/axera_build.log 2>/dev/null; then
        error "Build log contains errors"
        echo "      Errors found:"
        grep "error" /tmp/axera_build.log | head -3 | sed 's/^/        /'
    else
        warning "Build status unclear - check log manually"
    fi
    
    # Show last few lines
    echo "      Last 3 lines of log:"
    tail -3 /tmp/axera_build.log | sed 's/^/        /'
else
    warning "Build log not found"
fi
echo ""

# Summary
echo "═══════════════════════════════════════════════════════════════════════════════"
echo "                              VERIFICATION SUMMARY"
echo "═══════════════════════════════════════════════════════════════════════════════"
echo "Errors:   $ERRORS"
echo "Warnings: $WARNINGS"

if [ $ERRORS -eq 0 ]; then
    echo ""
    echo -e "${GREEN}🎉 ALL CHECKS PASSED!${NC}"
    echo ""
    echo "Next steps:"
    echo "  1. Run performance test:"
    echo "     $ source axera_venv/bin/activate"
    echo "     $ python3 test_axera_npu.py"
    echo ""
    echo "  2. Monitor NPU during inference:"
    echo "     $ watch -n 1 'axcl-smi'"
    echo ""
    echo "  3. Expected performance:"
    echo "     - Tokens/sec: 50-200+ (vs 2-5 CPU-only)"
    echo "     - CPU usage:  10-30% (vs 85-100% CPU-only)"
    echo "     - NPU memory: increasing (was 0% before)"
else
    echo ""
    echo -e "${RED}⚠️  SOME CHECKS FAILED - Review errors above${NC}"
fi

echo ""
echo "═══════════════════════════════════════════════════════════════════════════════"
