#!/usr/bin/env bash
# probe_gpu_and_recommend_layers.sh
# Small helper to detect GPU type and memory and recommend LLAMA_N_GPU_LAYERS.
# Usage: bash scripts/probe_gpu_and_recommend_layers.sh

set -euo pipefail

echo "Probing GPU capabilities..."

recommend_layers_by_mem() {
  mem_mb=$1
  # Conservative mapping: small GPUs -> 0-2, medium -> 2-8, large -> 8+
  if [ "$mem_mb" -lt 3000 ]; then
    echo 2
  elif [ "$mem_mb" -lt 8000 ]; then
    echo 4
  elif [ "$mem_mb" -lt 16000 ]; then
    echo 8
  else
    echo 16
  fi
}
# Inspect PCI devices first and select probe method by vendor
vendor=$(lspci -nn | egrep -i 'vga|3d|display' | head -n1 || true)
if echo "$vendor" | grep -qi 'NVIDIA'; then
  if command -v nvidia-smi >/dev/null 2>&1; then
    echo "Detected NVIDIA GPU via lspci and nvidia-smi available"
    gpu_name=$(nvidia-smi --query-gpu=name --format=csv,noheader | head -n1)
    total_mem_mb=$(nvidia-smi --query-gpu=memory.total --format=csv,noheader,nounits | head -n1)
    recommended=$(recommend_layers_by_mem "$total_mem_mb")
    cat <<EOF
GPU: $gpu_name
Total GPU memory: ${total_mem_mb} MiB
Recommended LLAMA_N_GPU_LAYERS: $recommended
Note: Start with this value and lower if you see OOMs.
EOF
    exit 0
  fi
fi

if echo "$vendor" | grep -qi 'AMD\|Advanced Micro Devices'; then
  if command -v rocm-smi >/dev/null 2>&1; then
    echo "Detected AMD GPU via lspci and rocm-smi available"
    rocm_out=$(rocm-smi --showmeminfo vram 2>/tmp/rocm_err.txt || true)
    if grep -qi "Driver not initialized\|amdgpu not found" /tmp/rocm_err.txt 2>/dev/null; then
      echo "rocm-smi reported driver not initialized or missing amdgpu module."
      echo "Could not determine memory from rocm-smi; recommending conservative layers=2"
      echo "Recommended LLAMA_N_GPU_LAYERS: 2"
      rm -f /tmp/rocm_err.txt
      exit 0
    fi
    total_mem_mb=$(echo "$rocm_out" | grep -E "Total|VRAM" | head -n1 | awk '{print $2}' | tr -d 'MiB' || true)
    if [ -z "$total_mem_mb" ]; then
      total_mem_mb=$(echo "$rocm_out" | grep -oE "[0-9]+" | head -n1 || true)
    fi
    if [ -z "$total_mem_mb" ]; then
      echo "Could not determine memory from rocm-smi output; recommending conservative layers=2"
      echo "Recommended LLAMA_N_GPU_LAYERS: 2"
      rm -f /tmp/rocm_err.txt
      exit 0
    fi
    recommended=$(recommend_layers_by_mem "$total_mem_mb")
    echo "Total GPU memory: ${total_mem_mb} MiB"
    echo "Recommended LLAMA_N_GPU_LAYERS: $recommended"
    rm -f /tmp/rocm_err.txt
    exit 0
  fi
fi

# Fallback: use vulkaninfo when available (covers Intel and many others)
if command -v vulkaninfo >/dev/null 2>&1; then
  echo "Using vulkaninfo to inspect available Vulkan devices"
  # Prefer parsing the reported physical devices list for memory hints
  # We will take the first non-CPU physical device if present
  # Extract a best-effort 'heap size' or fall back to conservative 2000 MiB
  mem_line=$(vulkaninfo 2>/dev/null | awk '/Devices:/{flag=1} flag && /deviceType/{print; getline; print; exit}' || true)
  # Best-effort parse: fallback to reading any large numeric value from vulkaninfo
  mem_digits=$(vulkaninfo 2>/dev/null | grep -oE "[0-9]+" | awk '{ if ($1>1000) {print $1; exit} }' || true)
  if [ -n "$mem_digits" ]; then
    # assume digits are in MiB if reasonable, else convert bytes
    if [ "$mem_digits" -gt 1000000 ]; then
      mem_mb=$((mem_digits/1024/1024))
    else
      mem_mb=$mem_digits
    fi
    recommended=$(recommend_layers_by_mem "$mem_mb")
    echo "Reported device memory (best-effort): ${mem_mb} MiB"
    echo "Recommended LLAMA_N_GPU_LAYERS: $recommended"
    exit 0
  fi
  echo "vulkaninfo available but could not parse memory; recommending conservative layers=2"
  echo "Recommended LLAMA_N_GPU_LAYERS: 2"
  exit 0
fi

# No detectable GPU runtimes: advise CPU-only
cat <<EOF
No GPU runtime tool detected (nvidia-smi/rocm-smi/vulkaninfo) or no suitable GPU found.
Recommendation: Keep GPU off (GGML_USE_VULKAN=0, GGML_ATTACH_OPENCL=0), LLAMA_N_GPU_LAYERS=0
If you believe a GPU is present, install the vendor tools and rerun this script.
EOF
exit 0
