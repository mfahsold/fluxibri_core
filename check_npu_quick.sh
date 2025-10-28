#!/usr/bin/env bash
# Quick NPU Verification Script - Run this to check your system

echo "=========================================="
echo "AXERA NPU vs CPU - QUICK VERIFICATION"
echo "=========================================="
echo ""

echo "📋 CHECKING: NPU Device Files"
if ls /dev/axera* /dev/axe* /dev/npu* 2>/dev/null | grep -q .; then
    echo "✅ NPU DEVICE FOUND:"
    ls -la /dev/axera* /dev/axe* /dev/npu* 2>/dev/null
else
    echo "❌ NO NPU DEVICE FILES FOUND"
fi
echo ""

echo "📋 CHECKING: NPU Kernel Modules"
if lsmod | grep -i 'axera\|npu' | grep -q .; then
    echo "✅ NPU MODULES LOADED:"
    lsmod | grep -i 'axera\|npu'
else
    echo "❌ NO NPU KERNEL MODULES LOADED"
fi
echo ""

echo "📋 CHECKING: NPU Sysfs Entries"
if find /sys -name "*axera*" -o -name "*npu*" 2>/dev/null | grep -q .; then
    echo "✅ NPU SYSFS ENTRIES FOUND:"
    find /sys -name "*axera*" -o -name "*npu*" 2>/dev/null
else
    echo "❌ NO NPU SYSFS ENTRIES FOUND"
fi
echo ""

echo "📋 CHECKING: NPU Build Support in llama.so"
LLAMA_PATH=$(python3 -c "import llama_cpp, os; print(os.path.dirname(llama_cpp.__file__))" 2>/dev/null)/lib/libllama.so
if [ -f "$LLAMA_PATH" ]; then
    if nm "$LLAMA_PATH" 2>/dev/null | grep -i axera | grep -q .; then
        echo "✅ AXERA SYMBOLS FOUND IN LLAMA.SO:"
        nm "$LLAMA_PATH" 2>/dev/null | grep -i axera | head -5
    else
        echo "❌ NO AXERA SYMBOLS IN LLAMA.SO (not compiled with AXERA_NPU=ON)"
    fi
else
    echo "❌ LLAMA.SO NOT FOUND"
fi
echo ""

echo "📋 CHECKING: System Architecture"
ARCH=$(uname -m)
echo "Architecture: $ARCH"
if [ "$ARCH" = "aarch64" ]; then
    echo "✅ ARM 64-bit (compatible with Axera)"
else
    echo "⚠️ Non-ARM architecture"
fi
echo ""

echo "📋 CHECKING: Thermal Zones"
TEMP_COUNT=$(ls /sys/class/thermal/thermal_zone*/temp 2>/dev/null | wc -l)
echo "Found $TEMP_COUNT thermal zones:"
for f in /sys/class/thermal/thermal_zone*/temp; do
    if [ -f "$f" ]; then
        ZONE=$(basename $(dirname $f))
        TEMP=$(cat $f)
        TEMP_C=$((TEMP / 1000))
        echo "  $ZONE: ${TEMP_C}°C"
    fi
done
echo ""

echo "=========================================="
echo "VERDICT"
echo "=========================================="

NPU_DEVICE=0
NPU_MODULE=0
NPU_SYSFS=0
NPU_BUILD=0

ls /dev/axera* /dev/axe* /dev/npu* 2>/dev/null > /dev/null && NPU_DEVICE=1
lsmod | grep -i 'axera\|npu' | grep -q . && NPU_MODULE=1
find /sys -name "*axera*" -o -name "*npu*" 2>/dev/null | grep -q . && NPU_SYSFS=1
nm "$LLAMA_PATH" 2>/dev/null | grep -i axera | grep -q . && NPU_BUILD=1

TOTAL=$((NPU_DEVICE + NPU_MODULE + NPU_SYSFS + NPU_BUILD))

case $TOTAL in
    4)
        echo "🟢 NPU FULLY ACTIVE - All checks passed!"
        ;;
    3)
        echo "🟡 NPU PARTIALLY ACTIVE - 3/4 checks passed"
        ;;
    2)
        echo "🟡 NPU MOSTLY NOT ACTIVE - 2/4 checks passed"
        ;;
    1)
        echo "🔴 NPU NOT ACTIVE - 1/4 checks passed"
        ;;
    0)
        echo "🔴 NPU NOT DETECTED - 0/4 checks passed"
        echo ""
        echo "Summary:"
        echo "  • Device files: ❌"
        echo "  • Kernel modules: ❌"
        echo "  • Sysfs entries: ❌"
        echo "  • Build support: ❌"
        echo ""
        echo "NPU hardware is likely NOT installed or NOT accessible"
        ;;
esac

echo ""
echo "=========================================="
echo "NEXT STEPS"
echo "=========================================="

if [ $TOTAL -eq 0 ]; then
    echo ""
    echo "Option 1: Verify if NPU hardware exists"
    echo "  lspci | grep -i npu"
    echo "  lsusb | grep -i npu"
    echo ""
    echo "Option 2: If hardware exists, install NPU drivers"
    echo "  sudo apt install axera-npu axera-npu-dev"
    echo ""
    echo "Option 3: Rebuild llama.cpp with NPU support"
    echo "  CMAKE_ARGS='-DAXERA_NPU=ON' pip install llama-cpp-python"
    echo ""
    echo "Option 4: Run advanced diagnostic"
    echo "  python3 cmd/diagnose_npu_advanced.py"
else
    echo "✅ NPU appears to be configured. Run inference test to verify speed."
fi

echo ""
echo "=========================================="
echo ""
