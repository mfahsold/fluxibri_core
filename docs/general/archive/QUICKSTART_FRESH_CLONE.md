---
title: "Fresh Clone Quickstart Guide"
summary: Step-by-step setup for new developers cloning Fluxibri
updated: 2025-10-17
---

# Fresh Clone Quickstart Guide

This guide walks you through setting up Fluxibri on a **new machine** after cloning the repository.

⚠️ **Critical Requirements**: Fluxibri requires ~50GB storage for AI models and 16GB+ RAM. Ensure your system meets these requirements before starting.

## Prerequisites

- **Operating System**: Linux (Ubuntu 22.04+, Debian 12+) or macOS 13+
- **Architecture**: x86_64 or ARM64 (aarch64)
- **RAM**: Minimum 16GB (32GB+ recommended for 7B models)
- **Storage**: 50GB+ free space for models + Docker images
- **Internet**: For model downloads (3-4GB total)

## Step 1: Install Dependencies

```bash
# Ubuntu/Debian
sudo apt update
sudo apt install -y git curl build-essential cmake pkg-config \
    libgomp1 libstdc++6 docker.io docker-compose

# macOS (Homebrew)
brew install git cmake pkg-config docker docker-compose

# Verify installations
go version     # Should be 1.21+
docker --version
docker compose version
```

## Step 2: Clone Repository

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
```

### Optional: Preserve Existing Models

If you have existing models from a previous installation, Fluxibri can automatically detect and reuse them:

```bash
# 1. Locate your existing model directory
ls -la ~/fluxibri-models/  # or wherever your models are stored

# 2. After cloning, set MODEL_CACHE to point to existing models
echo "MODEL_CACHE=/path/to/your/existing/models" >> .env.local

# 3. Quickstart automatically derives individual model paths
./scripts/quickstart.sh --skip-models  # Skip downloads, validate existing setup
```

**Automatic Path Configuration**: When you set `MODEL_CACHE`, Fluxibri automatically configures:

- `SMALL_MODEL_PATH` → `$MODEL_CACHE/small-model/`
- `MICRO_MODEL_PATH` → `$MODEL_CACHE/micro-model/`  
- `BIG_MODEL_PATH` → `$MODEL_CACHE/big-model/`

No manual path configuration needed - just set `MODEL_CACHE` and run quickstart!

## Step 3: Configure Environment

### 3.1: Create `.env` from template

```bash
# Copy example to .env
cp .env.example .env

# Edit .env with your settings:
nano .env
```

**CRITICAL: Set your Hugging Face token**:
```bash
# Get token from: https://huggingface.co/settings/tokens
HF_TOKEN=hf_your_actual_token_here
```

### 3.2: Create `.env.local` for machine-specific config

```bash
# Copy template
cp .env.local.example .env.local

# Edit for YOUR hardware:
nano .env.local
```

**GPU Configuration** (choose ONE option):

```bash
# OPTION 1: CPU-only (safest, works everywhere)
GGML_ATTACH_OPENCL=0
GGML_USE_VULKAN=0

# OPTION 2: Desktop GPU (NVIDIA/AMD/Intel) via Vulkan
GGML_ATTACH_OPENCL=0
GGML_USE_VULKAN=1
GGML_VULKAN_DEVICE=0
LLAMA_N_GPU_LAYERS=-1

# OPTION 3: Android/Termux Adreno GPU via OpenCL
GGML_ATTACH_OPENCL=1
GGML_USE_VULKAN=0
LD_LIBRARY_PATH=/vendor/lib64:/usr/lib/aarch64-linux-gnu
LLAMA_N_GPU_LAYERS=-1
```

**Redis Override** (required for host CLI):
```bash
# Host CLI uses localhost (not Docker service name 'redis')
REDIS_URL=redis://localhost:6379/0
REDIS_HOST=localhost
```

## Step 4: Run Quickstart Build

**MANDATORY: This is the ONLY supported build path**

```bash
# Complete build: compiles CLI, workers, Docker images
./scripts/quickstart.sh --force-build --prebuild-all
```

**What this does**:
- ✅ Copies `.env.example` to `.env` if missing
- ✅ Validates Hugging Face token
- ✅ Downloads models (TinyLlama 1.1B, Phi-3.5 3.8B, Mistral 7B)
- ✅ Builds llama.cpp with GPU support (Vulkan + OpenCL)
- ✅ Compiles Go binaries (orchestrator, workers, retriever, CLI)
- ✅ Builds Docker images (tags with git commit hash)
- ✅ Starts local Docker registry (localhost:5000)
- ✅ Generates TLS certificates (self-signed for dev)

**Expected duration**: 15-30 minutes (depending on internet speed + CPU)

## Step 5: Start Stack

```bash
# Interactive TUI (recommended)
./fluxibri up

# Select "Quick Up" from menu (or use --quick flag)
# TUI shows:
#   - Service status (orchestrator, workers, retriever, redis, searxng)
#   - Real-time logs
#   - Health checks

# Non-interactive mode (for scripts)
./fluxibri up --non-interactive
```

**Verify services are running**:
```bash
docker ps --filter "name=compose-" --format "table {{.Names}}\t{{.Status}}"
```

Expected output:
```
compose-worker_big-1        Up 10 seconds
compose-worker_small-1      Up 10 seconds
compose-worker_micro-1      Up 10 seconds
compose-orchestrator-1      Up 15 seconds
compose-retriever-1         Up 15 seconds
compose-redis-1             Up 20 seconds (healthy)
compose-searxng-1           Up 20 seconds
```

## Step 6: Test Inference

```bash
# Simple query (micro tier, fast)
./fluxibri ask "What is 2+2?"

# RAG query (small tier, uses context retrieval)
./fluxibri ask "How does Warp-Core compression work?"

# Complex query (big tier, full reasoning)
./fluxibri ask "Compare the tradeoffs between Q4_0 and Q4_K_M quantization"
```

**Expected performance** (CPU-only on ARM64):
- First query: ~3-5 seconds (model loading)
- Subsequent queries: ~0.5-2 seconds (model cached in RAM)
- Tokens/sec: 10-50 t/s (depending on model size and hardware)

## Troubleshooting

### Model download fails (401 Unauthorized)

```bash
# Re-authenticate with Hugging Face
huggingface-cli login

# Verify token
huggingface-cli whoami

# Update .env with new token
nano .env  # Set HF_TOKEN=hf_your_new_token
```

### Docker permission denied

```bash
# Add user to docker group
sudo usermod -aG docker $USER

# Log out and back in (or reboot)
newgrp docker  # Temporary fix for current session
```

### Services fail to start (port conflicts)

```bash
# Check for processes using ports
sudo lsof -i :6379  # Redis
sudo lsof -i :9000  # Orchestrator
sudo lsof -i :8100  # API server

# Stop conflicting services
sudo systemctl stop redis-server  # Example
```

### GPU not detected (Vulkan/OpenCL)

```bash
# Verify GPU driver
vulkaninfo | head -20  # Vulkan
clinfo  # OpenCL

# Rebuild llama.cpp with GPU support
cd third_party/llama.cpp
rm -rf build
mkdir build && cd build
cmake .. -DGGML_VULKAN=ON -DGGML_OPENCL=ON
make -j$(nproc)

# Force rebuild of workers
./scripts/quickstart.sh --force-build --prebuild-all
```

### Slow inference (<5 tokens/sec)

**Likely causes**:
1. Model not cached (first request always slow)
2. Swap thrashing (insufficient RAM)
3. Thermal throttling (CPU overheating)
4. Wrong quantization (Q8 is 2× slower than Q4)

**Fixes**:
```bash
# Check memory usage
free -h

# Check model quantization
ls -lh ~/fluxibri-models/*/*.gguf

# Use smaller model for testing
export SMALL_MODEL_PATH=/models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf

# Restart stack
./fluxibri down && ./fluxibri up
```

## Next Steps

- **Configure GPU**: See `docs/technical/guides/GPU_Offload_Adreno_OpenCL_Fix.md`
- **Add custom documents**: Place PDFs/TXT in `context_builder/documents/` and run `make build-context`
- **Enable web research**: Set `WEB_RESEARCH_ENABLED=1` in `.env.local`
- **Tune timeouts**: Adjust `COMPLEXITY_*_TIMEOUT_SEC` in `.env.local` based on measured performance
- **Production deployment**: See `docs/operations/Production_Deployment_Guide.md`

## Getting Help

- **Architecture overview**: `AGENTS.md` (canonical reference for AI assistants)
- **Configuration deep-dive**: `docs/technical/guides/Config_Pattern_Comparison.md`
- **Multi-backend strategy**: `docs/technical/architecture/Multi_Backend_Strategy.md`
- **Troubleshooting index**: `docs/technical/troubleshooting/`

## Validation Checklist

✅ Prerequisites installed (Go 1.21+, Docker, CMake)  
✅ Repository cloned and `.env` configured with HF token  
✅ `.env.local` created with GPU settings for your hardware  
✅ Quickstart build completed without errors  
✅ Stack started successfully (all services healthy)  
✅ Test query returns response in <10 seconds  
✅ Measured tokens/sec matches expected range (10-50 t/s CPU-only)

**Congratulations!** Fluxibri is now running on your machine. 🎉
