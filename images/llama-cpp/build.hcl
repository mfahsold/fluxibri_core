# =============================================================================
# llama.cpp Docker Buildx Bake Configuration
# =============================================================================
# Builds all variants: CPU (multi-arch), ROCm (AMD GPU), CUDA (Jetson)
# RPC variants for distributed inference across multiple nodes
# Usage: docker buildx bake -f build.hcl [target]
# =============================================================================

# -----------------------------------------------------------------------------
# Variables (can be overridden via environment or --set)
# -----------------------------------------------------------------------------
variable "REGISTRY" {
  default = "registry.registry.svc.cluster.local:5000"
}

variable "LLAMA_CPP_VERSION" {
  default = "b7845"
}

variable "ROCM_VERSION" {
  default = "6.0"
}

variable "CUDA_VERSION" {
  default = "12.2.0"
}

# -----------------------------------------------------------------------------
# Groups - Build multiple targets together
# -----------------------------------------------------------------------------
group "default" {
  targets = ["cpu"]
}

group "all" {
  targets = ["cpu", "rocm", "cuda-jetson", "rpc", "rpc-rocm", "rpc-vulkan"]
}

group "gpu" {
  targets = ["rocm", "cuda-jetson", "rpc-vulkan"]
}

group "rpc-all" {
  targets = ["rpc", "rpc-rocm", "rpc-vulkan"]
}

# -----------------------------------------------------------------------------
# Target: CPU (Multi-Arch: AMD64 + ARM64)
# -----------------------------------------------------------------------------
target "cpu" {
  dockerfile = "Dockerfile"
  context    = "."
  platforms  = ["linux/amd64", "linux/arm64"]

  args = {
    LLAMA_CPP_VERSION = "${LLAMA_CPP_VERSION}"
  }

  tags = [
    "${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}",
    "${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-cpu",
    "${REGISTRY}/llama-cpp:latest"
  ]
}

# -----------------------------------------------------------------------------
# Target: ROCm (AMD64 only - AMD GPU)
# -----------------------------------------------------------------------------
target "rocm" {
  dockerfile = "Dockerfile.rocm"
  context    = "."
  platforms  = ["linux/amd64"]

  args = {
    LLAMA_CPP_VERSION = "${LLAMA_CPP_VERSION}"
    ROCM_VERSION      = "${ROCM_VERSION}"
  }

  tags = [
    "${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rocm",
    "${REGISTRY}/llama-cpp:rocm"
  ]
}

# -----------------------------------------------------------------------------
# Target: CUDA Jetson (ARM64 only - NVIDIA Jetson)
# -----------------------------------------------------------------------------
target "cuda-jetson" {
  dockerfile = "Dockerfile.cuda"
  context    = "."
  platforms  = ["linux/arm64"]

  args = {
    LLAMA_CPP_VERSION = "${LLAMA_CPP_VERSION}"
    CUDA_VERSION      = "${CUDA_VERSION}"
  }

  tags = [
    "${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-cuda-jetson",
    "${REGISTRY}/llama-cpp:cuda-jetson"
  ]
}

# -----------------------------------------------------------------------------
# Target: RPC (Multi-Arch: AMD64 + ARM64) - Distributed Inference
# -----------------------------------------------------------------------------
# Includes both llama-server and llama-rpc-server binaries
# Use for distributed inference with RPC workers
target "rpc" {
  dockerfile = "Dockerfile.rpc"
  context    = "."
  platforms  = ["linux/amd64", "linux/arm64"]

  args = {
    LLAMA_CPP_VERSION = "${LLAMA_CPP_VERSION}"
  }

  tags = [
    "${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc",
    "${REGISTRY}/llama-cpp:rpc"
  ]
}

# -----------------------------------------------------------------------------
# Target: RPC + ROCm (AMD64 only) - Distributed GPU Inference
# -----------------------------------------------------------------------------
# AMD GPU workers for distributed inference
# Default entrypoint is rpc-server (worker mode)
target "rpc-rocm" {
  dockerfile = "Dockerfile.rpc-rocm"
  context    = "."
  platforms  = ["linux/amd64"]

  args = {
    LLAMA_CPP_VERSION = "${LLAMA_CPP_VERSION}"
    ROCM_VERSION      = "${ROCM_VERSION}"
  }

  tags = [
    "${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc-rocm",
    "${REGISTRY}/llama-cpp:rpc-rocm"
  ]
}

# -----------------------------------------------------------------------------
# Target: RPC + Vulkan (AMD64 + ARM64) - Adreno/Intel/AMD GPU Inference
# -----------------------------------------------------------------------------
# Supports Qualcomm Adreno (Snapdragon X), Intel Arc/iGPU, and AMD GPUs via Vulkan
# Default entrypoint is rpc-server (worker mode)
target "rpc-vulkan" {
  dockerfile = "Dockerfile.rpc-vulkan"
  context    = "."
  platforms  = ["linux/amd64", "linux/arm64"]

  args = {
    LLAMA_CPP_VERSION = "${LLAMA_CPP_VERSION}"
  }

  tags = [
    "${REGISTRY}/llama-cpp:${LLAMA_CPP_VERSION}-rpc-vulkan",
    "${REGISTRY}/llama-cpp:rpc-vulkan"
  ]
}

# -----------------------------------------------------------------------------
# Target: Development (local build, no push)
# -----------------------------------------------------------------------------
target "dev" {
  inherits = ["cpu"]
  platforms = []  # Use native platform only
  tags = ["llama-cpp:dev"]
  output = ["type=docker"]
}

# -----------------------------------------------------------------------------
# Target: RPC Development (local build, no push)
# -----------------------------------------------------------------------------
target "dev-rpc" {
  inherits = ["rpc"]
  platforms = []  # Use native platform only
  tags = ["llama-cpp:dev-rpc"]
  output = ["type=docker"]
}
