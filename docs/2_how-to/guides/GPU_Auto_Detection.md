---
title: "GPU Auto-Detection and Setup"
updated: 2026-01-09
---

# GPU Auto-Detection and Setup

# # Overview

Fluxibri now automatically detects GPU hardware during the quickstart
process and runs vendor-specific setup scripts to optimize performance
for Warp-Core and other GPU-accelerated features.

# # Supported GPUs

  --------------------------------------------------------------------------------
  Vendor       Detection Method           Setup Script               Status
  ------------ -------------------------- -------------------------- -------------
  **Qualcomm   `/sys/class/kgsl`, Vulkan  `setup_adreno_vulkan.sh`   ✅
  Adreno**     ICD                                                   Implemented

  **NVIDIA**   lspci, nvidia-smi          `setup_nvidia_cuda.sh`     📝
                                                                     Placeholder

  **AMD**      lspci, rocm-smi            `setup_amd_rocm.sh`        📝
                                                                     Placeholder

  **Intel**    lspci, Level Zero          `setup_intel_oneapi.sh`    📝
                                                                     Placeholder

  **Apple      sysctl, Metal              `setup_apple_metal.sh`     📝
  Silicon**                                                          Placeholder

  **ARM Mali** `/sys/class/misc/mali0`,   `setup_arm_mali.sh`        📝
               lsmod                                                 Placeholder
  --------------------------------------------------------------------------------

# # How It Works

# ## 1. GPU Detection (`scripts/detect_gpu.sh`)

The detection script identifies: - **Vendor**: NVIDIA, AMD, Intel,
Qualcomm, Apple, ARM - **Model**: Specific GPU model (when available) -
**Type**: Integrated or discrete - **Driver**: CUDA, ROCm, Vulkan,
Metal, etc.

Detection methods (in order of preference): 1. `lspci` output parsing
(most reliable on Linux) 2. Vendor-specific device trees
(`/sys/class/kgsl` for Adreno, etc.) 3. Vulkan ICD file inspection 4.
Platform-specific checks (macOS sysctl, etc.)

# ## 2. Automatic Setup Integration

During `./scripts/quickstart.sh --prepare-only` or full quickstart:

``` bash
# After prepare phase completes
🔍 Detecting GPU hardware...
Detected qualcomm GPU: X1-85 (driver: turnip)
Running qualcomm GPU setup script...
✅ qualcomm GPU setup completed
```

The setup process: 1. Runs after the `prepare` phase completes 2. Calls
`detect_gpu.sh` to identify hardware 3. Determines the appropriate setup
script based on vendor 4. Executes the vendor-specific setup (with 60s
timeout) 5. Continues even if setup fails (non-critical)

# ## 3. Vendor-Specific Setup Scripts

Each GPU vendor has a dedicated setup script that: - Checks for required
drivers and tools - Installs missing dependencies (with user consent) -
Configures environment variables - Creates vendor-specific configuration
files - Tests GPU functionality - Provides troubleshooting guidance

# ### Example: Adreno Setup

`scripts/setup_adreno_vulkan.sh`: - Installs `vulkan-tools` and
`mesa-vulkan-drivers` - Verifies Turnip Vulkan driver (Freedreno ICD) -
Creates `~/.fluxibri_adreno.env` with Adreno-specific settings -
Generates `scripts/test_adreno_warp.sh` for testing - Configures
Warp-Core for Vulkan Compute - Sets energy management for mobile GPU

# # Usage

# ## Automatic (Recommended)

Run quickstart as usual - GPU detection happens automatically:

``` bash
./scripts/quickstart.sh
```

# ## Skip GPU Setup

If you want to skip automatic GPU setup:

``` bash
QUICKSTART_SKIP_GPU_SETUP=1 ./scripts/quickstart.sh
```

# ## Manual GPU Setup

Run detection and setup manually:

``` bash
# 1. Detect GPU
./scripts/detect_gpu.sh

# Output example:
# GPU_VENDOR=qualcomm
# GPU_MODEL=X1-85
# GPU_TYPE=integrated
# GPU_DRIVER=turnip

# 2. Get setup script path
SETUP_SCRIPT=$(./scripts/detect_gpu.sh script)

# 3. Run setup script
$SETUP_SCRIPT
```

# ## Force Re-run Setup

GPU setup runs during prepare phase. To force re-run:

``` bash
./scripts/quickstart.sh --force-prepare
```

# # Configuration

# ## Environment Variables

**For quickstart:** - `QUICKSTART_SKIP_GPU_SETUP`: Set to `1` to skip
automatic GPU setup

**GPU-specific (set by setup scripts):** - `GPU_BACKEND`: `cuda`,
`rocm`, `vulkan`, `metal`, etc. - `GPU_VENDOR`: `nvidia`, `amd`,
`intel`, `qualcomm`, `apple`, `arm` - `CTX_STORE`: Set to `warp` for
Warp-Core with GPU - `CUDA_ENABLED`: `true` for NVIDIA CUDA support -
`VULKAN_ADRENO_DETECTED`: `1` for Qualcomm Adreno detection

# ## Vendor Configuration Files

Setup scripts create vendor-specific configuration files:

  -----------------------------------------------------------------------
  Vendor          Configuration File                    Purpose
  --------------- ------------------------------------- -----------------
  Qualcomm        `~/.fluxibri_adreno.env`              Adreno GPU
                                                        settings, Vulkan
                                                        config

  NVIDIA          `~/.fluxibri_nvidia.env`              CUDA settings,
                                                        device selection

  AMD             `~/.fluxibri_amd.env`                 ROCm settings,
                                                        HIP runtime
                                                        config

  Intel           `~/.fluxibri_intel.env`               Level Zero, SYCL
                                                        settings

  Apple           `~/.fluxibri_apple.env`               Metal settings,
                                                        MPS config
  -----------------------------------------------------------------------

Load configuration:

``` bash
source ~/.fluxibri_<vendor>.env
```

# # Detection Script Output Formats

# ## Environment Format (default)

``` bash
$ ./scripts/detect_gpu.sh
GPU_VENDOR=qualcomm
GPU_MODEL=X1-85
GPU_TYPE=integrated
GPU_DRIVER=turnip
```

# ## JSON Format

``` bash
$ ./scripts/detect_gpu.sh json
{
  "GPU_VENDOR": "qualcomm",
  "GPU_MODEL": "X1-85",
  "GPU_TYPE": "integrated",
  "GPU_DRIVER": "turnip"
}
```

# ## Script Path Format

``` bash
$ ./scripts/detect_gpu.sh script
/path/to/fluxibri_core/scripts/setup_adreno_vulkan.sh
```

# # Adding Support for New GPUs

To add support for a new GPU vendor:

# ## 1. Update Detection Logic

Edit `scripts/detect_gpu.sh`:

``` bash
# Add detection case
if <vendor_detection_condition>; then
    vendor="newvendor"
    model=<model_detection>
    type="integrated"  # or "discrete"
    driver=<driver_name>
fi
```

# ## 2. Add Setup Script Path

In `get_gpu_setup_script()`:

``` bash
case "$vendor" in
    newvendor)
        echo "$script_dir/setup_newvendor.sh"
        ;;
# ... existing cases
esac
```

# ## 3. Create Setup Script

Create `scripts/setup_newvendor.sh`:

``` bash
# !/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# NewVendor GPU Setup Script for Fluxibri Warp-Core

set -e

echo "🔧 NewVendor GPU Setup for Fluxibri Warp-Core"
echo "============================================"

# Check for drivers
# Install dependencies
# Configure environment
# Test GPU functionality
# Create config file

echo "✅ NewVendor GPU setup completed!"
```

Make executable:

``` bash
chmod +x scripts/setup_newvendor.sh
```

# ## 4. Document Configuration

Add vendor-specific docs in: -
`docs/2_how-to/guides/GPU_Setup_<Vendor>.md` - Update this document
with new vendor row

# ## 5. Update CHANGELOG

Add entry documenting new GPU support.

# # Troubleshooting

# ## GPU Not Detected

**Symptoms**: Quickstart shows "No GPU detected, using CPU-only mode"

**Solutions**: 1. Check if GPU drivers are installed: - NVIDIA:
`nvidia-smi` - AMD: `rocm-smi` - Qualcomm: `ls /sys/class/kgsl/` -
Intel: `sycl-ls`

2.  Run detection manually with verbose output:

    ``` bash
    bash -x ./scripts/detect_gpu.sh
    ```

3.  Check Vulkan support:

    ``` bash
    vulkaninfo | grep -i gpu
    ```

# ## Setup Script Fails

**Symptoms**: GPU detected but setup fails or times out

**Solutions**: 1. Run setup script manually for better error messages:
`bash    ./scripts/setup_<vendor>.sh`

2.  Check prerequisites for vendor:

    - Qualcomm: `mesa-vulkan-drivers`, `vulkan-tools`
    - NVIDIA: CUDA Toolkit, proprietary drivers
    - AMD: ROCm drivers

3.  Skip GPU setup and configure manually:

    ``` bash
    QUICKSTART_SKIP_GPU_SETUP=1 ./scripts/quickstart.sh
    ```

# ## GPU Detected but Not Used

**Symptoms**: GPU setup succeeds but Fluxibri uses CPU

**Solutions**: 1. Source vendor config file:
`bash    source ~/.fluxibri_<vendor>.env`

2.  Check `CTX_STORE` is set to `warp`:

    ``` bash
    echo $CTX_STORE
# Should show: warp
    ```

3.  Verify Warp-Core is using GPU backend:

    ``` bash
    go run -tags "warp_core,gpu_vulkan" ./cmd/check_gpu.go
    ```

# # Performance Tuning

# ## Energy Modes

GPU setups configure default energy modes optimized for each vendor:

  Mode            GPU Usage   Best For
  --------------- ----------- ----------------------
  `performance`   Maximum     Desktop, plugged-in
  `balanced`      Moderate    General use
  `eco`           Minimal     Battery life, mobile

Change mode:

``` bash
export ENERGY_MODE=performance
```

# ## GPU Memory Budget

Set memory budget for Warp-Core:

``` bash
export WARP_ENERGY_BUDGET=15  # Watts (mobile GPUs)
export WARP_ENERGY_BUDGET=250 # Watts (desktop GPUs)
```

# # See Also

-   [Warp-Core Integration
    Guide](../2_how-to/guides/Warp_Core_Integration.md)
-   [GPU Abstraction
    Layer](../4_explanation/concepts/GPU_Abstraction_Layer.md)
-   [Environment Variables
    Reference](../../3_reference/Environment_Variables_Complete.md)
-   [Quickstart Installation
    Guide](../dev/Developer_Onboarding.md)

# # References

-   **Qualcomm Adreno**: Turnip Vulkan driver (Mesa Freedreno)
-   **NVIDIA**: CUDA Toolkit, Vulkan SDK
-   **AMD**: ROCm Platform, HIP Runtime
-   **Intel**: oneAPI Base Toolkit, Level Zero
-   **Apple**: Metal Performance Shaders (MPS)
-   **ARM Mali**: OpenCL, Vulkan drivers
