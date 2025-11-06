#!/usr/bin/env bash
# Test script to simulate GPU detection with different scenarios

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DETECT_SCRIPT="$SCRIPT_DIR/../detect_gpu.sh"
TMP_DIR="$(mktemp -d -t flux-gpu-detect-XXXXXX)"

cleanup() {
    rm -rf "$TMP_DIR"
}

trap cleanup EXIT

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
mkdir -p "$TMP_DIR/sys/class/kgsl/kgsl-3d0"
echo "740" > "$TMP_DIR/sys/class/kgsl/kgsl-3d0/gpu_model"

# Mock detect_gpu.sh for testing
gpu_stub="$TMP_DIR/test_detect_gpu.sh"
cat > "$gpu_stub" <<'EOF'
#!/usr/bin/env bash
echo "GPU_VENDOR=qualcomm"
echo "GPU_MODEL=Adreno_740"
echo "GPU_TYPE=integrated"
echo "GPU_DRIVER=turnip"
EOF
chmod +x "$gpu_stub"

output=$("$gpu_stub")
echo "$output"

# Get setup script
eval "$output"
setup_script=$("$DETECT_SCRIPT" script 2>/dev/null || echo "Not found")
echo "Setup script would be: $setup_script"
echo ""

# Test 3: Simulate NVIDIA GPU
echo "Test 3: Simulated NVIDIA GPU"
echo "-----------------------------"
nvidia_stub="$TMP_DIR/test_detect_nvidia.sh"
cat > "$nvidia_stub" <<'EOF'
#!/usr/bin/env bash
echo "GPU_VENDOR=nvidia"
echo "GPU_MODEL=RTX_4090"
echo "GPU_TYPE=discrete"
echo "GPU_DRIVER=cuda"
EOF
chmod +x "$nvidia_stub"

output=$("$nvidia_stub")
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

echo "✅ All tests completed"
echo ""
echo "To test with actual Adreno GPU:"
echo "  1. Run quickstart.sh on Snapdragon device"
echo "  2. Observe GPU detection output"
echo "  3. Verify setup_adreno_vulkan.sh is executed"
echo "  4. Check ~/.fluxibri_adreno.env is created"
