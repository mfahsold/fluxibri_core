---
title: "CGO Worker Archivierung - Oktober 2025"
summary: Dokumentation der CGO-basierten llama.cpp Worker Archivierung und HTTP-only Architecture Migration
updated: 2025-10-21
---

# CGO Worker Archivierung - Oktober 2025

## Executive Summary

**Archivierungs-Datum**: 2025-10-21
**Grund**: LocalAI/Ollama Integration macht CGO-basierte llama.cpp Worker obsolet für Phase 1
**Status**: ARCHIVIERT (kann in Phase 2+ reaktiviert werden)

## Kontext: Warum Archivierung?

### Phase 1 Architecture (Oktober 2025)

```
┌─────────────────────────────────────────────────────────────┐
│ HTTP-Only Backend Architecture (CURRENT)                    │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  Orchestrator                                                │
│       ↓                                                      │
│  ┌────────────────────┐                                     │
│  │ Backend Router     │                                     │
│  └────────────────────┘                                     │
│       ↓                                                      │
│  ┌─────────────┬─────────────┐                             │
│  │  LocalAI    │   Ollama    │                             │
│  │  (HTTP)     │   (HTTP)    │                             │
│  └─────────────┴─────────────┘                             │
│       │              │                                       │
│  ┌────┴────────┬────┴──────┐                               │
│  │ Whisper     │ TinyLlama  │ Mistral-7B │                 │
│  │ (voice)     │ (pico/micro)│ (small/big)│                │
│  └─────────────┴────────────┴────────────┘                 │
│                                                              │
│ ✅ Benefits:                                                │
│  - No CGO build complexity                                  │
│  - Faster development iteration                             │
│  - Consistent HTTP interface                                │
│  - LocalAI handles Whisper STT                              │
│  - Ollama handles pico/micro workers                        │
│  - Container isolation (no library conflicts)               │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

### Archivierte Architecture (Pre-Oktober 2025)

```
┌─────────────────────────────────────────────────────────────┐
│ Hybrid CGO + HTTP Architecture (DEPRECATED)                 │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  Orchestrator                                                │
│       ↓                                                      │
│  ┌────────────────────┐                                     │
│  │ Worker Dispatcher  │                                     │
│  └────────────────────┘                                     │
│       ↓                                                      │
│  ┌─────────────────────────────────┐                       │
│  │ CGO Workers (llama.cpp bindings)│                       │
│  └─────────────────────────────────┘                       │
│       ↓                                                      │
│  ┌────────┬──────────┬─────────┬────────┐                  │
│  │ pico   │  micro   │  small  │  big   │                  │
│  │ (CGO)  │  (CGO)   │  (CGO)  │ (CGO)  │                  │
│  └────────┴──────────┴─────────┴────────┘                  │
│       ↓        ↓          ↓         ↓                        │
│  libllama.a (host build, CGO linkage)                      │
│                                                              │
│ ❌ Problems:                                                │
│  - Complex build pipeline (setup_llama_cpp.sh)              │
│  - CGO_LDFLAGS maintenance burden                           │
│  - Architecture-specific library issues (ARM LTO crash)     │
│  - Slow build times (5-10 minutes llama.cpp compile)        │
│  - Host library conflicts (OpenCL, Vulkan versions)         │
│  - No Whisper integration (voice worker incomplete)         │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

## Archived Components

### Code Components

- `pkg/llm_service/llama_native.go` - CGO bindings to llama.cpp (835 lines, `Llama_worker` implementation)
- `cmd/worker_pico/main.go` + tests - TinyLlama 1.1B worker (730 lines total)
- `cmd/worker_micro/main.go` + tests - Fast response worker (sub-second TTFT)
- `cmd/worker_small/main.go` + tests - Medium workload worker (Mistral 7B target)
- `cmd/worker_big/main.go` + tests - High-quality worker (Mistral 7B, higher quality)
- `cmd/worker_voice/main.go` - Whisper STT integration stub
- `cmd/llama_flags/main.go` - CGO_LDFLAGS generator (detects available llama libraries)
- `cmd/check_llama_env/main.go` - llama.cpp environment validator

### Build System Components

- `scripts/bootstrap/setup_llama_cpp.sh` - llama.cpp CMake build script (300+ lines)
  - Handles cross-compilation (amd64, arm64)
  - GPU backend detection (Vulkan, OpenCL, CUDA)
  - LTO configuration (disabled on ARM due to crash bug)

### Docker Components

- **Build Infrastructure** (2025-10-21 DRY Refactor):
  - `infra/docker/llama_build/Dockerfile` - llama.cpp compilation Docker stage (3-5 min per build)
  - `infra/docker/worker-base.dockerfile` - Shared worker image base with CGO bindings
  - `infra/docker/go/worker_small.Dockerfile` - Small worker image
  - `infra/docker/go/worker_big.Dockerfile` - Big worker image
- **Build Orchestration**:
  - `docker-bake.hcl` targets: `llama-build`, `worker_small`, `worker_micro`, `worker_big`
  - **Impact**: Removed from "default" group → saves 9-15 minutes per build (zero llama.cpp compilation)

### Docker Compose Services

- `deploy/compose/docker-compose.yml`:
  - `worker_micro` service - TinyLlama 1.1B (fast responses)
  - `worker_small` service - Mistral 7B small (balanced quality)
  - `worker_big` service - Mistral 7B big (high quality)
  - **Status**: Commented out (2025-10-21), services won't start
## Restoration Strategy

**IF** you need to re-enable CGO workers (e.g., for ultra-low-latency offline mode):

### Phase 1: Restore Code

```bash
# 1. Restore archived code to original locations
git mv scripts/archive/deprecated_2025_10_21/cgo_workers/pkg/llm_service/llama_native.go pkg/llm_service/
git mv scripts/archive/deprecated_2025_10_21/cgo_workers/cmd/worker_* cmd/
git mv scripts/archive/deprecated_2025_10_21/cgo_workers/scripts/bootstrap/setup_llama_cpp.sh scripts/bootstrap/

# 2. Restore build tools
git mv scripts/archive/deprecated_2025_10_21/cgo_workers/cmd/llama_flags cmd/
git mv scripts/archive/deprecated_2025_10_21/cgo_workers/cmd/check_llama_env cmd/

# 3. Restore Docker infrastructure (2025-10-21 DRY refactor)
git mv scripts/archive/deprecated_2025_10_21/cgo_workers/infra/docker/llama_build infra/docker/
git mv scripts/archive/deprecated_2025_10_21/cgo_workers/infra/docker/worker-base.dockerfile infra/docker/
git mv scripts/archive/deprecated_2025_10_21/cgo_workers/infra/docker/go/worker_*.Dockerfile infra/docker/go/
```

### Phase 2: Update Build Configuration

```bash
# 1. Set backend to llama.cpp (triggers CGO builds)
echo "FLUXIBRI_BACKEND=llama.cpp" >> .env.local

# 2. Restore docker-bake.hcl targets
# Edit docker-bake.hcl, uncomment in "default" group:
#   "llama-build",
#   "worker_small",
#   "worker_micro",
#   "worker_big",

# 3. Build llama.cpp libraries
./scripts/bootstrap/setup_llama_cpp.sh

# 4. Source environment
source local_env/llama_env.sh
```

### Phase 3: Update Docker Compose

```bash
# Uncomment worker services in deploy/compose/docker-compose.yml:
#   worker_micro:
#     <<: *fluxibri-service
#     image: "${REGISTRY}/fluxibri-worker_micro:${TAG}"
#   worker_small: ...
#   worker_big: ...

# Rebuild worker images
./scripts/quickstart.sh --prebuild-all --force-build
```

### Phase 4: Test

```bash
# 1. Start stack
./fluxibri up

# 2. Test worker connectivity
./fluxibri ask "hello world"  # Should route to worker_micro (TinyLlama via CGO)
```

## DRY Refactor Timeline (October 2025)

### Initial Archival (2025-10-21, commit a22a1054)
- **Archived**: CGO worker code, build scripts, helper tools
- **Build System**: quickstart.sh auto-skips llama.cpp when `FLUXIBRI_BACKEND!=llama.cpp`
- **Docker Compose**: Services commented out
- **Impact**: Host builds DRY (no redundant llama.cpp compile)

### Docker Image DRY Refactor (2025-10-21, current commit)
- **Archived**: Dockerfiles and docker-bake.hcl targets
- **Build Infrastructure**: llama_build/, worker-base.dockerfile, worker_*.Dockerfile
- **Impact**: Complete DRY - ZERO llama.cpp compilation in HTTP-only mode
- **Build Time Savings**: 9-15 minutes per iteration (3 worker images × 3-5 min each)

### Complete DRY Achievement
- **Before**: llama.cpp compiled 4 times (host + 3 Docker images) = 20-25 min
- **After**: llama.cpp compiled 0 times in HTTP-only mode = 0 min
- **Restoration**: Single `FLUXIBRI_BACKEND=llama.cpp` flag triggers all builds

## Maintenance Guidelines

- **Keep Until**: 2026-Q1 (Phase 2 multi-backend strategy evaluation)
- **Review Trigger**: Phase 2+ ultra-low-latency requirements
- **Deletion Criteria**: If HTTP backends meet all latency SLAs through Phase 3
- **Documentation**: Keep this file as architectural reference even after deletion

