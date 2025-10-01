#!/bin/bash
# Test script to simulate GPU detection with different scenarios

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DETECT_SCRIPT="$SCRIPT_DIR/../detect_gpu.sh"

echo "🧪 GPU Detection Test Suite"
echo "==========================="
echo ""

# Test 1: No GPU (current system)
echo "Test 1: No GPU detected (actual system)"
echo "---------------------------------------"
output=$("$DETECT_SCRIPT" 2>/dev/null || true)
echo "$output"
echo ""

# Test 2: Simulate Adreno GPU
echo "Test 2: Simulated Qualcomm Adreno GPU"
echo "-------------------------------------"
# Create fake sysfs structure
mkdir -p /tmp/test_gpu/sys/class/kgsl/kgsl-3d0
echo "740" > /tmp/test_gpu/sys/class/kgsl/kgsl-3d0/gpu_model

# Mock detect_gpu.sh for testing
cat > /tmp/test_detect_gpu.sh << 'EOF'
#!/bin/bash
echo "GPU_VENDOR=qualcomm"
echo "GPU_MODEL=Adreno_740"
echo "GPU_TYPE=integrated"
echo "GPU_DRIVER=turnip"
EOF
chmod +x /tmp/test_detect_gpu.sh

output=$(/tmp/test_detect_gpu.sh)
echo "$output"

# Get setup script
eval "$output"
setup_script=$("$DETECT_SCRIPT" script 2>/dev/null || echo "Not found")
echo "Setup script would be: $setup_script"
echo ""

# Test 3: Simulate NVIDIA GPU
echo "Test 3: Simulated NVIDIA GPU"
echo "-----------------------------"
cat > /tmp/test_detect_nvidia.sh << 'EOF'
#!/bin/bash
echo "GPU_VENDOR=nvidia"
echo "GPU_MODEL=RTX_4090"
echo "GPU_TYPE=discrete"
echo "GPU_DRIVER=cuda"
EOF
chmod +x /tmp/test_detect_nvidia.sh

output=$(/tmp/test_detect_nvidia.sh)
echo "$output"
echo ""

# Test 4: Test quickstart integration (dry-run)
echo "Test 4: Quickstart Integration (dry-run)"
echo "----------------------------------------"
echo "If this were running in quickstart.sh after prepare phase:"
echo ""
echo "1. GPU detection would run: ./scripts/detect_gpu.sh"
echo "2. Output would be parsed: eval \"\$gpu_info\""
echo "3. For Adreno: GPU_VENDOR=qualcomm, GPU_MODEL=Adreno_740"
echo "4. Setup script would be found: ./scripts/setup_adreno_vulkan.sh"
echo "5. Script would execute with 60s timeout"
echo "6. On success: ✅ qualcomm GPU setup completed"
echo "7. On failure: ⚠️  GPU setup timed out or failed (non-critical, continuing)"
echo ""

# Cleanup
rm -rf /tmp/test_gpu
rm -f /tmp/test_detect_gpu.sh /tmp/test_detect_nvidia.sh

echo "✅ All tests completed"
echo ""
echo "To test with actual Adreno GPU:"
echo "  1. Run quickstart.sh on Snapdragon device"
echo "  2. Observe GPU detection output"
echo "  3. Verify setup_adreno_vulkan.sh is executed"
echo "  4. Check ~/.fluxibri_adreno.env is created"
