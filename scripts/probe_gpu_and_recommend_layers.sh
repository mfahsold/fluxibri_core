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

# Try nvidia-smi first (NVIDIA)
if command -v nvidia-smi >/dev/null 2>&1; then
  echo "Found nvidia-smi (NVIDIA GPU)"
  gpu_name=$(nvidia-smi --query-gpu=name --format=csv,noheader | head -n1)
  total_mem_mb=$(nvidia-smi --query-gpu=memory.total --format=csv,noheader,nounits | head -n1)
  recommended=$(recommend_layers_by_mem "$total_mem_mb")
  cat <<EOF
GPU: $gpu_name
Total GPU memory: ${total_mem_mb} MiB
Recommended LLAMA_N_GPU_LAYERS: $recommended
Note: Start with this value and lower if you see OOMs. You can also try increasing slowly.
EOF
  exit 0
fi

# Try rocm-smi (AMD ROCm)
if command -v rocm-smi >/dev/null 2>&1; then
  echo "Found rocm-smi (AMD GPU)"
  # Parse with rocm-smi --showid or --showmem if available
  total_mem_mb=$(rocm-smi --showmeminfo vram | grep Total | awk '{print $2}' | head -n1 || true)
  if [ -z "$total_mem_mb" ]; then
    echo "Could not determine memory from rocm-smi; recommending conservative layers=2"
    echo "Recommended LLAMA_N_GPU_LAYERS: 2"
    exit 0
  fi
  recommended=$(recommend_layers_by_mem "$total_mem_mb")
  echo "Total GPU memory: ${total_mem_mb} MiB"
  echo "Recommended LLAMA_N_GPU_LAYERS: $recommended"
  exit 0
fi

# Try vulkaninfo (Vulkan-capable devices)
if command -v vulkaninfo >/dev/null 2>&1; then
  echo "Found vulkaninfo (Vulkan runtime). Attempting to parse device memory..."
  # Try to extract heap sizes (this is best-effort)
  mem_line=$(vulkaninfo 2>/dev/null | grep -m1 "size:" | head -n1 || true)
  if [ -n "$mem_line" ]; then
    # Extract number in MB-like or bytes
    # Best-effort: look for digits
    mem_digits=$(echo "$mem_line" | grep -oE "[0-9]+" | tail -n1 || true)
    if [ -n "$mem_digits" ]; then
      # If value seems like bytes (> 1e6), convert to MiB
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
  fi
  echo "Could not parse memory from vulkaninfo; recommending conservative layers=2"
  echo "Recommended LLAMA_N_GPU_LAYERS: 2"
  exit 0
fi

# No detectable GPU runtimes: advise CPU-only
cat <<EOF
No GPU runtime tool detected (nvidia-smi/rocm-smi/vulkaninfo).
Recommendation: Keep GPU off (GGML_USE_VULKAN=0, GGML_ATTACH_OPENCL=0), LLAMA_N_GPU_LAYERS=0
If you believe a GPU is present, install the vendor tools and rerun this script.
EOF
exit 0
