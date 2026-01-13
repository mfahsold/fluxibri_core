#!/bin/bash

# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# Adreno GPU Setup Script for Fluxibri Warp-Core
# This script helps configure Adreno GPUs for Vulkan Compute with Fluxibri

set -e

echo "🔧 Adreno GPU Setup for Fluxibri Warp-Core"
echo "=========================================="

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Function to print colored output
print_status() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check if we're on ARM64 (Snapdragon)
if [ "$(uname -m)" != "aarch64" ]; then
    print_warning "This script is designed for ARM64 (Snapdragon) systems"
    print_warning "Your system architecture: $(uname -m)"
    echo ""
fi

# Check for Vulkan support
print_status "Checking Vulkan installation..."

if ! command -v vulkaninfo &> /dev/null; then
    print_status "Installing vulkan-tools..."
    sudo apt update
    sudo apt install -y vulkan-tools
fi

# Check Vulkan ICD files
print_status "Checking Vulkan ICD files..."
ICD_PATHS=("/usr/share/vulkan/icd.d" "/etc/vulkan/icd.d" "/usr/local/share/vulkan/icd.d")

VULKAN_AVAILABLE=false
for path in "${ICD_PATHS[@]}"; do
    if [ -d "$path" ]; then
        files=("$path"/*.json)
        if [ ${#files[@]} -gt 0 ]; then
            print_success "Found Vulkan ICD files in $path"
            for file in "${files[@]}"; do
                print_status "  ICD: $(basename "$file")"
                if grep -qi "adreno\|qualcomm\|freedreno\|turnip" "$file" 2>/dev/null; then
                    print_success "  ✓ Adreno/Qualcomm driver detected"
                    VULKAN_AVAILABLE=true
                fi
            done
        fi
    fi
done

if [ "$VULKAN_AVAILABLE" = false ]; then
    print_warning "Adreno Vulkan driver not detected in ICD files"
    print_status "Checking for Turnip driver..."

    # Check if mesa-vulkan-drivers is installed
    if dpkg -l | grep -q mesa-vulkan-drivers; then
        print_success "mesa-vulkan-drivers is installed"
    else
        print_status "Installing mesa-vulkan-drivers for Turnip support..."
        sudo apt install -y mesa-vulkan-drivers
    fi

    # Check for Turnip ICD
    if [ -f "/usr/share/vulkan/icd.d/freedreno_icd.aarch64.json" ]; then
        print_success "Turnip ICD found"
        VULKAN_AVAILABLE=true
    else
        print_warning "Turnip ICD not found at expected location"
    fi
fi

# Test Vulkan functionality
print_status "Testing Vulkan functionality..."
if command -v vulkaninfo &> /dev/null; then
    if vulkaninfo | grep -q "GPU"; then
        print_success "Vulkan is working correctly"
        vulkaninfo | grep -E "(GPU|Device|Driver)" | head -5
    else
        print_warning "Vulkan installed but no GPU detected"
    fi
else
    print_error "vulkaninfo command not found"
fi

# Set up environment variables for Adreno
print_status "Setting up Adreno environment variables..."

# Create or update .env file
ENV_FILE="$HOME/.fluxibri_adreno.env"
cat > "$ENV_FILE" << 'EOF'
# Adreno GPU Configuration for Fluxibri Warp-Core
export GPU_BACKEND=vulkan
export GPU_VENDOR=qualcomm
export VULKAN_ADRENO_DETECTED=1

# Adreno GPU specifications (adjust based on your model)
export ADRENO_MODEL=X1-85
export ADRENO_MEMORY_MB=6144

# Vulkan configuration
export VULKAN_DEVICE=0
export VK_ICD_FILENAMES=/usr/share/vulkan/icd.d/freedreno_icd.aarch64.json

# Warp-Core configuration for Adreno
export CTX_STORE=warp
export WARP_STORE_PATH=context_builder/warp.gob
export CUDA_ENABLED=false
export VULKAN_ENABLED=true
export MEMVID_HWACCEL=vulkan
export GPU_ENABLE_PROFILING=true

# Energy management for mobile GPU
export ENERGY_MODE=balanced
export WARP_ENERGY_BUDGET=15

# Debug settings
export GPU_DEBUG=true
export WARP_DEBUG_VERBOSE=false
EOF

print_success "Created Adreno configuration file: $ENV_FILE"

# Source the configuration
print_status "Loading Adreno configuration..."
set -a
source "$ENV_FILE"
set +a

print_status "Applying balanced energy profile for GPU tuning"
if command -v fluxibri >/dev/null 2>&1; then
    if fluxibri energy mode --mode balanced >/dev/null 2>&1; then
        print_success "Fluxibri energy profile set via CLI"
    else
        print_warning "fluxibri energy mode command failed; keeping ENERGY_MODE export"
    fi
else
    print_warning "fluxibri CLI not found; ENERGY_MODE remains exported in $ENV_FILE"
fi

print_success "Adreno configuration loaded"

# Test GPU detection
print_status "Testing GPU detection..."
go run -tags "warp_core,gpu_vulkan" -c 'package main
import (
    "fmt"
    "github.com/mfahsold/fluxibri_core/pkg/gpu"
)
func main() {
    backend := gpu.DetectOptimalGPUBackend()
    if backend != nil {
        fmt.Printf("Detected GPU backend: %s (%s)\n", backend.Name(), backend.Vendor())
        devices := gpu.GetAllDevices()
        for i, device := range devices {
            fmt.Printf("  Device %d: %s (%d MB)\n", i, device.Name(), device.MemoryTotal()/1024/1024)
        }
    } else {
        fmt.Println("No GPU backend detected")
    }
}' 2>/dev/null || print_warning "GPU detection test needs to be run from fluxibri_core directory"

# Create Adreno-specific Warp-Core test
print_status "Creating Adreno-specific test script..."

cat > "scripts/test_adreno_warp.sh" << 'EOF'
#!/bin/bash
# Test script specifically for Adreno GPU with Warp-Core

echo "🧪 Testing Warp-Core with Adreno GPU"
echo "===================================="

# Load Adreno configuration
set -a
source "$HOME/.fluxibri_adreno.env"
set +a

# Build with Vulkan support
echo "Building Fluxibri with Vulkan support..."
go build -tags "warp_core,gpu_vulkan,memvid_vulkan" ./cmd/fluxibri

# Run GPU detection
echo "Detecting available GPU backends..."
go run -tags "warp_core,gpu_vulkan,memvid_vulkan" -c 'package main
import (
    "fmt"
    "os"
    "github.com/mfahsold/fluxibri_core/pkg/gpu"
)
func main() {
    fmt.Println("Available GPU devices:")
    devices := gpu.GetAllDevices()
    if len(devices) == 0 {
        fmt.Println("  No GPU devices found")
        os.Exit(1)
    }
    for i, device := range devices {
        fmt.Printf("  %d. %s (%s) - %d MB\n", i, device.Name(), device.Vendor(), device.MemoryTotal()/1024/1024)
    }
}'

# Test Warp-Core functionality
echo "Testing Warp-Core functionality..."
go test -tags "warp_core,gpu_vulkan,memvid_vulkan" ./pkg/warpstore -run TestBuildAndQuery -v

echo "✅ Adreno Warp-Core test completed"
EOF

chmod +x "scripts/test_adreno_warp.sh"

print_success "Created Adreno test script: scripts/test_adreno_warp.sh"

# Instructions for user
echo ""
echo "🚀 **Setup Complete!**"
echo ""
echo "To use Warp-Core with your Adreno GPU:"
echo ""
echo "1. **Load configuration automatically**:"
echo "   source $ENV_FILE"
echo ""
echo "2. **Run Adreno-specific tests**:"
echo "   ./scripts/test_adreno_warp.sh"
echo ""
echo "3. **Start Fluxibri with Adreno GPU support**:"
echo "   source $ENV_FILE && ./fluxibri serve"
echo ""
echo "4. **Verify GPU usage**:"
echo "   # Check GPU load (as root):"
echo "   sudo bash -c 'while :; do cat /sys/class/kgsl/kgsl-3d0/gpubusy; sleep 1; done'"
echo ""
echo "📚 **For more information, see**:"
echo "   docs/technical/concepts/GPU_Abstraction_Layer.md"
echo "   docs/technical/guides/Warp_Core_Integration.md"
echo ""
echo "🔧 **Troubleshooting**:"
echo "   - Ensure mesa-vulkan-drivers is installed"
echo "   - Check that Turnip driver is loaded: lsmod | grep freedreno"
echo "   - Verify Vulkan ICD files exist in /usr/share/vulkan/icd.d/"
echo ""
print_success "Adreno GPU setup completed successfully! 🎉"
