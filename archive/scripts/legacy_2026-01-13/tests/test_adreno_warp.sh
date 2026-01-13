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
