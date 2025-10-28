# # TL;DR - Get Running in 5 Minutes

``` bash
# 1. Clone the repo (you're here!)
cd fluxibri_core

# 2. Get a Hugging Face token (needed for model downloads)
# - Visit: https://huggingface.co/settings/tokens
# - Create a token with read access to model repositories
# - Edit .env.local and add: HF_TOKEN=hf_your_token_here

# 3. Run the setup (handles everything - builds, downloads, starts stack)
./scripts/bootstrap/quickstart.sh

# 4. Test it works
./fluxibri ask "What is 2+2?"

# Done! 🎉
```

------------------------------------------------------------------------

# # Prerequisites

# ## System Requirements

-   **OS**: Linux (Ubuntu 20.04+) or macOS (Intel/Apple Silicon)
-   **CPU**: 4+ cores recommended (runs on 2 cores, slower)
-   **RAM**: 16GB minimum (8GB with CPU-only inference, slower)
-   **Disk**: 50GB free (models \~20GB, images \~10GB, containers
    \~10GB)
-   **Docker**: 20.10+ (for containerized workers)
-   **Git**: 2.20+ (standard development tool)

# ## Quick Prerequisite Check

``` bash
# Run this to verify your system
make check-prereqs

# Or manually check:
docker --version         # Docker 20.10+
go version              # Go 1.22+
git --version           # Git 2.20+
```

# ## Optional but Recommended

-   **GPU**: For faster inference (2-5× speedup)
    - NVIDIA GPUs: Requires CUDA toolkit (Vulkan fallback)
    - AMD/Qualcomm GPUs: Uses OpenCL or Vulkan
    - Intel GPUs: Uses Vulkan
-   **Hugging Face Mirror** (for air-gapped setups):
    `ENABLE_DOCKERHUB_MIRROR=1`

------------------------------------------------------------------------

# # Step 1: Get Your Hugging Face Token

The system auto-downloads LLM models during first setup. You'll need a
Hugging Face token.

# ## Option A: Use Your Account (Recommended)

1.  Visit: https://huggingface.co/settings/tokens
2.  Click "New token"
3.  Name: `fluxibri` (or any name)
4.  Role: **Read** (not write)
5.  Click "Create token"
6.  Copy the token (starts with `hf_`)

# ## Option B: Get Free Community Token

If you don't have a Hugging Face account, create one for free: 1. Visit:
https://huggingface.co/join 2. Sign up with email/GitHub/Google 3.
Follow Option A above

# ## Add Token to Configuration

``` bash
# ONLY ONE of these two methods:

# Method 1: Edit .env.local (gitignored, machine-specific)
# ✅ RECOMMENDED: Only you see this file, safe for production-like setups
echo 'HF_TOKEN=hf_your_actual_token_here' >> .env.local

# Method 2: Edit .env directly (tracked in git)
# ❌ NOT recommended: Token is visible to the whole team, security risk
nano .env
# Find the line: HF_TOKEN=hf_your_token_here
# Replace with: HF_TOKEN=hf_your_actual_token_here
```

**Verify token is set:**

``` bash
source .env.local 2>/dev/null || source .env
echo $HF_TOKEN  # Should print: hf_...
```

------------------------------------------------------------------------

# # Step 2: Run Quickstart (Fully Automated)

The `quickstart.sh` script handles EVERYTHING: - ✅ Builds llama.cpp
with optimal flags for your CPU - ✅ Compiles Fluxibri CLI and
services - ✅ Downloads and caches LLM models (automatic, \~20GB first
time) - ✅ Builds Docker images - ✅ Starts the full stack
(orchestrator, workers, retriever, Redis) - ✅ Validates all services
are running

# ## Run Setup

``` bash
# Default: Smart incremental build (detects changes, reuses cache)
# ✅ RECOMMENDED: Fast, efficient, reuses previous builds
./scripts/bootstrap/quickstart.sh

# If above fails or you made major changes:
# ❌ Use only for troubleshooting, slower (5-10 min)
./scripts/bootstrap/quickstart.sh --force-build --prebuild-all
```

# ## What It's Doing (You'll See)

    ℹ️  Arch profile: host=amd64 platforms=linux/amd64 lto=1
    ℹ️  Selected quickstart phases: prepare build preflight
    ℹ️  ▶ Prepare environment
       ✅ Preflight checks passed
    ℹ️  Hugging Face token accepted for your_username
    ℹ️  ▶ Build artefacts
       ✅ Building llama.cpp
       ✅ Compiling Go packages
       ✅ Building fluxibri CLI
    ℹ️  ▶ Preflight validation
       ✅ All services ready to launch

# ## Troubleshooting First Run

  ---------------------------------------------------------------------
  Issue                        Solution
  ---------------------------- ----------------------------------------
  `401 Unauthorized` on HF     Token is invalid/expired: regenerate at
  token                        https://huggingface.co/settings/tokens

  `Connection refused` (Redis) Redis is failing to start - check
                               `docker ps \| grep redis`

  `Out of disk space`          Models need 20GB+; free space with
                               `du -sh ~/.cache ~/fluxibri-models`

  `Too many open files`        Increase ulimit: `ulimit -n 4096` then
                               rerun quickstart

  Script hangs at "Building    Normal on first run (2-5 min); let it
  llama.cpp"                   finish. Check logs:
                               `tail -f logs/quickstart_*.log`
  ---------------------------------------------------------------------

------------------------------------------------------------------------

# # Step 3: Start the Stack

Once quickstart completes successfully, start the services:

``` bash
# Interactive mode (recommended for development):
# Shows TUI dashboard, logs, status
./fluxibri up

# Or non-interactive (for CI/CD, scripts):
# Runs in background, simpler output
./fluxibri up --non-interactive

# Or headless (minimal output):
# Just starts services, no UI
./fluxibri up --quick
```

# ## Verify Services Are Running

``` bash
# Check all services started
./fluxibri status

# Or use Docker directly:
docker compose -f deploy/compose/docker-compose.yml ps

# Sample output:
# NAME                          STATUS       PORTS
# compose-orchestrator-1        Up 2s        0.0.0.0:9000->9000/tcp
# compose-redis-1               Up 3s        0.0.0.0:6379->6379/tcp
# compose-worker-micro-1        Up 5s        (internal)
# compose-worker-small-1        Up 5s        (internal)
# compose-worker-big-1          Up 5s        (internal)
```

------------------------------------------------------------------------

# # Step 4: Test Your Setup

# ## Quick Test (30 seconds)

``` bash
# Should respond in 2-5 seconds
./fluxibri ask "What is 2+2?"

# Expected output:
# ✅ Response: 2+2 equals 4.
```

# ## Detailed Test (1 minute)

``` bash
# Math (should use fastest micro tier)
./fluxibri ask "What is 7*8?"

# Common knowledge (should use small tier)
./fluxibri ask "What is the capital of France?"

# Open-ended (may use big tier for quality)
./fluxibri ask "Explain how photosynthesis works in simple terms"

# Streaming (see real-time token output)
./fluxibri ask --stream "Write a haiku about programming"
```

# ## Verify All Services

``` bash
# Health check all services
./fluxibri self-check

# Output shows:
# ✅ Orchestrator: responding at localhost:9000
# ✅ Redis: 3 keys, 100 connections available
# ✅ Workers: 3/3 healthy (micro, small, big)
# ✅ Retriever: ready at localhost:9001
```

------------------------------------------------------------------------

# # Configuration: What You Can Customize

After setup works, you can tune these for your hardware:

# ## For Slower Systems (Single-Core, 4GB RAM)

Edit `.env.local`:

``` bash
# Reduce concurrent requests
LLAMA_BATCH_SIZE=512  # Default: 2048

# Disable GPU (more stable on weak CPUs)
GGML_USE_VULKAN=0
GGML_USE_OPENCL=0

# Increase timeouts
COMPLEXITY_SIMPLE_TIMEOUT_SEC=60    # Default: 30
COMPLEXITY_MEDIUM_TIMEOUT_SEC=120   # Default: 60
COMPLEXITY_COMPLEX_TIMEOUT_SEC=180  # Default: 90
```

# ## For Faster Systems (GPU, 32GB+ RAM)

Edit `.env.local`:

``` bash
# GPU acceleration (choose one):

# NVIDIA GPUs:
GGML_USE_VULKAN=1
LLAMA_N_GPU_LAYERS=-1  # All layers on GPU

# AMD/Adreno GPUs:
GGML_USE_OPENCL=1
LLAMA_N_GPU_LAYERS=-1

# Then restart:
./scripts/bootstrap/quickstart.sh
./fluxibri down && ./fluxibri up
```

# ## For Production Deployments

Edit `.env` (tracked in git):

``` bash
# Use strong Redis password
REDIS_PASSWORD=your_strong_password_here

# Enable TLS for services
GRPC_INSECURE=0
RETRIEVER_INSECURE=0

# Use Docker secret for HF token (in production, use CI/CD secrets)
# Never commit actual tokens to git!
```

------------------------------------------------------------------------

# # Directory Structure After Setup

    fluxibri_core/
    ├── .env                    # Configuration (required, tracked in git)
    ├── .env.local             # Machine-specific overrides (gitignored, optional)
    ├── .env.example           # Template for new setups (reference only)
    ├── .env.synced            # (You can delete this, internal use)
    ├── models/                # Model files (auto-downloaded, ~20GB)
    │   ├── phi-3.5-mini-instruct/
    │   ├── mistral-7b-instruct-v0.2/
    │   └── ...
    ├── certs/                 # TLS certificates (auto-generated)
    │   ├── ca.crt
    │   ├── orchestrator.crt
    │   └── worker.crt
    ├── logs/                  # Service and build logs
    │   ├── quickstart_*.log
    │   └── fluxibri_*.log
    ├── context_builder/       # Warp-Core vector index
    │   └── llama_index.warp.gob
    └── deploy/compose/        # Docker Compose configuration
        └── docker-compose.yml

------------------------------------------------------------------------

# # Common Workflows

# ## Daily Development

``` bash
# Start services (will reuse previous build if no code changes)
./fluxibri up

# Make changes to code...

# Rebuild and restart (auto-detects changes)
./scripts/bootstrap/quickstart.sh
./fluxibri down && ./fluxibri up

# Test your changes
./fluxibri ask "Your test query"
```

# ## Debugging a Problem

``` bash
# Show service logs (last 20 lines, streaming)
./fluxibri logs orchestrator -f
./fluxibri logs worker-micro -f

# Or use Docker directly:
docker logs compose-orchestrator-1 --tail=100 -f

# Run a specific service test
./fluxibri self-check

# Clear cache and rebuild (nuclear option)
docker compose -f deploy/compose/docker-compose.yml down -v
./scripts/bootstrap/quickstart.sh --force-build --prebuild-all
./fluxibri up
```

# ## Stop Everything

``` bash
# Stop services but keep data
./fluxibri down

# Full cleanup (removes containers, volumes, networks)
./fluxibri down -v

# Or manually:
docker compose -f deploy/compose/docker-compose.yml down
```

# ## Check Your System Performance

``` bash
# Measure inference speed
./scripts/benchmark.sh

# Shows tokens/second, latency, GPU utilization (if available)
```

------------------------------------------------------------------------

# # Configuration Files Reference

  -----------------------------------------------------------------------------
  File                   Purpose              Edit?         Tracked?
  ---------------------- -------------------- ------------- -------------------
  `.env`                 Default              ✅ Yes        ✅ Git
                         configuration for                  
                         all developers                     

  `.env.local`           Your                 ✅ Yes        ❌ Gitignored
                         machine-specific                   
                         overrides                          

  `.env.example`         Template/reference   ⚠️ Rarely ✅  Git
                         for new setups                     

  `docker-compose.yml`   Container            ❌ No         ✅ Git
                         orchestration                      

  `.env.synced`          (Internal, can       ❌ No         ❌ Gitignored
                         delete)                            
  -----------------------------------------------------------------------------

**Configuration Hierarchy** (highest to lowest priority): 1. Environment
variables (set before running command) 2. `.env.local`
(machine-specific, you alone) 3. `.env` (team defaults) 4. Code defaults
(hardcoded in Go)

------------------------------------------------------------------------

# # Next Steps

# ## Learn More

-   **Architecture**: See
    `docs/technical/architecture/System_Architecture.md`
-   **API Reference**: `./fluxibri help` or
    `docs/technical/reference/API_Reference.md`
-   **Troubleshooting**: `docs/technical/guides/Troubleshooting.md`
-   **Contributing**: `docs/contributing/Contributing.md`

# ## Customize for Your Use Case

-   **Web Search**: Enable `WEB_RESEARCH_ENABLED=1` to augment queries
    with current web data
-   **Voice**: Add microphone input with `./fluxibri voice` (requires
    Whisper model)
-   **RAG/Context**: Point at your documents with
    `./fluxibri index /path/to/docs`
-   **Multi-Node**: Deploy orchestrator controller + worker nodes with
    `./fluxibri install controller`

# ## Report Issues

Found a problem? 1. Check logs: `tail -f logs/quickstart_*.log` 2. Run
health check: `./fluxibri self-check` 3. See
`docs/technical/guides/Troubleshooting.md` 4. Open issue on GitHub with
logs and steps to reproduce

------------------------------------------------------------------------

# # Configuration Cheat Sheet

``` bash
# View your current configuration
grep -v "^#" .env | grep -v "^$"

# Change a setting
echo "LLAMA_N_GPU_LAYERS=20" >> .env.local

# Check if setting is applied
./fluxibri config get LLAMA_N_GPU_LAYERS

# Reset to defaults
rm .env.local
./scripts/bootstrap/quickstart.sh
```

------------------------------------------------------------------------

**Version**: Fluxibri v1.0-rc1 \| **Updated**: 2025-10-20 \|
**Audience**: Developers, first-time users
