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

## Archivierte Komponenten

### 1. CGO Inference Backend

**Pfad**: `pkg/llm_service/llama_native.go` (835 lines)
**Build Tag**: `//go:build cgo && llama`
**Abhängigkeiten**:
- `third_party/llama.cpp` (submodule)
- `libllama.a`, `libggml.a`, `libggml-cpu.a`, `libggml-base.a`
- Optional: `libggml-vulkan.a`, `libggml-opencl.a` (GPU)

**Funktionalität**:
- Direct CGO bindings zu llama.cpp C API
- Low-latency in-process inference
- KV cache management
- Latent steering vector injection
- Fine-grained sampling control

**Archivierungs-Grund**:
- LocalAI bietet gleiche Funktionalität via HTTP
- Keine niedrige Latenz nötig für Phase 1 (Demo-System)
- Build-Komplexität überwiegt Vorteile

### 2. CGO Worker Binaries

**Worker Implementations**:
```
cmd/worker_pico/main.go    - CGO-based pico worker (obsolet: Ollama)
cmd/worker_micro/main.go   - CGO-based micro worker (obsolet: Ollama)
cmd/worker_small/main.go   - CGO-based small worker (obsolet: Ollama/LocalAI)
cmd/worker_big/main.go     - CGO-based big worker (obsolet: LocalAI)
cmd/worker_voice/main.go   - Voice worker stub (obsolet: LocalAI Whisper)
```

**Shared Code**:
```
pkg/workerutil/workerutil.go       - Worker utility functions
pkg/simpleworker/simpleworker.go   - Base worker implementation
pkg/voiceworker/worker.go          - Voice worker (incomplete)
```

**Archivierungs-Grund**:
- Ollama übernimmt pico/micro Rolle (TinyLlama 1.1B)
- LocalAI übernimmt small/big Rolle (Mistral 7B)
- LocalAI übernimmt voice Rolle (Whisper Large v3)

### 3. Build Scripts und Tools

**Scripts**:
```
scripts/bootstrap/setup_llama_cpp.sh  - llama.cpp CMake build (300+ lines)
scripts/setup_llama_cpp.sh            - llama.cpp setup wrapper
cmd/llama_flags/main.go               - CGO_LDFLAGS generator
cmd/check_llama_env/main.go           - llama.cpp library validator
```

**Quickstart Integration**:
```bash
# IN: scripts/quickstart/build.sh (lines 310-357)
# Detects llama.cpp libraries, runs setup_llama_cpp.sh if missing
qs_validate_llama_artifacts() {
  libdir="third_party/llama.cpp/build/$arch"
  # ... library checks, auto-rebuild logic
}
```

**Archivierungs-Grund**:
- LocalAI/Ollama Container haben llama.cpp bereits integriert
- Keine Host-Builds mehr nötig (HTTP-only architecture)
- Build-Zeit-Einsparung: 5-10 Minuten pro Rebuild

### 4. Docker Build Artifacts

**Dockerfiles**:
```
deploy/compose/dockerfiles/worker_micro.Dockerfile  - CGO worker image (llama bindings)
deploy/compose/dockerfiles/worker_small.Dockerfile  - CGO worker image (llama bindings)
deploy/compose/dockerfiles/worker_big.Dockerfile    - CGO worker image (llama bindings)
```

**Build Pattern (ARCHIVIERT)**:
```dockerfile
# Example: worker_micro.Dockerfile
FROM golang:1.23-bookworm AS builder

# Copy llama.cpp libraries from host
COPY third_party/llama.cpp/build/x86_64 /src/build

# Generate pkgconfig (dynamic library detection)
COPY scripts/generate_llama_pkgconfig.sh /tmp/
RUN LLAMA_LIBDIR=/src/build \
    LLAMA_PKGCONFIG_OUTPUT=/usr/lib/pkgconfig/llama.pc \
    bash /tmp/generate_llama_pkgconfig.sh

# Build Go binary with CGO
ENV PKG_CONFIG_PATH=/usr/lib/pkgconfig
RUN go build -tags llama -trimpath -ldflags "-s -w" \
    -o /usr/local/bin/worker ./cmd/worker_micro
```

**docker-compose.yml Services (ARCHIVIERT)**:
```yaml
# CGO workers (DEPRECATED - replaced by LocalAI/Ollama)
worker_micro:
  image: "${REGISTRY}/fluxibri-worker_micro:${TAG}"
  volumes:
    - ${MODEL_CACHE}:/models:ro
    - ../../certs:/app/certs:ro
  devices:
    - /dev/dri:/dev/dri  # GPU access (Vulkan/OpenCL)
  environment:
    GRPC_CERT_FILE: "/app/certs/worker.crt"
    # ... CGO worker config
```

**Archivierungs-Grund**:
- LocalAI/Ollama Services ersetzen worker_micro/small/big
- Keine CGO-spezifischen Environment-Variablen mehr nötig
- Keine GPU device mounting in Quickstart (LocalAI managed)

## Wiedereingliederungs-Strategie (Phase 2+)

### Wann CGO Workers wieder aktivieren?

**Kritische Use Cases** (rechtfertigen CGO Worker):
1. **Ultra-niedrige Latenz** (<50ms TTFT): Echtzeit-Dialog, Voice Assistant
2. **Fine-grained Control**: Custom sampling, aktivierungs-steering, KV cache tricks
3. **Air-Gap Deployments**: Kein Container-Overhead, direkte Binary-Execution
4. **Edge Devices**: Memory-constrained (LocalAI + Ollama = 2× RAM vs 1× CGO)

**Nicht ausreichende Gründe**:
- Latenz-Verbesserung <30% (HTTP overhead akzeptabel)
- "Wir haben das schon so gemacht" (Architectural drift)
- "CGO ist schneller" (benchmark first!)

### Reaktivierungs-Schritte

**1. Code Recovery** (aus diesem Archiv):
```bash
# Restore llama_native.go
cp scripts/archive/deprecated_2025_10_21/cgo_workers/pkg/llm_service/llama_native.go \
   pkg/llm_service/llama_native.go

# Restore worker binaries
cp -r scripts/archive/deprecated_2025_10_21/cgo_workers/cmd/worker_* cmd/

# Restore build scripts
cp scripts/archive/deprecated_2025_10_21/cgo_workers/scripts/bootstrap/setup_llama_cpp.sh \
   scripts/bootstrap/setup_llama_cpp.sh
```

**2. Update Build System**:
```bash
# Update quickstart/build.sh (uncomment CGO sections)
# Re-enable: qs_validate_llama_artifacts()
# Re-enable: llama.cpp build stamps

# Update Makefiles
# Re-enable: build-workers-cgo target
```

**3. Docker Compose Re-Integration**:
```yaml
# Add to docker-compose.yml
services:
  worker_micro_cgo:  # Prefix mit "_cgo" für Co-Existence mit HTTP workers
    image: "${REGISTRY}/fluxibri-worker_micro_cgo:${TAG}"
    profiles: ["cgo", "low-latency"]  # Optional profile for CGO workers
    # ... CGO-specific config
```

**4. Backend Registry Update**:
```yaml
# deploy/config/backends.yaml
backends:
  - id: worker_micro_cgo
    name: "Pico Worker (CGO - Low Latency)"
    type: cgo               # NEW: distinguish from HTTP
    protocol: internal      # Direct function call (not gRPC)
    model: tinyllama-1.1b
    hardware:
      cpu_cores: 2
      memory_gb: 2
    performance:
      ttft_ms: 50          # Ultra-low latency
      tokens_per_sec: 45
      energy_cost_mw: 800
    constraints:
      air_gap: true
      structured_output: true  # CGO supports grammar sampling
```

**5. Test Plan**:
```bash
# Verify CGO build
./scripts/quickstart.sh --prebuild-all --force-build
go test -tags llama ./pkg/llm_service -run TestLlamaNative -v

# Benchmark CGO vs HTTP
go test -tags llama,benchmark ./tests/backend_benchmark_test.go -bench=.

# Verify Co-Existence (CGO + HTTP workers)
docker compose --profile cgo up -d
./fluxibri ask --backend worker_micro_cgo "test"
./fluxibri ask --backend ollama "test"
```

### Dokumentations-Updates bei Reaktivierung

**Dateien zu aktualisieren**:
1. `docs/Product_Requirements_Document.md`: CGO Workers wieder als ACTIVE markieren
2. `AGENTS.md`: CGO build instructions reaktivieren
3. `.github/copilot-instructions.md`: Backend architecture auf "Hybrid (CGO + HTTP)" setzen
4. `docs/technical/architecture/Multi_Backend_Strategy.md`: CGO backend integration pattern
5. `CHANGELOG.md`: Entry für CGO Worker Reaktivierung

## Technische Details für Wartung

### CGO Build Requirements (für Archiv-Kontext)

**System Dependencies**:
```bash
# Debian/Ubuntu
apt-get install -y cmake g++ libgomp1 libstdc++-12-dev

# Arch Linux
pacman -S cmake gcc openmp

# macOS
brew install cmake llvm libomp
```

**llama.cpp Submodule**:
```bash
# Update to latest stable
cd third_party/llama.cpp
git fetch --tags
git checkout $(git tag --sort=-v:refname | grep -E '^b[0-9]+' | head -1)
cd ../..
git add third_party/llama.cpp
```

**Build Script Invocation**:
```bash
# Manual build (for testing)
bash scripts/bootstrap/setup_llama_cpp.sh \
  --arch x86_64 \
  --enable-openmp \
  --enable-vulkan \
  --jobs $(nproc)

# Expected output
# libllama.a -> third_party/llama.cpp/build/x86_64/libllama.a
# libggml*.a -> third_party/llama.cpp/build/x86_64/libggml*.a
```

### Known Issues (CGO Workers)

**1. ARM LTO Crash** (fixed by disabling LTO):
```bash
# Symptom: "llama_batch_free" undefined reference
# Workaround: LLAMA_LTO=0 in .env.local
# Status: Upstream issue (llama.cpp b6700)
```

**2. OpenMP Linking Errors**:
```bash
# Symptom: "undefined reference to GOMP_*"
# Fix: Auto-added in pkg/config/env.go (CGO_LDFLAGS += "-lgomp -fopenmp")
```

**3. C++ Standard Library Missing**:
```bash
# Symptom: "undefined reference to operator new"
# Fix: Auto-added in pkg/config/env.go (CGO_LDFLAGS += "-lstdc++")
```

**4. Vulkan/OpenCL GPU Corruption** (ARM64 Adreno):
```bash
# Symptom: Inference output corrupted (garbage tokens)
# Workaround: Disable GPU layers (GGML_ATTACH_OPENCL=0, GGML_USE_VULKAN=0)
# Status: Hardware-specific (Qualcomm X1-85), not reproducible on NVIDIA/AMD
```

## Migration Checklist (Archivierung)

### Phase 1: Code Archivierung (✅ TODO)

- [ ] Verschiebe `pkg/llm_service/llama_native.go` → `scripts/archive/deprecated_2025_10_21/cgo_workers/pkg/llm_service/`
- [ ] Verschiebe `cmd/worker_{pico,micro,small,big,voice}/` → `scripts/archive/.../cmd/`
- [ ] Verschiebe `scripts/bootstrap/setup_llama_cpp.sh` → `scripts/archive/.../scripts/bootstrap/`
- [ ] Verschiebe `cmd/llama_flags/`, `cmd/check_llama_env/` → `scripts/archive/.../cmd/`
- [ ] Verschiebe `deploy/compose/dockerfiles/worker_*.Dockerfile` → `scripts/archive/.../deploy/dockerfiles/`

### Phase 2: Build System Cleanup (✅ TODO)

- [ ] Entferne `qs_validate_llama_artifacts()` aus `scripts/quickstart/build.sh`
- [ ] Entferne llama.cpp build stamps (`.build_stamps/llama_*`)
- [ ] Entferne CGO_LDFLAGS auto-generation aus `pkg/config/env.go`
- [ ] Entferne `--skip-llama` flag aus quickstart (nicht mehr nötig)
- [ ] Update `Makefile`: Remove `build-workers-cgo` target

### Phase 3: Docker Compose Update (✅ TODO)

- [ ] Entferne `worker_micro`, `worker_small`, `worker_big` services
- [ ] Behalte nur `localai`, `ollama` backend services
- [ ] Update health checks (wait_for_localai_health, wait_for_ollama_health)
- [ ] Entferne GPU device mounting (`/dev/dri:/dev/dri`) aus compose

### Phase 4: Dokumentations-Update (✅ TODO)

- [ ] Update `docs/Product_Requirements_Document.md`: Mark CGO Workers as ARCHIVED
- [ ] Update `AGENTS.md`: Remove CGO build instructions, add HTTP-only architecture
- [ ] Update `.github/copilot-instructions.md`: Change backend architecture to "HTTP-only"
- [ ] Update `docs/technical/architecture/Multi_Backend_Strategy.md`: Document archival
- [ ] Add `CHANGELOG.md` entry: "Archived CGO Workers (October 2025)"

### Phase 5: Test Cleanup (✅ TODO)

- [ ] Entferne `tests/llama_env.go` (CGO library checks)
- [ ] Entferne `tests/setup_llama_deps_test.go` (setup_llama_cpp.sh tests)
- [ ] Update `tests/devstack_cmd_test.go` (remove setup_llama_cpp.sh checks)
- [ ] Entferne `pkg/llm_service/worker_test.go` (CGO-specific tests)

## Referenzen

**Relevante Dokumente**:
- `ANALYSIS_quickstart_build_dry.md` - Build redundancy analysis (October 21, 2025)
- `docs/technical/architecture/LocalAI_Integration_Architecture.md` - HTTP backend design
- `docs/Product_Requirements_Document.md` - Phase 1 requirements (LocalAI/Ollama)
- `CHANGELOG.md` - Historical CGO worker development

**Related Tickets** (falls vorhanden):
- ORC-XX: "Implement LocalAI HTTP backend adapter"
- ORC-XX: "Implement Ollama HTTP backend adapter"
- BUILD-XX: "Archive CGO workers after HTTP backend integration"

**Git Commits** (für Wiederherstellung):
- Commit BEFORE archival: `git log --oneline --before="2025-10-21" pkg/llm_service/llama_native.go | head -1`
- Last working CGO worker: `git log --oneline --before="2025-10-21" cmd/worker_micro/main.go | head -1`

## Schlussfolgerung

Die Archivierung der CGO-basierten llama.cpp Worker ist ein **vorübergehender Schritt** zur Vereinfachung der Build-Pipeline und Beschleunigung der Development-Iteration für Phase 1 (Demo-System).

**Vorteile der Archivierung**:
- ✅ Keine CGO build complexity (5-10 min build time savings)
- ✅ Consistent HTTP interface (uniform testing, monitoring)
- ✅ Container isolation (no host library conflicts)
- ✅ LocalAI/Ollama handle Whisper + TinyLlama + Mistral

**Nachteile (akzeptabel für Phase 1)**:
- ⚠️ Latenz-Overhead: HTTP vs CGO (+20-50ms TTFT)
- ⚠️ Weniger Fine-grained Control (kein direkter KV cache access)
- ⚠️ Höherer Memory-Overhead (2× separate containers vs 1× shared lib)

**Reaktivierung sinnvoll ab**:
- Phase 2+ (Production-ready, latency-critical use cases)
- Benchmarks zeigen >30% latency improvement
- Air-gap deployments erfordern no-container setup
- Edge devices mit memory constraints (<4GB RAM)

**Abschließende Empfehlung**: Keep this archive well-maintained for easy recovery. Test HTTP backends thoroughly in Phase 1. Make data-driven decision for Phase 2 based on actual latency/memory benchmarks.
