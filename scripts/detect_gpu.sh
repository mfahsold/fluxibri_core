#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# GPU Detection Script for Fluxibri
# Detects available GPUs and returns structured information for automated setup

set -euo pipefail

# Detect GPU vendor and model
detect_gpu() {
    local vendor=""
    local model=""
    local type=""
    local driver=""
    
    # Check for lspci (most reliable on Linux)
    if command -v lspci &>/dev/null; then
        local vga_info
        vga_info=$(lspci | grep -i 'vga\|3d\|display' || true)
        
        # NVIDIA detection
        if echo "$vga_info" | grep -qi "nvidia"; then
            vendor="nvidia"
            model=$(echo "$vga_info" | grep -i nvidia | sed 's/.*NVIDIA Corporation //' | sed 's/ .*//' | head -1)
            type="discrete"
            
            # Check for CUDA
            if command -v nvidia-smi &>/dev/null; then
                driver="cuda"
            elif command -v nvcc &>/dev/null; then
                driver="cuda"
            else
                driver="nouveau"
            fi
        
        # AMD detection
        elif echo "$vga_info" | grep -qi "amd\|ati\|radeon"; then
            vendor="amd"
            model=$(echo "$vga_info" | grep -iE "amd|ati|radeon" | sed 's/.*: //' | head -1)
            type="discrete"
            
            # Check for ROCm
            if command -v rocm-smi &>/dev/null; then
                driver="rocm"
            else
                driver="amdgpu"
            fi
        
        # Intel detection
        elif echo "$vga_info" | grep -qi "intel"; then
            vendor="intel"
            model=$(echo "$vga_info" | grep -i intel | sed 's/.*Intel Corporation //' | sed 's/ .*//' | head -1)
            type="integrated"
            driver="i915"
            
            # Check for Level Zero
            if ldconfig -p | grep -q "libze_loader.so"; then
                driver="level_zero"
            fi
        fi
    fi
    
    # Qualcomm Adreno detection (ARM/Snapdragon systems)
    if [[ "$(uname -m)" == "aarch64" || "$(uname -m)" == "arm64" ]]; then
        # Check for Qualcomm GPU in device tree or SoC info
        if [ -d "/sys/class/kgsl/kgsl-3d0" ]; then
            vendor="qualcomm"
            type="integrated"
            driver="adreno"
            
            # Try to get Adreno model from device info
            if [ -f "/sys/class/kgsl/kgsl-3d0/gpu_model" ]; then
                model=$(cat /sys/class/kgsl/kgsl-3d0/gpu_model 2>/dev/null || echo "unknown")
            else
                model="unknown"
            fi
            
            # Check for Vulkan Turnip driver
            if [ -f "/usr/share/vulkan/icd.d/freedreno_icd.aarch64.json" ]; then
                driver="turnip"
            fi
        fi
        
        # Apple Silicon detection
        if [[ "$(uname -s)" == "Darwin" ]]; then
            if sysctl -n machdep.cpu.brand_string 2>/dev/null | grep -q "Apple"; then
                vendor="apple"
                model="m_series"
                type="integrated"
                driver="metal"
            fi
        fi
        
        # Mali detection (ARM SoCs)
        if [ -d "/sys/class/misc/mali0" ] || lsmod 2>/dev/null | grep -q "mali"; then
            vendor="arm"
            model="mali"
            type="integrated"
            driver="mali"
        fi
    fi
    
    # Fallback: check Vulkan devices
    if [[ -z "$vendor" ]] && command -v vulkaninfo &>/dev/null; then
        local vulkan_info
        vulkan_info=$(vulkaninfo 2>/dev/null || true)
        
        if echo "$vulkan_info" | grep -qi "nvidia"; then
            vendor="nvidia"
            driver="vulkan"
        elif echo "$vulkan_info" | grep -qi "amd\|radeon"; then
            vendor="amd"
            driver="vulkan"
        elif echo "$vulkan_info" | grep -qi "intel"; then
            vendor="intel"
            driver="vulkan"
        elif echo "$vulkan_info" | grep -qi "qualcomm\|adreno"; then
            vendor="qualcomm"
            driver="vulkan_turnip"
        elif echo "$vulkan_info" | grep -qi "apple"; then
            vendor="apple"
            driver="metal"
        fi
    fi
    
    # Output structured result
    if [[ -n "$vendor" ]]; then
        echo "GPU_VENDOR=$vendor"
        echo "GPU_MODEL=${model:-unknown}"
        echo "GPU_TYPE=${type:-unknown}"
        echo "GPU_DRIVER=${driver:-unknown}"
        return 0
    else
        echo "GPU_VENDOR=none"
        echo "GPU_MODEL=none"
        echo "GPU_TYPE=none"
        echo "GPU_DRIVER=cpu"
        return 1
    fi
}

# Get GPU setup script path based on vendor
get_gpu_setup_script() {
    local vendor="$1"
    local script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    
    case "$vendor" in
        nvidia)
            echo "$script_dir/setup_nvidia_cuda.sh"
            ;;
        amd)
            echo "$script_dir/setup_amd_rocm.sh"
            ;;
        intel)
            echo "$script_dir/setup_intel_oneapi.sh"
            ;;
        qualcomm)
            echo "$script_dir/setup_adreno_vulkan.sh"
            ;;
        apple)
            echo "$script_dir/setup_apple_metal.sh"
            ;;
        arm)
            echo "$script_dir/setup_arm_mali.sh"
            ;;
        *)
            return 1
            ;;
    esac
}

# Main execution
main() {
    local output_format="${1:-env}"
    
    if [[ "$output_format" == "json" ]]; then
        echo "{"
        detect_gpu | while IFS='=' read -r key value; do
            echo "  \"$key\": \"$value\","
        done | sed '$ s/,$//'
        echo "}"
    elif [[ "$output_format" == "script" ]]; then
        local gpu_info
        gpu_info=$(detect_gpu)
        local vendor
        vendor=$(echo "$gpu_info" | grep "GPU_VENDOR=" | cut -d'=' -f2)
        get_gpu_setup_script "$vendor" || echo ""
    else
        detect_gpu
    fi
}

# Run if executed directly
if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
    main "${@}"
fi
