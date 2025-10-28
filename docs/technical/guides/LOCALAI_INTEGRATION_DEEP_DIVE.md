# LocalAI Integration Deep Dive

# # Current Setup

    LocalAI v3.0.0 (from docker-compose.yml)
    ├─ OpenAI-compatible API (port 8080)
    ├─ WebUI (built-in, port 8080/app)
    ├─ Model Loading
    │  ├─ gpt-3.5-turbo (via Mistral 7B)
    │  └─ qwen3-0.6b
    └─ CPU inference (no GPU acceleration currently)

# # What is LocalAI?

**LocalAI is NOT just a model server.** It's:

1.  **OpenAI API Compatibility Layer**
    - `/v1/chat/completions`
    - `/v1/embeddings`
    - `/v1/audio/transcriptions` (Whisper)
    - `/v1/images/generations` (DALL-E compatible)
    - Fully compatible with OpenAI client libraries
2.  **Model Format Abstraction**
    - Converts GGUF models ↔ Ollama format ↔ HuggingFace models
    - Backend agnostic (llama.cpp, vLLM, etc.)
    - Automatic model download from HuggingFace
3.  **Configuration-Driven**
    - YAML profiles for models
    - Template-based model definitions
    - No code changes needed for new models
4.  **Web UI** (what we currently see at 8080)
    - Chat interface
    - Model management
    - Settings

# # LocalAI Architecture (Version 3.0.0 & Latest)

# ## Key Components

**API Server** → Receives HTTP requests ↓ **Model Management** →
Load/unload models dynamically ↓ **Backend Selection** → Route to
llama.cpp, vLLM, etc. ↓ **Inference Engine** → Execute model ↓
**Response Formatting** → Return OpenAI-compatible JSON

# ## Configuration Hierarchy

        1. Command-line flags (highest priority)
        2. Environment variables
        3. YAML config files (/etc/localai/, ~/.localai/, ./models/)
        4. Defaults (lowest priority)

# ## Model Profiles (YAML)

Example: `gpt-3.5-turbo.yaml`

``` yaml
name: gpt-3.5-turbo
description: "Mistral 7B instruction-tuned model"
model: mistral-7b-instruct-v0.2
backend: llama-cpp-python    # or vllm, ollama, etc.
parameters:
  temperature: 0.7
  top_k: 40
  top_p: 0.95
  context_size: 4096
  max_tokens: 2048
  quantization: Q4_K_M       # Model quantization level
prompt_template: "chat-ml"    # Prompt template for this model
```

# # Getting Latest LocalAI

# ## Option 1: Update Docker Image (Recommended)

``` bash
# Check for new versions
docker pull localai/localai:latest
docker inspect localai/localai:latest --format='{{.RepoTags}}'

# Or use specific version
docker pull localai/localai:v3.1.0
```

# ## Option 2: Build from Source (For Custom Features)

``` bash
git clone https://github.com/mudler/LocalAI.git
cd LocalAI
git tag -l | sort -V | tail -10  # See latest versions
git checkout v3.1.0              # or latest

# Build with GPU support (if needed)
make build ENABLE_CUDA=1

# Build Docker image
docker build -t localai-custom:v3.1.0 .
```

# ## Latest LocalAI Features (as of Oct 2025)

**Recent Additions:** - vLLM backend support (10-50× faster inference) -
SGLang backend (structured output) - Distributed inference (multi-GPU) -
Streaming responses (improved) - Function calling (OpenAI compatible) -
Vision models support (Claude, GPT-4V compatible) - Token usage
tracking - Request rate limiting - API key management - Model
hot-swapping (no restart)

# # How Fluxibri Will Extend LocalAI

# ## Approach: Wrap, Don't Fork

    ┌──────────────────────────────────────────────────┐
    │         FLUXIBRI LAYER (New!)                   │
    │  ├─ Cascade Logic (big → small → micro)         │
    │  ├─ Energy Mode Selection                       │
    │  ├─ Performance Metrics Collection              │
    │  ├─ Web Research Integration                    │
    │  └─ Advanced Orchestration                      │
    └──────────────────────────────────────────────────┘
                            ↓
              (Standard OpenAI API calls)
                            ↓
    ┌──────────────────────────────────────────────────┐
    │    LOCALAI (v3.0.0 → v3.1.0 → future)          │
    │    ✓ Model loading & management                 │
    │    ✓ OpenAI-compatible endpoints                │
    │    ✓ Backend abstraction                        │
    │    ✓ Streaming responses                        │
    └──────────────────────────────────────────────────┘

**Key Insight**: Fluxibri doesn't need to modify LocalAI internals.
We: 1. Call LocalAI's standard API endpoints 2. Wrap responses with
metadata (which backend, cascade info, etc.) 3. Add business logic on
top 4. LocalAI updates don't break us

# # Integration Strategy: 3-Tier Wrapper

# ## Tier 1: REST Status Wrapper (Orchestrator Health Info)

**Purpose**: Expose orchestrator cascade status to web UI

**New Service**: `cmd/orchestrator-status-api/`

``` go
// orchestrator-status-api/main.go
package main

import "github.com/mfahsold/fluxibri_core/pkg/orchestrator"

// Returns current cascade status as JSON
type CascadeStatus struct {
    ActiveWorkers   []WorkerInfo     `json:"active_workers"`
    SelectedTier    string           `json:"selected_tier"`
    FallbackTier    string           `json:"fallback_tier"`
    Metrics         PerformanceData  `json:"metrics"`
}

// GET /api/cascade/status
func GetCascadeStatus() CascadeStatus { ... }

// GET /api/workers/health
func GetWorkerHealth() []WorkerHealth { ... }

// GET /api/metrics
func GetMetrics() PerformanceMetrics { ... }
```

# ## Tier 2: Streaming Response Wrapper (Response Metadata)

**Purpose**: Augment LocalAI responses with Fluxibri metadata

**Current Flow**:

    curl POST http://localhost:8100/v1/chat/completions
    → API Server calls Orchestrator
    → Orchestrator routes to http-localai-big
    → LocalAI processes (gpt-3.5-turbo)
    → Returns JSON

**Enhanced Flow**:

    Fluxibri Web UI
    → POST /api/chat/completions (to Fluxibri API wrapper)
    → Add metadata headers (cascade status, selected_backend, etc.)
    → Forward to http://localhost:8100/v1/chat/completions
    → Wrap response with:
       {
         "choices": [...],              // from LocalAI
         "fluxibri_metadata": {          // NEW!
           "backend_used": "http-localai-big",
           "tier": "big",
           "latency_ms": 1234,
           "tokens_per_second": 45,
           "cascade_fallback": false,
           "energy_mode": "performance"
         }
       }

# ## Tier 3: Web UI (Next.js Dashboard)

**Purpose**: Beautiful UI with cascade visualization

    Fluxibri Web UI (port 3000)
    ├─ Chat Component
    │  ├─ Text Input
    │  ├─ Model Selector (via orchestrator)
    │  ├─ Tier Selector (big/small/micro)
    │  ├─ Energy Mode (eco/power/performance/turbo)
    │  ├─ Web Research Toggle
    │  └─ Send Button
    ├─ Response Display
    │  ├─ Streaming text
    │  ├─ Backend info badge
    │  ├─ Performance metrics
    │  └─ Cascade visualization (if fallback occurred)
    ├─ Dashboard
    │  ├─ Active workers chart
    │  ├─ Performance timeline
    │  ├─ Model availability
    │  └─ System health
    └─ Settings
       ├─ Temperature/top_k/top_p
       ├─ Max tokens
       ├─ Advanced options
       └─ LocalAI model management (read-only display)

# # LocalAI Configuration for Fluxibri

# ## Recommended docker-compose.yml Update

``` yaml
localai:
  image: localai/localai:v3.0.0
  ports:
    - "8080:8080"
  environment:
# Core config
    MODELS_PATH: /models
    THREADS: 4
    CONTEXT_SIZE: 4096

# Optional: Enable faster inference
# BACKEND_ASSETS_PATH: /usr/share/local-ai/backend
# GPU_LAYERS: 0  # For CPU-only; set to 20+ for GPU

# Optional: Enable vLLM for speed
# ENABLE_VLLM: 1
# VLLM_API_KEY: $(VLLM_API_KEY)
  volumes:
    - ${MODEL_CACHE:-${HOME}/fluxibri-models}:/models
    - ./config/localai:/etc/localai:ro  # Optional: custom profiles
  healthcheck:
    test: ["CMD", "curl", "-f", "http://localhost:8080/v1/models"]
    interval: 30s
    timeout: 10s
    retries: 3
```

# ## Custom Model Profiles (Optional)

**File**: `config/localai/gpt-3.5-turbo.yaml`

``` yaml
name: gpt-3.5-turbo
description: "Fast, capable model for Fluxibri"
model: mistral-7b-instruct-v0.2.Q4_K_M
backend: llama-cpp-python
parameters:
  temperature: 0.7
  top_k: 40
  top_p: 0.9
  context_size: 4096
  max_tokens: 2048
prompt_template: chat-ml
```

Mount this in docker-compose.yml:

``` yaml
volumes:
  - ./config/localai:/etc/localai:ro
```

Then LocalAI will auto-load these profiles!

# # Phase-by-Phase Implementation

# ## Phase 1: LocalAI Latest + Status API (Weeks 1-2)

**Goals**: - Update to LocalAI latest version - Create REST status
wrapper (orchestrator → web UI) - Test all models load correctly

**Tasks**: - \[ \] Update docker-compose.yml to localai:latest - \[ \]
Create `cmd/orchestrator-status-api/` service - \[ \] Document LocalAI
model profiles - \[ \] Test with Fluxibri HTTP backend adapter

**Expected**: - LocalAI at 8080 works perfectly - Status API at 9002
provides cascade info - No breaking changes to existing code

# ## Phase 2: Next.js Web UI (Weeks 3-4)

**Goals**: - Build Fluxibri-specific web interface - Integrate cascade
visualization - Performance metrics display

**Tasks**: - \[ \] Scaffold Next.js project - \[ \] Create chat
interface - \[ \] Build dashboard components - \[ \] Integrate with
orchestrator status API

**Expected**: - Web UI at port 3000 - LocalAI UI still works at 8080 -
Users can choose which to use

# ## Phase 3: Advanced Features (Weeks 5+)

**Goals**: - Energy mode selection - Web research integration - Advanced
model parameters

**Tasks**: - \[ \] Energy mode selector in UI - \[ \] Web research
integration UI - \[ \] Model comparison view - \[ \] Performance
profiling dashboard

# # Key Files to Monitor in LocalAI Updates

When upgrading LocalAI, watch these:

    LocalAI/
    ├── pkg/api/                    # API endpoints
    ├── pkg/model/                  # Model loading
    ├── pkg/backend/                # Backend implementations
    ├── pkg/config/                 # Configuration schema
    ├── docs/                       # API documentation
    └── models/                     # Model definitions

If these change significantly, we need to update our: - API wrapper
(cmd/orchestrator-status-api/) - Model discovery logic - Response
parsing

# # Checklist: Update LocalAI

``` bash
# 1. Check latest version
docker pull localai/localai:latest
docker run --rm localai/localai:latest --version

# 2. Update docker-compose.yml
TAG=latest  # or specific version like v3.1.0

# 3. Test with current models
docker compose up -d localai
sleep 30
curl http://localhost:8080/v1/models

# 4. Test all endpoints
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-3.5-turbo","messages":[{"role":"user","content":"hi"}]}'

# 5. Verify Fluxibri integration
curl http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-3.5-turbo","messages":[{"role":"user","content":"hi"}]}'

# 6. Check logs for errors
docker compose logs localai | tail -50
```

# # Next Steps

1.  **Immediate**: Create `cmd/orchestrator-status-api/` for web UI
    integration
2.  **This Week**: Scaffold Next.js Fluxibri Web UI
3.  **Next Week**: Integrate cascade visualization
4.  **Goal**: Beautiful, functional Fluxibri UI at port 3000 while
    keeping LocalAI pristine

# # References

-   LocalAI Official: https://localai.io
-   LocalAI GitHub: https://github.com/mudler/LocalAI
-   LocalAI Model Gallery: https://models.localai.io
-   LocalAI Docs: https://localai.io/docs/getting-started/
-   OpenAI API Spec: https://platform.openai.com/docs/api-reference/chat
