# # Quick Start Guide: 5 Minutes to Running Fluxibri

# # ⚡ TL;DR - Get Started Now

``` bash
# 1. Clone and enter directory
git clone https://github.com/mfahsold/fluxibri_core.git && cd fluxibri_core

# 2. Set Hugging Face token (required for models)
echo 'HF_TOKEN=hf_your_token_here' >> .env.local

# 3. Run quickstart (handles everything else)
./scripts/bootstrap/quickstart.sh

# ✅ Done! Stack is building and starting...
```

That's it! The stack will validate configuration, download models, build
containers, and start services automatically.

------------------------------------------------------------------------

# # 📋 Prerequisites (Already Installed?)

Check you have these (quickstart can help if missing):

-   **Docker** & **Docker Compose** (`docker --version`)
-   **Go 1.25.1+** (`go version`)
-   **Git** (`git --version`)
-   **Make** (`make --version`)
-   **4GB+ RAM** (8GB+ recommended for big model tier)
-   **10GB+ disk** (for GGUF models and Docker images)

**Don't have them?** Quickstart will guide you through installation.

------------------------------------------------------------------------

# # 🔑 Get Your Hugging Face Token

Required to download GGUF models.

1.  Go to: [HuggingFace
    Settings](https://huggingface.co/settings/tokens)

2.  Click "New token" (if first time)

3.  Paste token:

    ``` bash
    echo 'HF_TOKEN=hf_your_actual_token' >> .env.local
    ```

**Why `.env.local`?** It's gitignored - keeps your token private.

------------------------------------------------------------------------

# # 🚀 Three-Step Quickstart

# ## Step 1: Prepare Environment

``` bash
./scripts/bootstrap/quickstart.sh
```

**What happens**: - ✅ Validates configuration (all required variables
present) - ✅ Creates `.env` if missing (from `.env.example`) - ✅
Downloads GGUF models (Phi-3.5, Qwen, Llama) - ✅ Installs Python
dependencies - ✅ Generates TLS certificates

**Expected output**:

    ✓ REDIS_URL
    ✓ ORCHESTRATOR_HOST
    ✓ All 13 required variables... ✅
    ℹ️  Preparing environment...
    📥 Downloading models (this takes 5-10 minutes)...
    ✅ Quickstart prepared successfully

# ## Step 2: Start Stack

``` bash
./fluxibri up
```

**What happens**: - ✅ Starts Redis (job queue) - ✅ Starts Orchestrator
(request router) - ✅ Starts Retriever (vector search) - ✅ Starts
Workers (inference engines) - ✅ Waits for all services healthy

**Expected output**:

    Starting services...
    ✓ Redis
    ✓ Orchestrator
    ✓ Retriever
    ✓ Worker (micro tier)
    ✓ Worker (small tier)
    ✓ Worker (big tier)
    ✅ All services ready

# ## Step 3: Test It

In a new terminal:

``` bash
./fluxibri ask "Hello, how are you?"
```

**Expected output**:

    Micro tier (fast):
    > Hello! I'm doing well, thank you for asking...

    [Response quality: excellent • Time: 2.3s]

------------------------------------------------------------------------

# # ⚙️ Understanding the Stack

# ## What Each Component Does

  Component            Port   Role
  -------------------- ------ ----------------------------------
  **Redis**            6379   Job queue backbone
  **Orchestrator**     9000   Routes requests to workers
  **Retriever**        9001   Semantic search (Warp-Core)
  **Worker (Micro)**   9100   Fast 3B model (\~2s/query)
  **Worker (Small)**   9101   Balanced 7B model (\~4s/query)
  **Worker (Big)**     9102   Powerful 20B model (\~10s/query)

# ## How Inference Works

    User Query
      ↓
    Orchestrator
      ├─ Try Micro (2s)
      ├─ If quality < threshold, escalate to Small (4s)
      ├─ If still poor, escalate to Big (10s)
      └─ Return best answer

Result: Most queries answered fast with auto-escalation for complex
questions.

------------------------------------------------------------------------

# # 🔧 Configuration Defaults

These come pre-configured for local development:

``` bash
# Services
REDIS_URL=redis://localhost:6379/0
ORCHESTRATOR_HOST=localhost
RETRIEVER_PORT=9001

# Models (local cache)
MODEL_CACHE=~/fluxibri-models
SMALL_MODEL_PATH=${MODEL_CACHE}/phi-3.5-mini-instruct/model.gguf
MICRO_MODEL_PATH=${MODEL_CACHE}/qwen/qwen2.5-0.5b-instruct-q4_k_m-gguf.gguf
BIG_MODEL_PATH=${MODEL_CACHE}/llama/Llama-3.1-8B-Instruct-Q4_K_M.gguf

# Inference engine
FLUXIBRI_BACKEND=localai  (Open source REST backend)
OLLAMA_ENDPOINT=http://localhost:11434

# Timeouts (event-based, adapts to query complexity)
INACTIVITY_TIMEOUT_SIMPLE_SEC=210
ABSOLUTE_TIMEOUT_SIMPLE_SEC=300
```

**For your machine**: Override defaults in `.env.local`:

``` bash
# Example: Use different models
echo 'SMALL_MODEL_PATH=/path/to/my/model.gguf' >> .env.local

# Example: Use GPU (if available)
echo 'FLUXIBRI_BACKEND=localai' >> .env.local
# Route heavy jobs to Ollama
echo 'FLUXIBRI_BACKEND=ollama' >> .env.local

# Example: Different timeout for slow hardware
echo 'ABSOLUTE_TIMEOUT_SIMPLE_SEC=600' >> .env.local
```

------------------------------------------------------------------------

# # 📊 Common Scenarios

# ## Scenario 1: First Time Setup

``` bash
# Clone and setup
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# Get HF token from https://huggingface.co/settings/tokens
echo 'HF_TOKEN=hf_...' >> .env.local

# Build and start
./scripts/bootstrap/quickstart.sh
./fluxibri up

# Test
./fluxibri ask "test"
```

**Time**: 20-30 minutes (model downloads included)

# ## Scenario 2: Using Custom Models

``` bash
# Add your model path
echo 'SMALL_MODEL_PATH=/path/to/my-model.gguf' >> .env.local

# Restart workers
./fluxibri restart

# Test
./fluxibri ask "hello"
```

# ## Scenario 3: GPU Acceleration

If you have a Vulkan-compatible GPU (AMD, Intel, Qualcomm Adreno):

``` bash
# Already enabled by default in llama.cpp builds
# Just let quickstart.sh handle it

# Verify GPU used:
docker logs compose-worker_small-1 | grep -i vulkan
```

# ## Scenario 4: Troubleshooting

``` bash
# Check configuration
./scripts/validate_env.sh

# Auto-fix issues (creates directories, etc)
./scripts/validate_env.sh --fix

# Check service status
./fluxibri status

# View logs
./fluxibri logs orchestrator
./fluxibri logs worker_small

# Reset completely
./fluxibri down
rm .env
./scripts/validate_env.sh --init
```

------------------------------------------------------------------------

# # 🐛 Troubleshooting

# ## Problem: "Model not found"

**Solution**: Set HF_TOKEN

``` bash
echo 'HF_TOKEN=hf_your_real_token' >> .env.local
./scripts/quickstart.sh  # Re-run to download
```

# ## Problem: "Connection refused" / Services won't start

**Solution**: Validate and fix environment

``` bash
./scripts/validate_env.sh
./scripts/validate_env.sh --fix
./scripts/quickstart.sh
```

# ## Problem: Slow inference (\>30s per query)

**Check hardware**:

``` bash
# CPU cores available
nproc

# RAM available
free -h

# Is GPU being used?
docker logs compose-worker_big-1 | grep -i gpu
```

**Solution**: Adjust timeouts for slow hardware in `.env.local`:

``` bash
echo 'ABSOLUTE_TIMEOUT_SIMPLE_SEC=600' >> .env.local
```

# ## Problem: "No space left on device"

**Solution**: Models take \~15GB

``` bash
# Check disk
df -h

# Use SSD if available (faster)
# Or move model cache to larger disk:
echo 'MODEL_CACHE=/mnt/large-drive/models' >> .env.local
```

# ## Problem: Out of memory errors

**Solution**: Use smaller models

``` bash
echo 'MICRO_MODEL_PATH=${MODEL_CACHE}/qwen/qwen2.5-0.5b-q4_k_m.gguf' >> .env.local
```

------------------------------------------------------------------------

# # 📚 Documentation

# ## For Setup & Configuration

-   **SETUP.md**: Complete setup guide
-   **ENVIRONMENT_VALIDATION.md**: Configuration validation system
-   **QUICKFIX_ENV_CONFIGURATION.md**: Quick reference

# ## For Development

-   **AGENTS.md**: Architecture and development guidelines
-   **README.md**: Full project overview
-   **docs/**: Complete documentation tree

# ## For Debugging

-   \*\*logs/quickstart\_\*.log\*\*: Detailed build logs
-   \*\*logs/tui\_\*.log\*\*: TUI startup logs
-   **docker logs SERVICE_NAME**: Container-specific logs

------------------------------------------------------------------------

# # ✨ Next Steps

# ## Once Running

Try these commands:

``` bash
# Simple query
./fluxibri ask "What is photosynthesis?"

# Complex query (auto-escalates to big model)
./fluxibri ask "Implement a neural network from scratch in Python with backpropagation"

# Check inference performance
./fluxibri metrics

# View active workers
./fluxibri status
```

# ## For Production Use

See `docs/how-to/deploy/` for: - Kubernetes deployment - Multi-GPU
setup - Cloud provider integration (AWS, GCP, Azure) - TLS/mTLS
configuration

------------------------------------------------------------------------

# # 🎯 Success Criteria

You're set up correctly when:

✅ `./scripts/validate_env.sh` shows all 13 variables passing ✅
`./fluxibri up` starts all services without errors ✅
`./fluxibri ask "hello"` returns a response in \<5 seconds ✅
`docker ps` shows 7 running containers (Redis, Orchestrator, Retriever,
4 workers)

------------------------------------------------------------------------

# # 💡 Pro Tips

1.  **Use `.env.local` for machine-specific config** - never edit `.env`
    directly
2.  **Set a long timeout for first run** - initial model compilation
    takes time
3.  **Check logs if things seem stuck** - use
    `./fluxibri logs orchestrator`
4.  **Monitor performance** - use `docker stats` while running queries
5.  **Keep models in SSD** - HDD significantly slows inference

------------------------------------------------------------------------

# # 🆘 Still Stuck?

1.  Check **SETUP.md** for step-by-step walkthrough

2.  Run `./scripts/validate_env.sh` to spot configuration issues

3.  See **ENVIRONMENT_VALIDATION.md** for validation details

4.  Check **README.md** for architecture overview

5.  File an issue on GitHub with output from:

    ``` bash
    ./scripts/validate_env.sh > debug.log
    docker logs compose-orchestrator-1 >> debug.log
    ./fluxibri status >> debug.log
    ```

------------------------------------------------------------------------

**Ready?** Start with:

``` bash
git clone https://github.com/mfahsold/fluxibri_core.git && cd fluxibri_core
echo 'HF_TOKEN=hf_your_token' >> .env.local
./scripts/bootstrap/quickstart.sh
```

**Good luck! 🚀**
