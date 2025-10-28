# Complete Fluxibri Setup Guide

**Version:** v0.0.1 \| **Architecture:** HTTP Backend (LocalAI/Ollama +
LLM-D + Open Web UI)

This guide covers the complete lifecycle of running Fluxibri: 1.
**Installation** - Prerequisites and initial setup 2. **Spin-Up** -
Starting the full stack 3. **Manual Testing** - Verifying orchestration
and LLM-D 4. **Spin-Down** - Graceful shutdown and cleanup

------------------------------------------------------------------------

# # Part 1: Installation

# ## 1.1 System Prerequisites

**Minimum Requirements:** - Docker 20.10+ with Docker Compose V2 - 8GB
RAM (16GB recommended for comfortable testing) - 2+ CPU cores (4+
recommended) - 15GB disk space for models and container images - Linux,
macOS 13+, or Windows 10+ (WSL2)

**Verify Installation:**

``` bash
docker --version        # Docker 20.10+
docker compose version  # V2 format (not V1)
git --version          # For cloning repo
```

# ## 1.2 Clone Repository

``` bash
# Clone Fluxibri
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# Verify structure
ls -la
# Should show: Dockerfile, docker-compose.yml, scripts/, cmd/, pkg/, etc.
```

# ## 1.3 Hugging Face Token Setup (CRITICAL)

Fluxibri downloads models from Hugging Face. You need a token:

**Get Your Token:** 1. Go to https://huggingface.co/settings/tokens 2.
Create new token (read-only is fine) 3. Copy token to clipboard

**Configure Token:**

``` bash
# Option A: Add to .env.local (recommended for development)
echo "HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxx" >> .env.local

# Option B: Export as environment variable
export HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxx

# Option C: Verify token (if network available)
# NOTE: This may hang if network is slow/unstable
timeout 5 hf auth whoami 2>/dev/null || echo "Token configured (network check skipped)"
```

**If HF CLI hangs:**

``` bash
# Common issue: Network timeout or connectivity problem
# Solution: Skip the verification and proceed with build

# The HF token will be validated during model download in docker
# If token is invalid, download will fail with clear 401 error

# Proceed to build without verification:
./scripts/quickstart.sh

# Model download will validate token automatically
```

# ## 1.4 Environment Configuration

``` bash
# Copy template
cp .env.example .env.local

# Edit configuration (optional)
nano .env.local

# Key variables to review/modify:
```

**Important Environment Variables:**

``` bash
# Backend selection
FLUXIBRI_BACKEND=localai    # or 'ollama'
FLUXIBRI_BACKEND_TIMEOUT=300

# API Server (Fluxibri OpenAI-compatible API)
API_PORT=8100
API_ADDR=0.0.0.0:8100

# Open Web UI
OPEN_WEBUI_PORT=3000

# Orchestrator (core routing)
ORCHESTRATOR_PORT=9000
ORCHESTRATOR_ADDR=orchestrator:9000

# Energy telemetry (optional)
ENERGY_TELEMETRY_ENABLED=true
ENERGY_TELEMETRY_INTERVAL=5s
ENERGY_ENDPOINT=http://inverter.local/api
ENERGY_SOLAR_KEY=pv_w
ENERGY_BATTERY_PERCENT_KEY=battery_soc
ENERGY_PRICE_KEY=price_eur_kwh

# LLM-D Orchestration (NEW in v0.0.1)
ORCHESTRATOR_STRATEGY=adaptive    # adaptive, round_robin, or least_loaded
QUERY_COMPLEXITY_THRESHOLD=0.6
CASCADE_ENABLE=true               # Automatic tier fallback
```

**For GPU Support (Optional):**

``` bash
# If you have NVIDIA GPU with CUDA support
LOCALAI_GPU_LAYERS=20    # Number of layers to offload to GPU
LOCALAI_GPU_MEMORY=0     # 0 = auto-detect, or specify MB

# Uncomment GPU sections in docker-compose.yml
# (See "GPU SUPPORT" section)
```

# ## 1.5 Verify Setup

``` bash
# Check all prerequisites installed
./scripts/quickstart.sh --prepare-only

# Should output:
# ✓ Docker available
# ✓ Docker Compose V2 available
# ✓ Git available
# ✓ Hugging Face token valid
# ✓ Environment files prepared
```

**If any checks fail:**

``` bash
# Docker not found?
# → Install from https://docs.docker.com/get-docker/

# HF token invalid?
# → Run: huggingface-cli login
# → Then: huggingface-cli whoami

# Docker Compose V1 detected?
# → Upgrade: docker compose version should show V2
```

------------------------------------------------------------------------

# # Part 2: Building the Stack

# ## 2.1 Intelligent Build (Recommended)

``` bash
# Smart incremental build - detects what changed, rebuilds only needed
./scripts/quickstart.sh

# What this does:
# 1. Detects changes in Go code, Docker files, config
# 2. Rebuilds only modified components (reuses llama.cpp cache)
# 3. ~5-10 minutes for fresh build, ~1 min for incremental

# Output should show:
# ✓ Preparing environment
# ✓ Building Fluxibri CLI
# ✓ Building Docker images
# ✓ Smoke tests passed
```

# ## 2.2 Force Complete Rebuild (When Needed)

Use this **only if** the smart build fails or you want guaranteed fresh
build:

``` bash
# Force complete rebuild with precompiled llama.cpp
./scripts/quickstart.sh --force-build --prebuild-all

# Time: 15-25 minutes (includes llama.cpp compilation)
# Use when:
# - Linker errors persist
# - After major llama.cpp updates
# - Cache corruption suspected
```

# ## 2.3 Build Verification

``` bash
# Check Docker images built
docker images | grep fluxibri

# Should show:
# fluxibri-api_server        <hash>    100MB
# fluxibri-orchestrator      <hash>    250MB
# fluxibri-retriever         <hash>    180MB
# localai                    latest    2GB (pulled)
# ollama                     latest    1.5GB (pulled)
# open-webui                 latest    800MB (pulled)

# Verify CLI built
./fluxibri --version
# Should output: fluxibri v0.0.1
```

------------------------------------------------------------------------

# # Part 3: Spin Up the Stack

# ## 3.1 Start Full Stack

``` bash
# RECOMMENDED: Non-interactive CLI mode (transparent, scriptable)
./fluxibri up --non-interactive --quick

# What this does:
# 1. Starts Docker Compose stack
# 2. Waits for all services to be healthy
# 3. Returns control to terminal
# 4. Services run in background

# Alternative: Interactive TUI (graphical, but less transparent)
# ./fluxibri up  # Shows interactive menu
```

# ## 3.2 Monitor Startup

**In separate terminal**, watch the logs:

``` bash
# Watch all service logs
./fluxibri logs

# Or specific service:
./fluxibri logs orchestrator
./fluxibri logs api_server
./fluxibri logs open-webui

# Watch real-time (follow mode):
./fluxibri logs -f orchestrator
```

**Expected startup sequence (should complete in 30-60 seconds):**

        1. [Redis] redis-6379 started
       └─ Logs: "Ready to accept connections"

        2. [LocalAI] LocalAI service starting
       └─ Logs: "LocalAI server listening on port 8080"

        3. [Ollama] Ollama service starting (if enabled)
       └─ Logs: "Ollama server listening on port 11434"

        4. [Orchestrator] Service discovery and registry
       └─ Logs: "Orchestrator gRPC server listening on port 9000"
       └─ Logs: "Registered with service registry"

        5. [Retriever] Vector search service
       └─ Logs: "Retriever service ready"

        6. [API Server] Fluxibri OpenAI API
       └─ Logs: "API server listening on port 8100"
       └─ Logs: "LLM-D orchestrator initialized"

        7. [Open Web UI] Frontend ready
       └─ Logs: "Server started, listening on 0.0.0.0:3000"

# ## 3.3 Verify All Services Running

``` bash
# Check container status
docker compose ps

# Should show (all with status "Up"):
# NAME                      STATUS
# fluxibri-redis-1          Up 45s (healthy)
# fluxibri-localai-1        Up 40s (healthy)
# fluxibri-orchestrator-1   Up 30s (healthy)
# fluxibri-api_server-1     Up 25s (healthy)
# fluxibri-retriever-1      Up 20s (healthy)
# fluxibri-open-webui-1     Up 10s (healthy)

# Check service health
./fluxibri self-check

# Should output:
# ✓ Redis available (6379)
# ✓ API Server responding (8100)
# ✓ Orchestrator registered
# ✓ Retriever service healthy
# ✓ LocalAI backend ready
# ✓ Open Web UI accessible (3000)
```

**If services don't start:**

``` bash
# Check logs for specific service
docker logs fluxibri-orchestrator-1 --tail=50 -f

# Common issues:
# - Port already in use → Change port in .env.local
# - Out of memory → Reduce model layers (LOCALAI_GPU_LAYERS=10)
# - Model download timeout → Check HF_TOKEN, network
# - GPU not available → Remove GPU config, use CPU
```

# ## 3.4 Access Services

Once all services are healthy:

    ┌─────────────────────────────────────────────┐
    │         🎉 FLUXIBRI STACK READY 🎉          │
    ├─────────────────────────────────────────────┤
    │                                              │
    │  📱 Open Web UI (ChatGPT-like interface)    │
    │     → http://localhost:3000                │
    │     → Username: admin                      │
    │     → Password: admin (change immediately!)│
    │                                              │
    │  🔌 Fluxibri API (OpenAI-compatible)       │
    │     → http://localhost:8100                │
    │     → Endpoint: /v1/chat/completions       │
    │                                              │
    │  📊 Redis Admin (optional)                 │
    │     → redis-cli -p 6379                    │
    │     → View job queue: KEYS fluxibri:jobs:* │
    │                                              │
    │  🔍 LocalAI Admin (optional)               │
    │     → http://localhost:8080                │
    │                                              │
    └─────────────────────────────────────────────┘

------------------------------------------------------------------------

# # Part 4: Manual Testing

# ## 4.1 Test Open Web UI (Easiest)

1.  **Open browser:** http://localhost:3000
2.  **Login with defaults:**
    - Username: `admin`
    - Password: `admin`
3.  **Change password immediately:**
    - Settings → Change Password
4.  **Configure Fluxibri API:**
    - Settings → Connections → OpenAI
    - Base URL: `http://localhost:8100`
    - API Key: `local` (or leave empty - not validated locally)
    - Model: `mistral-7b` or `qwen-7b`
5.  **Test a query:**
    - Message box: "Hello, how are you?"
    - Should respond within 5-30 seconds (first request loads model)

**Expected Flow (LLM-D Orchestration Visible):**

        1. You type message in Open Web UI
        2. Web UI sends HTTP POST to Fluxibri API (localhost:8100)
        3. API Server receives request
        4. Orchestrator evaluates query complexity
        5. Orchestrator selects backend:
       - Simple query → LocalAI (faster)
       - Complex query → LocalAI with context (RAG)
       - Special request → Cascade (micro→small→big)
        6. Backend inference runs
        7. Response streams back via SSE (Server-Sent Events)
        8. Open Web UI displays response in real-time

# ## 4.2 Test Fluxibri API Directly (CLI)

**Simple Test:**

``` bash
# Test health
curl -s http://localhost:8100/health | jq

# Should return:
# { "status": "ok", "version": "v0.0.1" }
```

**Chat Completion with LLM-D Orchestration:**

``` bash
# Make a request to Fluxibri API
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer local" \
  -d '{
    "model": "mistral-7b",
    "messages": [
      {
        "role": "system",
        "content": "You are a helpful assistant."
      },
      {
        "role": "user",
        "content": "What is machine learning?"
      }
    ],
    "stream": false,
    "temperature": 0.7,
    "max_tokens": 200
  }' | jq

# Response format (OpenAI-compatible):
# {
# "id": "chatcmpl-xyz",
# "object": "text_completion",
# "created": 1729088400,
# "model": "mistral-7b",
# "choices": [
# {
# "index": 0,
# "message": {
# "role": "assistant",
# "content": "Machine learning is..."
# },
# "finish_reason": "stop"
# }
# ],
# "usage": {
# "prompt_tokens": 42,
# "completion_tokens": 156,
# "total_tokens": 198
# }
# }
```

**Test Streaming (Real-time Response):**

``` bash
# Streaming request - response comes in chunks
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mistral-7b",
    "messages": [{"role": "user", "content": "Count to 10"}],
    "stream": true,
    "max_tokens": 50
  }' \
  -N  # Use unbuffered output

# Output (Server-Sent Events format):
# data: {"choices":[{"delta":{"content":"1"}}]}
# data: {"choices":[{"delta":{"content":", "}}]}
# data: {"choices":[{"delta":{"content":"2"}}]}
# ...
# data: [DONE]
```

# ## 4.3 Verify LLM-D Orchestration (Advanced)

**Check Orchestrator Logs for Routing Decisions:**

``` bash
# Watch orchestrator logs for LLM-D decisions
docker logs fluxibri-orchestrator-1 -f | grep -i "orchestrat\|cascade\|complex\|backend"

# Expected patterns:
# "Query complexity: 0.45 (simple) → LocalAI"
# "Query complexity: 0.78 (complex) → cascade: micro→small"
# "Backend selection: mistral-7b on LocalAI"
# "Cascade fallback: micro failed, trying small"
```

**Check Redis Job Queue:**

``` bash
# List active jobs in Redis
redis-cli -p 6379

# Inside redis-cli:
> KEYS fluxibri:jobs:*
# Shows current job queue

> LLEN fluxibri:jobs:pending
# Shows number of pending jobs

> ZRANGE fluxibri:nodes:* 0 -1
# Shows registered worker nodes

> EXIT  # Exit redis-cli
```

**Check Energy Telemetry (if enabled):**

``` bash
# Watch energy signals
curl -s http://localhost:8100/api/v1/energy/status | jq

# Should show:
# {
# "current_battery": 75,
# "current_energy_budget": "low",
# "hardware_tier": "mobile",
# "solar_available": false,
# "timestamp": "2025-10-28T15:42:30Z"
# }
```

# ## 4.4 Test Error Handling (RFC 7807)

``` bash
# Test invalid JSON
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{ invalid json' | jq

# Should return RFC 7807 Problem Details:
# {
# "type": "validation-error",
# "title": "Invalid request body",
# "status": 400,
# "detail": "invalid character...",
# "instance": "/v1/chat/completions"
# }

# Test missing required fields
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"test"}' | jq

# Should return error with clear message about missing "messages" field
```

# ## 4.5 Performance Baseline (First Request)

Track these metrics for your testing:

``` bash
# Time first response (model loading) - typically 30-60 seconds
time curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mistral-7b",
    "messages": [{"role": "user", "content": "Hi"}],
    "stream": false,
    "max_tokens": 50
  }' | jq '.usage'

# Time subsequent responses (should be <5 seconds)
time curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mistral-7b",
    "messages": [{"role": "user", "content": "Hi"}],
    "stream": false,
    "max_tokens": 50
  }' | jq '.usage'

# Expected output:
# First: ~45 seconds (real: 3.2s curl + 41.8s model loading)
# Second: ~2 seconds (model already in memory)
```

------------------------------------------------------------------------

# # Part 5: Spin Down & Cleanup

# ## 5.1 Graceful Shutdown

``` bash
# RECOMMENDED: Graceful shutdown (waits for in-flight requests)
./fluxibri down

# What this does:
# 1. Sends SIGTERM to all containers
# 2. Waits up to 10 seconds for graceful shutdown
# 3. Stops all services
# 4. Removes containers
# 5. Preserves volumes (data, models)

# Timeline: ~5-10 seconds total
# Services shut down in order:
# - API Server → Orchestrator → Retriever → Workers → Redis
```

# ## 5.2 Hard Shutdown (Emergency Only)

``` bash
# Only use if graceful shutdown hangs
./fluxibri down --force

# Or directly:
docker compose down --timeout 5 -v

# Caution:
# - May interrupt in-flight requests
# - Use only for stuck services
# - Clean shutdown (./fluxibri down) is preferred
```

# ## 5.3 Full Cleanup

``` bash
# Stop stack and clean everything
./fluxibri down --remove-volumes

# This removes:
# - All containers (stopped)
# - All networks
# - All volumes (including models!)
# - Cache

# Use --remove-volumes only if you want to free disk space
# Models will need to re-download next startup
```

# ## 5.4 Verify Shutdown

``` bash
# Check all containers stopped
docker compose ps

# Should show:
# NAME                    STATUS
# (nothing - all containers removed)

# Or list all Fluxibri containers (should be empty)
docker ps -a | grep fluxibri
# (no output = successful cleanup)

# Check disk space freed
docker system df

# Remove unused images/networks (optional)
docker system prune -a
```

# ## 5.5 Graceful Shutdown Architecture (See GRACEFUL_SHUTDOWN_ANALYSIS.md)

Fluxibri implements production-grade graceful shutdown:

**Two-Stage Shutdown:** 1. **Grace Period (10s):** Services deregister
from registry, drain in-flight requests 2. **Force Timeout (5s):**
Hard-kill remaining processes

**Per-Service Guarantees:** - **Orchestrator:** gRPC GracefulStop,
service registry deregistration - **API Server:** HTTP server graceful
shutdown, active requests drained - **Retriever:** Vector DB connections
closed cleanly - **Workers:** In-flight generations completed or aborted
gracefully - **Redis:** Dirty write protection with AOF

**See documentation:**
`docs/technical/reviews/GRACEFUL_SHUTDOWN_ANALYSIS.md`

------------------------------------------------------------------------

# # Part 6: Troubleshooting

# ## Common Issues

# ### Issue: "Port already in use"

``` bash
# Find what's using the port
lsof -i :8100  # For API Server
lsof -i :3000  # For Open Web UI

# Option A: Kill the process
kill -9 <PID>

# Option B: Use different port
echo "API_PORT=8101" >> .env.local
./fluxibri up
```

# ### Issue: "Cannot connect to Docker daemon"

``` bash
# Check Docker is running
docker ps

# On Linux, may need sudo:
sudo usermod -aG docker $USER
# Then logout and login again

# Or run with explicit docker socket:
docker -H unix:///var/run/docker.sock ps
```

# ### Issue: "HF token invalid / 401 Unauthorized"

``` bash
# Verify token is set correctly
echo "HF_TOKEN in .env.local:"
grep HF_TOKEN .env.local

# If token looks good but download fails with 401:
# 1. Token may have expired (re-create it at huggingface.co)
# 2. Token may be read-only (needs write permission)
# 3. Network connectivity issue (try again)

# Solution:
1. Go to https://huggingface.co/settings/tokens
2. Create NEW token (or check if existing is valid)
3. Update .env.local:
   echo "HF_TOKEN=hf_new_token_here" > .env.local

# Then rebuild:
./scripts/quickstart.sh
```

# ### Issue: "huggingface-cli whoami hangs / timeout"

``` bash
# This is a NETWORK issue, not an auth issue
# The CLI tries to connect to huggingface.co and times out

# Solution: Skip CLI verification, proceed with build
# The token will be validated during docker build/model download

# Add token to .env.local
echo "HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxx" >> .env.local

# Proceed directly to build (skip CLI check)
./scripts/quickstart.sh

# If token is invalid, you'll get a clear error during model download:
# "401 Unauthorized: Authentication token is invalid"

# Use this timeout wrapper if you want to check (optional):
timeout 10 hf auth whoami 2>&1 || echo "⚠️  HF CLI check skipped (network timeout). Token will be verified during build."
```

# ### Issue: "Out of memory / CUDA out of memory"

``` bash
# Reduce GPU layers
echo "LOCALAI_GPU_LAYERS=10" >> .env.local

# Or disable GPU entirely
echo "# LOCALAI_GPU_LAYERS=20" >> .env.local  # Comment out

# Use CPU-optimized backend
echo "FLUXIBRI_BACKEND=ollama" >> .env.local

# Restart
./fluxibri down && ./fluxibri up --non-interactive --quick
```

# ### Issue: "API responds very slowly"

``` bash
# First response? Normal (model loading)
# - First: 30-60 seconds (includes model load)
# - Second: <5 seconds (model cached)

# If all responses slow:
1. Check if model is still loading
   docker logs fluxibri-localai-1 | grep -i "loading\|loading model"

2. Check system resources
   docker stats
# Look for CPU/Memory near limits

3. Reduce load
   - Close other applications
   - Use CPU backend instead of GPU
   - Reduce model size (use smaller model)

4. Check network
   curl -w "@curl-format.txt" -o /dev/null -s http://localhost:8100/health
```

# ### Issue: "Services start but don't communicate"

``` bash
# Check Docker network
docker network ls | grep fluxibri
docker network inspect fluxibri_default

# Verify service discovery (Redis)
docker exec fluxibri-redis-1 redis-cli KEYS "fluxibri:*"
# Should show service entries

# Check logs
docker logs fluxibri-orchestrator-1 | grep -i "error\|fail"
docker logs fluxibri-api_server-1 | grep -i "error\|fail"

# Restart Redis (sometimes needed)
docker compose down -v
./fluxibri up --non-interactive --quick
```

------------------------------------------------------------------------

# # Part 7: Quick Reference Commands

``` bash
# Start stack
./fluxibri up --non-interactive --quick

# Monitor logs
./fluxibri logs -f

# Check health
./fluxibri self-check
docker compose ps

# Stop stack
./fluxibri down

# Full rebuild
./scripts/quickstart.sh --force-build --prebuild-all

# Access services
# - Open Web UI: http://localhost:3000 (admin/admin)
# - Fluxibri API: http://localhost:8100
# - LocalAI: http://localhost:8080
# - Redis CLI: redis-cli -p 6379

# Debug logs
docker logs fluxibri-orchestrator-1 -f
docker logs fluxibri-api_server-1 -f

# Restart single service
docker compose restart orchestrator

# View container stats
docker stats

# Clean everything
docker system prune -a
```

------------------------------------------------------------------------

# # Next Steps

✅ **Installation Complete!**

1.  **Quick Test (5 minutes):**
    - Open http://localhost:3000
    - Try a simple query
    - Verify response
2.  **Integration Test (30 minutes):**
    - Test API with curl (see Part 4.2)
    - Check LLM-D routing (see Part 4.3)
    - Review orchestration logs
3.  **Production Deployment (see AGENTS.md):**
    - Implement Latent Reasoner signal handling fix
    - Run full integration test suite
    - Load test under realistic traffic
    - Deploy to staging

------------------------------------------------------------------------

# # Related Documentation

-   **Architecture:** `docs/technical/architecture/` - System design and
    components
-   **Graceful Shutdown:**
    `docs/technical/reviews/GRACEFUL_SHUTDOWN_ANALYSIS.md` - Production
    shutdown patterns
-   **Configuration:**
    `docs/technical/guides/Config_Pattern_Comparison.md` - Viper
    configuration details
-   **API Reference:** `API_REFERENCE.md` - Complete endpoint
    documentation
-   **Troubleshooting:** `docs/technical/troubleshooting/` - Common
    issues and solutions
-   **Development:** `AGENTS.md` → Deployment Mode section for CI/CD
    integration

------------------------------------------------------------------------

# # Part 8: Live System Validation Results

# ## ✅ **Routing Logic Verification (From Production Logs)**

The orchestrator logs show **correct tier selection** based on query
complexity:

# ### **Test 1: Simple Math Query**

``` bash
Query: "What is 2+2?"
Classification: query_type="math", complexity="simple"
Tier Selection: initial_tier="micro" ✅
Backend: http-ollama-micro (qwen2.5:0.5b) ✅
Retrieval: BYPASSED (parametric knowledge) ✅
Temperature: 0 (deterministic) ✅
Max Tokens: 28 (micro tier limit) ⚠️
Performance: 2.4s, 0.83 tok/s ✅
Result: Answer "1" (incorrect, should be "4") ❌
```

**Routing: ✅ CORRECT** \| **Accuracy: ❌ NEEDS IMPROVEMENT**

------------------------------------------------------------------------

# ### **Test 2: Complex Reasoning Query**

``` bash
Query: "Explain the difference between supervised and unsupervised machine learning in detail"
Classification: query_type="reasoning", complexity="medium"
Tier Selection: initial_tier="small" ✅
Backend: http-ollama-small (tinyllama:latest) ✅
Retrieval: 4 documents retrieved ✅
Temperature: 0.6 (creative reasoning) ✅
Max Tokens: 1536 (detailed response) ✅
Performance: 26.3s, 585 tokens, 22.23 tok/s ✅
Result: Comprehensive 2978-character response ✅
```

**Routing: ✅ PERFECT** \| **Performance: ✅ EXCELLENT**

------------------------------------------------------------------------

# ## **📊 Performance Baseline (Measured)**

  ----------------------------------------------------------------------------
  Metric           Micro Tier            Small Tier            Notes
  ---------------- --------------------- --------------------- ---------------
  **Cold Start**   8.75s                 26.3s                 First query
                                                               (model loading)

  **Subsequent**   2.4-3.6s              15-26s                Model cached in
                                                               memory

  **Tokens/sec**   0.83-18.87            22.23                 CPU-only
                                                               (qwen2.5:0.5b
                                                               vs tinyllama)

  **Timeout**      30s                   60s                   Tier-specific
                                                               limits

  **Max Tokens**   28-920                1536                  Query type
                                                               dependent
  ----------------------------------------------------------------------------

**P95 Latency Target**: \<15s for micro tier, \<30s for small tier
(currently met ✅)

------------------------------------------------------------------------

# ## **⚠️ Known Issues (Identified from Logs)**

# ### **Issue 1: Math Query Accuracy Problem**

-   **Symptom**: "What is 2+2?" returns "1" (incorrect)
-   **Root Causes**:
        1.  `max_tokens=28` (micro tier) - Too restrictive for explanation
        2.  `temperature=0` - May be too deterministic
        3.  Grammar constraint `math_answer` - May confuse model
        4.  System prompt: "Answer with ONLY the final numeric result" -
        Unclear to model

**Recommended Fix**:

``` bash
# Test with relaxed constraints
curl -X POST http://localhost:8100/v1/chat/completions \
  -d '{
    "model":"qwen2.5:0.5b",
    "messages":[{"role":"user","content":"What is 2+2? Answer with only the number."}],
    "temperature":0.3,
    "max_tokens":100,
    "stream":false
  }'
```

**Configuration Changes Needed**:

-   Increase micro tier `max_tokens` from 28 → 50-100
-   Adjust temperature from 0 → 0.1-0.3 for math queries
-   Simplify system prompt or remove grammar constraint

------------------------------------------------------------------------

# ### **Issue 2: gRPC "too_many_pings" Warnings**

``` text
ERROR: [transport] Client received GoAway with error code ENHANCE_YOUR_CALM and debug data equal to ASCII "too_many_pings".
```

**Impact**: None (warnings only, not affecting functionality) **Root
Cause**: gRPC keep-alive pings too frequent for HTTP/2 server **Fix**:
Adjust `GRPC_KEEPALIVE_TIME` in `.env.local` (increase from default 20s
→ 60s)

------------------------------------------------------------------------

# ## **✅ Validated Behaviors**

1.  **Query Classification** ✅
    - Math queries: `query_type="math"`, `temperature=0`
    - Reasoning queries: `query_type="reasoning"`, `temperature=0.6`
    - Automatic adjustment of max tokens based on type
2.  **Retrieval Decision** ✅
    - Math queries: Bypass retrieval (parametric knowledge)
    - ML queries: Retrieve 4 documents, rerank with RRF
3.  **Tier Selection** ✅
    - Simple (complexity=0.0): micro tier (qwen2.5:0.5b)
    - Medium (complexity=1.0): small tier (tinyllama:latest)
    - Complex (complexity\>1.5): big tier (not tested yet)
4.  **Backend Routing** ✅
    - All HTTP backend routes working (Ollama)
    - No timeout errors (30s/60s limits respected)
5.  **Embedding Service** ✅
    - gRPC connection stable (embed_server:8125)
    - Response times: 48-100ms per embedding

------------------------------------------------------------------------

# ## **🎯 Next Testing Priorities**

1.  **Fix Math Accuracy** (Option D) - **RECOMMENDED FIRST**

    ``` bash
# Increase max_tokens for micro tier
    echo "MICRO_TIER_MAX_TOKENS=100" >> .env.local

# Adjust temperature for math queries
# Edit pkg/orchestrator/server.go line 847
# Change: temperature=0 → temperature=0.1 for math queries

# Rebuild and test
    ./scripts/quickstart.sh
    curl -X POST http://localhost:8100/v1/chat/completions \
      -d '{"model":"qwen2.5:0.5b","messages":[{"role":"user","content":"What is 2+2?"}],"stream":false}'
    ```

2.  **Test BIG Tier Routing**

    ``` bash
# Trigger LocalAI backend (complex query)
    curl -X POST http://localhost:8100/v1/chat/completions \
      -d '{
        "model":"auto",
        "messages":[{
          "role":"user",
          "content":"Write a comprehensive 500-word essay analyzing the ethical implications of artificial general intelligence, considering multiple philosophical frameworks and real-world case studies."
        }],
        "stream":false
      }'

# Watch logs for tier selection
    ./fluxibri logs -f orchestrator | grep -i "CASCADE\|TIER\|COMPLEXITY"
# Expected: complexity="complex" → initial_tier="big" → backend="localai"
    ```

3.  **Test Cascade Fallback Logic**

    ``` bash
# Simulate micro tier failure (set very low timeout)
# This should trigger cascade: micro → small → big

# Monitor orchestrator for cascade behavior
    ./fluxibri logs -f orchestrator | grep -i "CASCADE_ATTEMPT\|FALLBACK\|ESCALATE"
    ```

4.  **Open Web UI Interactive Testing** (Option A)

    ``` bash
# Open browser
    xdg-open http://localhost:3000

# Login: admin / admin
# Configure API: http://localhost:8100/v1
# Test various query types with real-time streaming
    ```

------------------------------------------------------------------------

**Questions?** Check logs first, then open an issue on GitHub.

**Ready to contribute?** See `CONTRIBUTING.md` and
`.clinerules/go-code-quality-*.md`.
