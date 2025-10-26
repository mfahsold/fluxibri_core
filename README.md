title: Fluxibri Core
summary: Local-first AI orchestration with energy-aware processing and research-backed optimization
updated: 2025-10-27
review:
  needed: true
  tags:
    - documentation_update
    - architecture_overview
    - research_citations
    - performance_metrics
  summary: "Updated with comprehensive documentation references, research foundation details, and enhanced architecture overview."
---

# Fluxibri Core

**Local-First AI Orchestration** - Enterprise-grade orchestration for local AI inference with energy-aware scheduling, multi-backend support, and sub-second voice pipelines. HTTP-first architecture with LocalAI and Ollama as primary backends, with legacy llama.cpp support available.

## Version Alignment

Fluxibri's codebase is presently at **v0.0.1 (implementation)** while the architectural vision documents reference the **"v2.0 Backend Provider Strategy"**. The delta analysis confirms that roughly 87% of the v2.0 architecture is already shipped in v0.0.1. Use these two documents to anchor what exists today and what remains:

- `IMPLEMENTATION_ROADMAP.md` — canonical plan from v0.0.1 to the v0.1.0 production release.
- `DELTA_ANALYSIS.md` — side-by-side comparison of planned architecture vs. current implementation progress.

When referencing "v2.0" in other documentation, treat it as an architectural concept rather than a version tag in Git or the CLI. All user-facing tooling should keep using the v0.x semantic versioning sequence until the roadmap work lands.

## Operational Contexts

Choose your operational focus area:

| Role | Responsibilities |
|------|------------------|
| **Deploy Engineers** | Infrastructure setup, containers, scaling |
| **Integration Engineers** | Backend config, model selection, performance tuning |
| **Configuration Engineers** | Environment validation, migrations, troubleshooting |
| **Site Reliability** | Monitoring, health dashboards, incident response |
| **Development Engineers** | Building workers, backends, experimental features |

## System Characteristics

### HTTP-First Architecture
Fluxibri Core implements a modern HTTP-first architecture with intelligent backend selection:

- **LocalAI Integration** - Primary backend supporting OpenAI-compatible API with multi-backend flexibility (llama.cpp, vLLM, transformers)
- **Ollama Integration** - Secondary backend optimized for CPU inference and lightweight models
- **Legacy Support** - Optional llama.cpp CGO workers available for specialized use cases
- **Intelligent Routing** - Automatic backend selection based on query complexity, model requirements, and hardware capabilities
- **Energy-Aware Scheduling** - Load balancing across worker tiers with power consumption optimization
- **Multi-Backend Adaptation** - Seamless switching between HTTP backends without code changes

### Research-Backed Optimizations
Built on cutting-edge research in AI inference optimization:

- **Warp-Core Engine** - High-performance vector indexing with SIMD optimizations and GPU acceleration (50-80% memory reduction)
- **Latent Space Computing** - Vector-based reasoning pipelines reducing tokens by 50-80% via latent space transformations
- **Self-RAG Pattern** - Adaptive retrieval bypassing context search for 30-40% of queries (75s → <10s)
- **Evidence Gating** - Semantic similarity filtering improves retrieval precision
- **Query Classification** - Research-backed task detection with 15-25% quality improvement
- **Chain-of-Thought** - 30-50% reasoning improvement for complex problems

### Performance Optimizations
- **Self-RAG Pattern**: 75s → <10s for 30-40% of queries via adaptive retrieval bypass
- **Evidence Gating**: Semantic similarity filtering improves retrieval precision
- **Query Classification**: Research-backed task detection with 15-25% quality improvement
- **Chain-of-Thought**: 30-50% reasoning improvement for complex problems
- **Min-P Sampling**: 15-25% quality improvement over traditional Top-P/Top-K
- **Event-Based Timeout System**: Sliding window timeout accommodates ARM64 cold starts (69s TTFT) while maintaining P95 <15s latency

## System Requirements

### Minimum Requirements
- **Operating System**: Linux (Ubuntu 22.04+, Debian 12+), macOS 13+, or Windows 10+ (WSL2)
- **Architecture**: x86_64 (AMD64) or ARM64 (aarch64)
- **RAM**: 16GB minimum (32GB recommended for 7B+ models)
- **Storage**: 50GB+ free space (models + Docker images + build artifacts)
- **CPU**: 4+ cores with AVX2 support (for optimal performance)

### Software Dependencies
- **Go**: 1.21 or later (`go version`)
- **Docker**: 20.10 or later with Docker Compose (`docker --version`)
- **CMake**: 3.16 or later (`cmake --version`)
- **Git**: 2.30 or later (`git --version`)
- **Python**: 3.8+ (optional, for some ML tools)

### Network Requirements
- **Internet**: Required for model downloads (3-4GB initial, resumable)
- **Hugging Face**: Valid API token for model access
- **Docker Registry**: Access to pull base images

### Hardware Acceleration (Optional)
- **NVIDIA GPU**: CUDA 11.8+ with 8GB+ VRAM (for vLLM/SGLang backends)
- **AMD GPU**: ROCm 5.7+ or Vulkan 1.3+ (for LocalAI/Ollama GPU acceleration)
- **Qualcomm/Adreno**: OpenCL or Vulkan support (for mobile/embedded)

### Development Setup
For contributors and developers:
- **RAM**: 32GB+ recommended
- **Storage**: 100GB+ for multiple model variants
- **CPU**: 8+ cores for parallel builds
- **Network**: Fast internet for frequent rebuilds and testing

## Documentation System

Fluxibri features comprehensive, research-backed documentation:

### 📚 **Package Documentation**
- **14+ Core Packages** fully documented with architecture overviews
- **Research Citations** throughout codebase (Self-RAG, Chain-of-Thought, etc.)
- **Performance Characteristics** documented for all major components
- **Usage Examples** provided for complex features and integrations

### 🔧 **Configuration Management**
- **Type-Safe Configuration** with validation and environment variable mapping
- **Multi-Source Loading** (env vars, .env files, config files, defaults)
- **Comprehensive Validation** with helpful error messages and suggestions
- **Helper Functions** for common configuration access patterns

### 🎯 **Key Documentation Areas**
- **Architecture Guides**: System design and component interactions
- **Performance Tuning**: Optimization strategies and benchmarking
- **Troubleshooting**: Common issues and debugging procedures
- **API References**: Complete interface documentation with examples
- **Research Foundation**: Academic citations and implementation rationale

### 📖 **Documentation Coverage**
- **14+ Core Packages** with comprehensive package-level documentation
- **Research Citations** throughout codebase (Self-RAG, Chain-of-Thought, etc.)
- **Performance Metrics** documented for all major components
- **Usage Examples** provided for complex features and integrations
- **Configuration Guides** with environment variable references
- **Architecture Overviews** explaining multi-stage processing pipelines

### 🔍 **Package Documentation**
- `pkg/config` - Type-safe configuration management with validation
- `pkg/orchestrator` - Core query processing and worker orchestration engine
- `pkg/llm_service` - Multi-backend language model abstraction layer
- `pkg/retriever` - Document retrieval with multi-backend fallback
- `pkg/embedding` - Vector embedding services with automatic backend selection
- `pkg/warpstore` - High-performance vector indexing (Warp-Core)
- `pkg/memvid` - Video-based document storage with GPU acceleration
- `pkg/webresearch` - Web research pipeline with provider coordination
- `pkg/voicesvc` - Real-time voice processing with WebRTC integration
- `pkg/workerregistry` - Worker registration and health monitoring
- `pkg/workerbase` - Common worker infrastructure and lifecycle management

## Getting Started

⚠️ **Storage Requirements**: Fluxibri downloads ~50GB of AI models during setup. Ensure you have sufficient disk space before starting.

### Reusing Existing Models

If you have models from a previous installation:

```bash
# Set MODEL_CACHE to your existing model directory
echo "MODEL_CACHE=/path/to/existing/models" >> .env.local

# Skip downloads during setup
./scripts/quickstart.sh --skip-models
```

**Automatic Configuration**: Setting `MODEL_CACHE` automatically configures all model paths - no manual setup required!

### Option 1: Automated Quickstart (RECOMMENDED)
```bash
# DRY build system - detects changes and rebuilds only what's needed
./scripts/quickstart.sh

# Troubleshooting: Force complete rebuild if changes aren't detected
./scripts/quickstart.sh --force-build --prebuild-all
```

**HTTP-First Setup**: The quickstart automatically configures LocalAI and Ollama as primary backends. Legacy llama.cpp CGO workers are available but disabled by default (`FLUXIBRI_BACKEND=localai`).

**Why default is better**: The DRY framework intelligently detects what changed and only rebuilds necessary components. The `--force-build --prebuild-all` flag is for troubleshooting only (rebuild from scratch when cache is corrupted).

### Option 2: Interactive TUI Setup
```bash
# Pre-flight validation and interactive deployment
./fluxibri up --preflight

# GUI alternative for interactive setup workflows
./fluxibri up
# Tip: use --quick for a headless Quick Up
# ./fluxibri up --quick
```

### Option 3: Manual Dev Environment
```bash
# Advanced development environment with full control
./fluxibri dev-up

# Graceful environment teardown
./fluxibri dev-down
```

### Option 4: Multinode Deployment
```bash
# High-availability deployment with load balancing and service discovery
docker compose -f docker-compose.yml -f deploy/compose/docker-compose.multinode.yml up -d

# Monitor service registry and health
curl http://localhost:8404/stats  # HAProxy stats
./scripts/test_multinode_basic.sh  # Comprehensive multinode test
```

**Multinode Features:**
- **Load Balancing**: HAProxy distributes requests across multiple orchestrator instances
- **Service Discovery**: Redis-backed registry with automatic worker registration
- **Health Monitoring**: All services expose `/health` and `/ready` endpoints
- **High Availability**: 2 orchestrators + 2 API servers with automatic failover
- **Scalability**: Add worker nodes dynamically with automatic registration

## Environment Configuration Layout

Fluxibri now ships with eight modular `.env.*` fragments that keep the configuration DRY and predictable. The tracked `.env` file sources these fragments, and you should do the same inside `.env.local` or any custom overlays.

| Fragment | Responsibility | Example variables |
| --- | --- | --- |
| `.env.system` | Host defaults, build concurrency, cache paths | `MODEL_CACHE`, `MAKE_JOBS`, `TAG` |
| `.env.redis` | Redis topology, queue names | `REDIS_URL`, `JOB_QUEUE_*`, `NODE_REGISTRY_BACKEND` |
| `.env.grpc` | TLS certificates and gRPC endpoints | `GRPC_CERT_FILE`, `ORCHESTRATOR_ADDR`, `GRPC_CA_FILE` |
| `.env.warp` | Retrieval + Warp-Core tuning | `CTX_*`, `WARP_PQ_*`, `WARP_REFINE_ENABLED` |
| `.env.workers` | Worker tier routing & timeouts | `JOB_TIMEOUT_*`, `WORKER_HEALTH_PORT_*` |
| `.env.timeouts` | Event-based timeout rails | `INACTIVITY_TIMEOUT_*`, `ABSOLUTE_TIMEOUT_*` |
| `.env.energy` | Energy-aware scheduling settings | `ENERGY_MODE`, `ENG_ECO_THRESH`, `POWER_BUDGET` |
| `.env.models` | Model cache and latent assets | `LLAMA31_MODEL_PATH`, `LATENT_MODEL_PATH`, `EMBEDDING_MODEL_NAME` |

**Recommended `.env.local` skeleton**

```bash
source .env.system
source .env.grpc
source .env.redis
source .env.workers
source .env.timeouts
source .env.models

HF_TOKEN=hf_your_token_here
HUGGINGFACE_TOKEN=${HF_TOKEN}
MODEL_CACHE=/srv/fluxibri/models
FLUXIBRI_BACKEND=localai
```

- Place the `source` lines at the top of your file; shell tooling loads them, while Docker Compose expands the variables automatically via `env_file`.
- Keep `.env` under version control and confined to shared defaults. Secrets belong in `.env.local` or other gitignored overlays.
- When you need to override a setting, do it **after** the sourcing block so your value wins.

## Operation Examples

### Query Interface
```bash
# Interactive query with context retrieval
./fluxibri ask "What is the role of energy-aware scheduling?"

# Direct LLM request with streaming
./fluxibri prompt "Generate a summary of fluxibri architecture"

# Voice transcription
./fluxibri voice transcribe audio.wav --lang en
```

### Management Commands
```bash
# Health diagnostics
./fluxibri self-check

# Environment validation
./fluxibri check

# TLS configuration check
./fluxibri tls doctor --check

# Energy policy management
./fluxibri energy mode --mode eco
```

### OpenAI-Compatible API
```bash
# Chat completions API (compatible with OpenAI clients)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "fluxibri", "messages": [{"role": "user", "content": "Hello"}]}'
```

## Licensing

**Core:** Apache 2.0 (OSS) - **Advanced modules:** AGPL-3.0-or-later (commercial)

Full details: `docs/business/strategy/Licensing_Overview.md`

---

Note: Use the TUI to manage the stack; avoid manual `docker compose` commands. Start with [setup workflows](docs/how-to/deploy/) and browse the [operational docs](docs/how-to/). If you do invoke Docker Compose directly, the repository's `.env` sets `COMPOSE_FILE=deploy/compose/docker-compose.yml` so plain `docker compose ...` commands target the correct stack.

## Developer Onboarding

New to the project? Follow this quick start guide to get up and running:

### ✅ First-run checklist

Follow these three quick steps immediately after cloning to avoid common failures (missing env keys, tokens, etc.):

- Review the tracked `.env` file to understand the sourced fragments; do **not** overwrite it.
- Bootstrap a local override: `cp .env.local.example .env.local`, then add your secrets (HF token) and machine-specific paths beneath the sourcing block.
- Run the canonical quickstart build: `./scripts/quickstart.sh --force-build --prebuild-all`

Note on separation of responsibilities:

- `./scripts/quickstart.sh` is the canonical installer: implements DRY build framework, installs OS dependencies, downloads models, builds Docker images, and configures HTTP backends (LocalAI/Ollama).
- `./fluxibri up --quick` is intentionally lightweight: only starts the pre-built Docker stack. If preflight checks fail, run quickstart first.

**Backend Configuration**: Quickstart defaults to HTTP-first architecture (`FLUXIBRI_BACKEND=localai`). Legacy CGO workers available via `FLUXIBRI_BACKEND=llama.cpp` in `.env.local`.

**Build System**: Uses DRY framework with intelligent change detection. Only rebuilds what's necessary, dramatically reducing build times for HTTP-only deployments.

### 🚀 Quick Setup (5 minutes)

```bash
# 1. Clone and enter the repository
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# 2. Set up Hugging Face token (required for model downloads)
# Get token from: https://huggingface.co/settings/tokens
echo "HF_TOKEN=hf_your_token_here" >> .env.local

# 3. Run automated setup (builds everything, downloads models)
./scripts/quickstart.sh

# 4. Start the development stack
./fluxibri up
```

### 🔧 Development Workflow

```bash
# Run tests
make test

# Build CLI
go build -o fluxibri ./cmd/fluxibri

# Format code
make fmt

# Lint code
make lint

# Pre-commit checks
make precommit
```

### 📚 Key Files for New Developers

| File | Purpose | When to read |
|------|---------|--------------|
| `AGENTS.md` | AI assistant guidelines and project rules | **First** - understand project conventions |
| `BUILD_SYSTEM_ARCHITECTURE.md` | DRY build framework and HTTP backend integration | Understanding current build system |
| `.env.example` | Configuration template with HTTP-first architecture | When setting up environment |
| `docs/technical/architecture/LocalAI_Integration_Architecture.md` | HTTP backend architecture and implementation | Understanding current system design |
| `scripts/bootstrap/quickstart.sh` | Automated setup script with DRY framework | Troubleshooting setup issues |
| `Makefile` | Build and test commands | Running development tasks |

### 🐛 Common Issues & Solutions

**"Missing model configuration" errors:**

- Ensure `.env.local` exists with `HF_TOKEN`
- Run `./scripts/quickstart.sh` to auto-configure models

**Build fails with CGO errors:**

- Check that llama.cpp libraries are built: `make llama`
- Ensure Go 1.21+ is installed

**Docker containers won't start:**

- Verify Docker is running: `docker ps`
- Check logs: `./fluxibri logs`

**Model downloads fail:**

- Verify HF_TOKEN in `.env.local`
- Check internet connection and Hugging Face access

### 🎯 Development Principles

- **Follow AGENTS.md**: All contributions must comply with documented rules
- **Test first**: Write tests before implementing features
- **Document changes**: Update CHANGELOG.md for all changes
- **Use conventional commits**: `feat:`, `fix:`, `docs:` prefixes
- **Keep it simple**: Prefer straightforward solutions over complex abstractions

## Operational Documentation Navigation

| Operational Context | Primary Guides | Key Workflows |
|---------------------|---------------|---------------|
| **Setup Engineers** | `docs/how-to/deploy/setup-workflows.md` | Deployment, provisioning, scaling |
| **Integration Engineers** | `docs/how-to/integrate/backend-selection.md` | Backend config, performance tuning |
| **Configuration Engineers** | `docs/how-to/configure/migration-processes.md` | Config validation, migrations |
| **Site Reliability** | `docs/how-to/troubleshoot/problem-diagnosis.md` | Incident response, monitoring |
