# GPU Abstraction Layer for Warp-Core

This document outlines the implementation plan for a GPU abstraction
layer that enables Warp-Core to utilize different GPU offloading
technologies across various hardware platforms, including NVIDIA (CUDA),
Qualcomm Adreno (Vulkan), Intel (oneVPL/Quick Sync), and AMD (AMF).

# # Problem Statement

Current Warp-Core GPU implementation is tightly coupled to CUDA/NVIDIA
hardware. However, Fluxibri users have diverse GPU ecosystems:

-   **NVIDIA GPUs**: CUDA + NVDEC/NVENC
-   **Qualcomm Adreno**: Vulkan Compute (Turnip driver)
-   **Intel GPUs**: oneVPL/Quick Sync Video
-   **AMD GPUs**: AMF (Advanced Media Framework)
-   **Mobile/Embedded**: Various GPU compute APIs

The solution requires a **GPU abstraction layer** that: 1. Auto-detects
available GPU technologies 2. Provides unified API for GPU operations 3.
Falls back gracefully across different backends 4. Maintains performance
optimizations per platform

# # Architecture Overview

# ## Core Components

    ┌─────────────────────────────────────────────────────────┐
    │                    Warp-Core GPU Layer                  │
    ├─────────────────────────────────────────────────────────┤
    │  ┌─────────────────────────────────────────────────┐    │
    │  │           GPU Abstraction Layer                 │    │
    │  │  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐  │    │
    │  │  │  CUDA   │ │ Vulkan  │ │ oneVPL  │ │   AMF   │  │    │
    │  │  │ Backend │ │ Backend │ │ Backend │ │ Backend │  │    │
    │  │  └─────────┘ └─────────┘ └─────────┘ └─────────┘  │    │
    │  └─────────────────────────────────────────────────┘    │
    ├─────────────────────────────────────────────────────────┤
    │  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐        │
    │  │  NVDEC  │ │ NVJPEG  │ │ cuFFT   │ │ NPP     │        │
    │  │  HW     │ │ Decode  │ │ (IDCT)  │ │ Image   │        │
    │  │  Decode │ │         │ │         │ │ Proc    │        │
    │  └─────────┘ └─────────┘ └─────────┘ └─────────┘        │
    └─────────────────────────────────────────────────────────┘

# ## Abstraction Interfaces

# ### GPUDevice Interface

``` go
type GPUDevice interface {
    // Device information
    Name() string
    Vendor() GPUVendor
    ComputeCapability() string
    MemoryTotal() int64
    MemoryFree() int64

    // Compute operations
    AllocateBuffer(size int64) (GPUBuffer, error)
    CopyToDevice(data []float32) (GPUBuffer, error)
    CopyFromDevice(buffer GPUBuffer) ([]float32, error)

    // Video decode operations
    CreateDecoder(width, height int, format VideoFormat) (VideoDecoder, error)
    DecodeFrame(data []byte) (GPUFrame, error)

    // FFT operations
    CreateFFT(size int) (FFTPlan, error)
    ExecuteFFT(input, output GPUBuffer, direction FFTDirection) error

    // Synchronization
    Synchronize() error
    Destroy()
}
```

# ### GPUBuffer Interface

``` go
type GPUBuffer interface {
    Size() int64
    DevicePointer() unsafe.Pointer
    CopyTo(other GPUBuffer, size int64) error
    CopyToHost(dst []float32) error
    CopyFromHost(src []float32) error
    Release()
}
```

# # Implementation Plan

# ## Phase 1: Core Abstraction Layer

# ### 1.1 Define Common Interfaces

-   Create `pkg/gpu/interface.go` with GPUDevice, GPUBuffer, and
    operation interfaces
-   Define common data types (VideoFormat, FFTDirection, etc.)
-   Establish error types and fallback behaviors

# ### 1.2 GPU Detection and Selection

-   Implement `pkg/gpu/detector.go` for auto-detection of available GPUs
-   Priority-based selection: CUDA → Vulkan → Software fallback
-   Environment variable overrides for manual selection

# ### 1.3 Factory Pattern Implementation

-   Create `pkg/gpu/factory.go` with GPU backend factory
-   Unified initialization with capability reporting
-   Graceful fallback when preferred backend unavailable

# ## Phase 2: Backend Implementations

# ### 2.1 CUDA Backend (Existing)

-   Refactor existing `pkg/warpstore/refine_gpu_cuda.go`
-   Implement GPUDevice interface for NVIDIA GPUs
-   Maintain compatibility with existing NVDEC/NVJPEG/cuFFT code

# ### 2.2 Vulkan Backend (New)

-   Create `pkg/gpu/vulkan/` package for Vulkan Compute
-   Implement GPUDevice interface using Vulkan APIs
-   Integrate with llama.cpp Vulkan backend for testing
-   Support for Adreno GPUs via Turnip driver

# ### 2.3 Software Fallback Backend

-   Create `pkg/gpu/software/` for CPU-based operations
-   Implement all interfaces using optimized CPU routines
-   Ensure compatibility when GPU hardware unavailable

# ## Phase 3: Warp-Core Integration

# ### 3.1 Update Warp-Core GPU Interface

-   Modify `pkg/warpstore/refine_gpu_*.go` to use abstraction layer
-   Replace direct CUDA calls with abstracted GPU operations
-   Maintain performance while adding flexibility

# ### 3.2 Dynamic Backend Selection

-   Auto-detect available GPU technologies at startup
-   Select optimal backend based on hardware capabilities
-   Log selection rationale for troubleshooting

# ### 3.3 Configuration Management

-   Add GPU backend selection to environment variables
-   Support per-operation backend overrides
-   Enable/disable specific GPU technologies

# ## Phase 4: Platform-Specific Optimizations

# ### 4.1 NVIDIA Optimizations

-   Maintain existing CUDA optimizations
-   Add support for newer GPU architectures (Ada, Blackwell)
-   Optimize memory layouts for NVIDIA Tensor Cores

# ### 4.2 Qualcomm Adreno Optimizations

-   Vulkan Compute shader optimization for Adreno architecture
-   Memory access pattern optimization for KGSL
-   Integration with Qualcomm QNN for NPU operations

# ### 4.3 Intel GPU Optimizations

-   oneVPL/Quick Sync Video integration
-   Intel GPU compute optimizations
-   Power management integration

# ### 4.4 AMD GPU Optimizations

-   AMF (Advanced Media Framework) integration
-   ROCm compute optimizations for AMD GPUs
-   Cross-platform compatibility

# # Configuration

# ## Environment Variables

``` bash
# GPU Backend Selection
GPU_BACKEND=auto                   # auto, cuda, vulkan, software
GPU_VENDOR=nvidia                  # nvidia, qualcomm, intel, amd
GPU_DEVICE=0                       # Specific GPU device index

# CUDA Settings (when available)
CUDA_VISIBLE_DEVICES=0             # CUDA device selection
CUDA_MEM_POOL_SIZE=1G              # Memory pool size

# Vulkan Settings (when available)
VULKAN_DEVICE=0                    # Vulkan physical device
VULKAN_QUEUE_COMPUTE=0             # Compute queue index
VK_ICD_FILENAMES=/path/to/icd.json # ICD override

# Performance Settings
GPU_MEMORY_LIMIT=4G                # Maximum GPU memory usage
GPU_COMPUTE_STREAMS=4              # Concurrent compute streams
GPU_ENABLE_PROFILING=false         # Enable GPU profiling

# Fallback Settings
GPU_FALLBACK_ENABLED=true          # Enable fallback to software
GPU_FALLBACK_THRESHOLD_MS=100      # Fallback if GPU slower than threshold
```

# ## Build Tags

``` bash
# Enable specific GPU backends
go build -tags "warp_core,gpu_cuda" ./cmd/fluxibri      # CUDA only
go build -tags "warp_core,gpu_vulkan" ./cmd/fluxibri    # Vulkan only
go build -tags "warp_core,gpu_all" ./cmd/fluxibri       # All backends

# Disable GPU entirely
go build -tags "warp_core" ./cmd/fluxibri               # Software only
```

# # Detection and Selection Logic

# ## Auto-Detection Algorithm

``` go
func DetectOptimalGPUBackend() GPUBackend {
    // 1. Check for CUDA availability (NVIDIA GPUs)
    if cuda := detectCUDA(); cuda.Available() {
        return cuda
    }

    // 2. Check for Vulkan availability (Adreno, Intel, AMD)
    if vulkan := detectVulkan(); vulkan.Available() {
        return vulkan
    }

    // 3. Check for other GPU APIs (oneVPL, AMF)
    if onevpl := detectOneVPL(); onevpl.Available() {
        return onevpl
    }

    // 4. Fall back to software implementation
    return NewSoftwareBackend()
}
```

# ## Platform-Specific Detection

# ### NVIDIA Detection

``` go
func detectCUDA() *CUDABackend {
    if !cuda.RuntimeAvailable() {
        return nil
    }

    devices := cuda.GetDevices()
    if len(devices) == 0 {
        return nil
    }

    return &CUDABackend{devices: devices}
}
```

# ### Vulkan Detection

``` go
func detectVulkan() *VulkanBackend {
    instance := vk.CreateInstance()
    defer instance.Destroy()

    devices := instance.EnumeratePhysicalDevices()
    if len(devices) == 0 {
        return nil
    }

    // Check for compute queue support
    for _, device := range devices {
        if device.SupportsCompute() {
            return &VulkanBackend{device: device}
        }
    }

    return nil
}
```

# # Performance Considerations

# ## Memory Management

-   **Unified Memory Pools**: Abstract memory allocation across GPU
    types
-   **Zero-Copy Operations**: Minimize host-device data transfers
-   **Memory Layout Optimization**: Platform-specific memory layouts

# ## Compute Optimization

-   **Kernel Fusion**: Combine operations to reduce kernel launches
-   **Stream Management**: Concurrent execution across GPU types
-   **Work Group Sizing**: Optimal work group sizes per architecture

# ## Video Decode Optimization

-   **Hardware Decoder Priority**: NVDEC → Vulkan Video → Software
-   **Format Conversion**: Efficient YCbCr → RGB conversion
-   **Batch Processing**: Amortize decode overhead across multiple
    frames

# # Testing Strategy

# ## Unit Tests

-   Test each GPU backend independently
-   Mock GPU unavailability scenarios
-   Verify fallback behavior

# ## Integration Tests

-   End-to-end Warp-Core with different GPU backends
-   Performance regression testing
-   Memory leak detection

# ## Platform Tests

-   NVIDIA GPU test suite (various architectures)
-   Qualcomm Adreno test suite (different SoCs)
-   Intel GPU test suite (integrated and discrete)
-   AMD GPU test suite (RDNA architectures)

# # Migration Strategy

# ## Backward Compatibility

-   Existing CUDA-only deployments continue working
-   New GPU abstraction layer is opt-in via build tags
-   Graceful fallback prevents breaking changes

# ## Rollout Plan

1.  **Phase 1**: Implement abstraction layer with CUDA backend
2.  **Phase 2**: Add Vulkan backend for Adreno support
3.  **Phase 3**: Add oneVPL and AMF backends
4.  **Phase 4**: Performance optimization and tuning

# # Monitoring and Debugging

# ## Metrics Collection

``` prometheus
# GPU backend metrics
gpu_backend_selected{type="cuda|vulkan|software"}
gpu_memory_used_bytes{device="0",type="cuda|vulkan"}
gpu_operation_duration_seconds{operation="decode|fft|refine",backend="cuda|vulkan"}
gpu_fallback_total{reason="unavailable|slower|error"}
```

# ## Debug Logging

``` go
// Enable GPU debug logging
export GPU_DEBUG=true
export GPU_LOG_LEVEL=debug

// Log GPU selection process
export GPU_LOG_SELECTION=true

// Enable GPU operation profiling
export GPU_PROFILE_OPERATIONS=true
```

# # Future Extensions

# ## Additional GPU Technologies

-   **WebGPU**: Browser-based GPU compute
-   **Metal**: Apple GPU compute API
-   **DirectX 12**: Windows GPU compute
-   **OpenCL**: Legacy GPU compute support

# ## Advanced Features

-   **Multi-GPU Support**: Utilize multiple GPUs simultaneously
-   **GPU Memory Pools**: Efficient memory management across operations
-   **Dynamic Backend Switching**: Runtime backend selection based on
    workload

This GPU abstraction layer will enable Warp-Core to deliver optimal
performance across the diverse GPU ecosystem while maintaining the
simplicity and reliability that Fluxibri users expect.
