#!/usr/bin/env bash
# Fluxibri GPU setup helper with optional auto-detection.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"

# shellcheck disable=SC1091
if [[ -f "$repo_root/scripts/lib/common.sh" ]]; then
  # shellcheck disable=SC1091
  source "$repo_root/scripts/lib/common.sh"
else
  flux_log_info()  { printf 'ℹ️  %s\n' "$*"; }
  flux_log_warn()  { printf '⚠️  %s\n' "$*" >&2; }
  flux_log_error() { printf '❌ %s\n' "$*" >&2; }
  flux_die()       { flux_log_error "$*"; exit 1; }
fi

usage() {
  cat <<'EOF'
Usage: scripts/setup/setup_gpu_auto.sh [auto|nvidia|amd|mali|adreno]

  auto     Detect GPU capabilities and print recommended setup guidance (default)
  nvidia   Show CUDA preparation steps for NVIDIA GPUs
  amd      Show ROCm preparation steps for AMD GPUs
  mali     Show Vulkan/OpenCL pointers for ARM Mali GPUs
  adreno   Show Vulkan pointers for Qualcomm Adreno GPUs

This helper consolidates the legacy GPU placeholder scripts. Run the command that
matches your hardware, then follow the referenced documentation for details.
EOF
}

print_heading() {
  printf '\n🔧 %s\n' "$1"
  printf '%*s\n\n' "${#1}" "$(printf '%0.s=' $(seq 1 ${#1}))"
}

print_footer() {
  printf '\nNext steps:\n'
  printf '  • Update .env.local with GPU-specific overrides as documented\n'
  printf '  • Rebuild via ./scripts/quickstart.sh --build-only --force-build when drivers change\n'
  printf '  • Validate with ./fluxibri check --strict -v and targeted smoke tests\n'
}

guidance_nvidia() {
  print_heading "NVIDIA CUDA Setup"
  printf '1. Install the proprietary NVIDIA driver (matching your GPU + kernel).\n'
  printf '2. Install CUDA Toolkit: https://developer.nvidia.com/cuda-downloads\n'
  printf '3. Verify driver with: nvidia-smi\n'
  printf '4. Install cuDNN if your backend requires it.\n'
  printf '5. Enable persistence mode for server deployments: sudo nvidia-smi -pm 1\n'
  printf '\nFluxibri docs:\n'
  printf '  • docs/technical/guides/GPU_Auto_Detection.md (NVIDIA notes)\n'
  printf '  • docs/technical/architecture/Multi_Backend_Strategy.md (CUDA section)\n'
  print_footer
}

guidance_amd() {
  print_heading "AMD ROCm Setup"
  printf '1. Install ROCm from AMD: https://rocm.docs.amd.com/\n'
  printf '2. Add your user to the video and render groups when required.\n'
  printf '3. Verify with: /opt/rocm/bin/rocminfo\n'
  printf '4. Export ROCm libraries via LD_LIBRARY_PATH or install rocm-hip-libraries.\n'
  printf '5. Rebuild llama.cpp with HIP support when targeting ROCm.\n'
  printf '\nFluxibri docs:\n'
  printf '  • docs/technical/guides/GPU_Auto_Detection.md (AMD notes)\n'
  printf '  • docs/technical/architecture/Multi_Backend_Strategy.md (ROCm notes)\n'
  print_footer
}

guidance_mali() {
  print_heading "ARM Mali Setup"
  printf '1. Install vendor-provided Mali drivers with Vulkan or OpenCL runtime.\n'
  printf '2. Validate installation with: vulkaninfo or clinfo.\n'
  printf '3. Enable GGML_VULKAN=ON when rebuilding llama.cpp for Vulkan acceleration.\n'
  printf '4. Prefer Mesa Panfrost drivers on modern Linux distributions when available.\n'
  printf '\nFluxibri docs:\n'
  printf '  • docs/technical/guides/GPU_Acceleration_ARM64.md\n'
  printf '  • docs/technical/guides/LocalAI_vs_Ollama_CPU_Optimization.md (ARM notes)\n'
  print_footer
}

guidance_adreno() {
  print_heading "Qualcomm Adreno Setup"
  printf '1. Install Vulkan SDK for Android or Linux depending on your target.\n'
  printf '2. Ensure LD_LIBRARY_PATH includes libvulkan.so for llama.cpp builds.\n'
  printf '3. Validate support with: vulkaninfo | grep Adreno.\n'
  printf '4. Build llama.cpp with GGML_VULKAN=ON and appropriate Adreno flags.\n'
  printf '\nFluxibri docs:\n'
  printf '  • docs/technical/guides/GPU_Auto_Detection.md (Adreno section)\n'
  printf '  • docs/technical/architecture/Multi_Backend_Strategy.md (Vulkan coverage)\n'
  print_footer
}

detect_gpu() {
  if command -v nvidia-smi >/dev/null 2>&1; then
    echo "nvidia"
    return 0
  fi
  if command -v rocminfo >/dev/null 2>&1; then
    echo "amd"
    return 0
  fi
  if command -v vulkaninfo >/dev/null 2>&1; then
    if vulkaninfo 2>/dev/null | grep -qi "Adreno"; then
      echo "adreno"
      return 0
    fi
    if vulkaninfo 2>/dev/null | grep -qi "Mali"; then
      echo "mali"
      return 0
    fi
  fi
  if command -v clinfo >/dev/null 2>&1 && clinfo 2>/dev/null | grep -qi "Mali"; then
    echo "mali"
    return 0
  fi
  echo ""
}

main() {
  local mode="${1:-auto}"
  case "$mode" in
    -h|--help)
      usage
      return 0
      ;;
    auto)
      local detected
      detected="$(detect_gpu)"
      if [[ -z "$detected" ]]; then
        flux_log_warn "No supported GPU runtime detected automatically."
        usage
        return 1
      fi
      flux_log_info "Detected GPU target: $detected"
      mode="$detected"
      ;;
    nvidia|amd|mali|adreno)
      ;;
    *)
      flux_log_error "Unknown mode: $mode"
      usage
      return 1
      ;;
  esac

  case "$mode" in
    nvidia) guidance_nvidia ;;
    amd) guidance_amd ;;
    mali) guidance_mali ;;
    adreno) guidance_adreno ;;
  esac
}

main "$@"
