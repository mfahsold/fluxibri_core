---
title: "Vulkan GPU Support on Ubuntu 24.04"
summary: Intel HD 620 GPU integration fix for Ubuntu 24.04's vulkan-hpp compatibility issue
updated: 2025-10-09
---

# Vulkan GPU Support on Ubuntu 24.04

## Problem Statement

Ubuntu 24.04 ships with vulkan-hpp 1.3.275 which has `DispatchLoaderDynamic` in the `vk::` namespace.
However, llama.cpp assumes that VK_HEADER_VERSION >= 301 means the type moved to `vk::detail::` namespace.

This assumption is **incorrect**. The namespace has NOT changed - `DispatchLoaderDynamic` remains in `vk::` across all tested versions.

## Error Symptoms

```
error: invalid initialization of reference of type 'const vk::DispatchLoaderDynamic&' 
from expression of type 'vk::detail::DispatchLoaderDynamic'
```

## Root Cause

llama.cpp's conditional compilation in `ggml-vulkan.cpp`:

```cpp
#if VK_HEADER_VERSION >= 301
namespace vk::detail { class DispatchLoaderDynamic; }  // WRONG for Ubuntu 24.04!
using vk::detail::DispatchLoaderDynamic;
#else
namespace vk { class DispatchLoaderDynamic; }  // CORRECT
using vk::DispatchLoaderDynamic;
#endif
```

Ubuntu 24.04 has VK_HEADER_VERSION **275** but this is < 301, so it should work. However, the build still fails because the actual namespace location hasn't changed.

## Solution

Fluxibri maintains a patched llama.cpp branch: `fluxibri-vulkan-ubuntu2404-fix`

**Changes made**:
1. Remove the VK_HEADER_VERSION conditional
2. Always use `vk::DispatchLoaderDynamic` (correct namespace)
3. Update `setup_llama_cpp.sh` to checkout the patched branch

**File**: `third_party/llama.cpp/ggml/src/ggml-vulkan/ggml-vulkan.cpp`

```cpp
// FLUXIBRI FIX: Ubuntu 24.04 (vulkan-hpp 1.3.275) has DispatchLoaderDynamic in vk:: namespace
// The upstream llama.cpp check is incorrect. DispatchLoaderDynamic remains in vk:: namespace.
namespace vk { class DispatchLoaderDynamic; }
using vk::DispatchLoaderDynamic;
DispatchLoaderDynamic & ggml_vk_default_dispatcher();
#define VULKAN_HPP_DEFAULT_DISPATCHER ggml_vk_default_dispatcher()
```

## Hardware Tested

- **GPU**: Intel HD Graphics 620 (Kaby Lake GT2)
- **Driver**: Mesa ANV 24.0.9
- **Vulkan Version**: 1.4.305
- **OS**: Ubuntu 24.04.3 LTS
- **vulkan-hpp**: 1.3.275 (VK_HEADER_VERSION 275)

## Verification

After building with the fix:

```bash
# Check Vulkan is enabled
./llama-server --version
# version: 6719 (or later)

# Verify Vulkan symbols
strings llama-server | grep -i vulkan

# Test GPU acceleration
./llama-server -m model.gguf -ngl 999
# Monitor GPU usage: intel_gpu_top
```

## Performance Impact

With Intel HD 620:
- **CPU-only**: ~5-10 tokens/sec (depending on model size)
- **Vulkan GPU**: ~15-25 tokens/sec (2-3x speedup for small models)

## Alternative Workarounds

If you cannot use the patched branch:

### Option 1: CPU-only Build
```bash
export GGML_VULKAN=0
./scripts/setup_llama_cpp.sh --force
```

### Option 2: Downgrade Vulkan Headers (NOT recommended)
```bash
# Risks breaking other system components
sudo apt install libvulkan-dev=1.3.250.*
```

### Option 3: Wait for Upstream Fix
Track llama.cpp issue: https://github.com/ggerganov/llama.cpp/issues/XXXXX

## Related Documentation

- [Multi-Backend Strategy](../architecture/Multi_Backend_Strategy.md) - Long-term GPU backend selection
- [Build Configuration](./Build_Configuration.md) - Parallel build settings
- [Config Pattern Comparison](./Config_Pattern_Comparison.md) - Environment variable handling

## Changelog

- 2025-10-09: Initial fix for Ubuntu 24.04 vulkan-hpp compatibility
- Created `fluxibri-vulkan-ubuntu2404-fix` branch based on llama.cpp b6719
- Modified `setup_llama_cpp.sh` to use patched branch as default

## Future Work

- Submit PR to upstream llama.cpp to fix VK_HEADER_VERSION check
- Add automated tests for Vulkan GPU detection in CI
- Document GPU utilization monitoring (intel_gpu_top, nvidia-smi equivalents)
