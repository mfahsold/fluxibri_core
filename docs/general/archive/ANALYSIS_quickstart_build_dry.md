# Quickstart Build Optimization - DRY Analysis

**Context**: LocalAI/Ollama handle inference internally. Do we still
need to build llama.cpp?

# # Current Architecture Reality

# ## Backend Types: HTTP vs CGO

  -----------------------------------------------------------------------
  Backend       Protocol    Inference Location     Build Requirements
  ------------- ----------- ---------------------- ----------------------
  **LocalAI**   HTTP/REST   Inside Container       ❌ No host builds
                                                   needed

  **Ollama**    HTTP/REST   Inside Container       ❌ No host builds
                                                   needed

  **llama.cpp   CGO         In-process (Workers)   ✅ **YES - llama.cpp
  (legacy)**    Bindings                           libs required**
  -----------------------------------------------------------------------

# ## Key Finding: **Workers STILL use llama.cpp CGO**

**Evidence**:

``` go
// pkg/llm_service/llama_native.go:5
//go:build cgo && llama

// Direct CGO bindings to llama.cpp
# cgo CFLAGS: -I${SRCDIR}/../../third_party/llama.cpp/include
# cgo pkg-config: llama
# include "llama.h"
```

**Impact**: Workers are compiled WITH llama.cpp CGO bindings, NOT as
HTTP clients.

------------------------------------------------------------------------

# # What ACTUALLY Gets Built (Current State)

# ## 1. llama.cpp Libraries (REQUIRED)

**Location**: `third_party/llama.cpp/build/`

**Built by**: `scripts/bootstrap/setup_llama_cpp.sh`

**Used by**: - ✅ Worker binaries (`cmd/worker_*`) - CGO linkage - ✅
CLI tools (`cmd/fluxibri`) - latent steering, warp-core embedding - ✅
Tests (`pkg/llm_service/*_test.go`) - unit/integration tests

**Artifacts**: - `libllama.a` - `libggml.a` - `libggml-cpu.a` -
`libggml-vulkan.a` (if GPU enabled) - `libggml-opencl.a` (if OpenCL
enabled)

**Size**: \~50-150 MB (depending on GPU support)

**Build Time**: 5-15 minutes (parallel make)

**Verdict**: ✅ **KEEP - Required for worker CGO bindings**

------------------------------------------------------------------------

# ## 2. ONNX Runtime (CONDITIONAL - Can Optimize)

**Location**: `third_party/onnxruntime/`

**Built by**: `scripts/bootstrap/setup_onnxruntime.sh`

**Used by**: - ⚠️ Latent reasoner (optional activation steering) - ⚠️
Reranking models (optional cross-encoder) - ❌ NOT used by
LocalAI/Ollama (they have built-in ONNX support)

**Size**: \~300 MB

**Build Time**: 10-30 minutes

**Verdict**: 🔄 **MAKE OPTIONAL** - Only build if
`LATENT_REASONER_ENABLED=1` or `RERANK_PROVIDER=onnx`

------------------------------------------------------------------------

# ## 3. Bitnet.cpp (OPTIONAL - Phase 4+)

**Location**: `third_party/bitnet.cpp/`

**Built by**: `scripts/bootstrap/setup_bitnet.sh`

**Used by**: - ❌ Future Phase 4+ feature (1-bit ternary models) - ❌
NOT in MLP scope

**Size**: \~20 MB

**Build Time**: 2-5 minutes

**Verdict**: ❌ **SKIP - Not needed for MLP**

------------------------------------------------------------------------

# ## 4. Whisper Mini (CONDITIONAL - Voice Feature)

**Location**: `local_tools/whisper/`

**Built by**: `scripts/bootstrap/setup_whisper_mini.sh`

**Used by**: - ⚠️ Voice-first kiosk (optional) - ❌ NOT in MLP scope

**Size**: \~40 MB model + 10 MB binary

**Build Time**: 3-5 minutes

**Verdict**: 🔄 **MAKE OPTIONAL** - Only if `QUICKSTART_SKIP_VOICE=0`
(already implemented!)

------------------------------------------------------------------------

# # Redundancy Analysis

# ## ❌ FALSE ASSUMPTION: "LocalAI replaces llama.cpp builds"

**Reality**: - LocalAI runs llama.cpp **inside its container** -
Fluxibri workers use llama.cpp **as CGO library** (in-process) - These
are **different use cases**, not redundant!

**Analogy**:

    LocalAI = "Restaurant with chef" (container with llama.cpp built-in)
    Workers = "Home kitchen" (host process with llama.cpp library)

We need BOTH for the multi-backend architecture.

------------------------------------------------------------------------

# # What CAN Be Optimized

# ## 1. Conditional ONNX Runtime Build

**Current**: Always built

**Proposed**: Only build if features enabled

``` bash
# In scripts/quickstart/build.sh
if [[ "${LATENT_REASONER_ENABLED:-0}" == "1" ]] || [[ "${RERANK_PROVIDER:-llama-server}" == "onnx" ]]; then
  flux_log_info "Building ONNX Runtime (required for latent reasoning/reranking)..."
  bash scripts/bootstrap/setup_onnxruntime.sh
else
  flux_log_info "Skipping ONNX Runtime build (not enabled)"
fi
```

**Savings**: 10-30 min build time, 300 MB disk space

------------------------------------------------------------------------

# ## 2. Skip Bitnet.cpp in Quickstart

**Current**: Built by default

**Proposed**: Skip until Phase 4

``` bash
# In scripts/bootstrap/quickstart.sh
# SKIP_BITNET=1 by default until Phase 4
if [[ "${QUICKSTART_BUILD_BITNET:-0}" == "1" ]]; then
  bash scripts/bootstrap/setup_bitnet.sh
fi
```

**Savings**: 2-5 min build time, 20 MB disk space

------------------------------------------------------------------------

# ## 3. Whisper Already Conditional

**Current**: ✅ Already skippable with `QUICKSTART_SKIP_VOICE=1`

**No changes needed** - this is already optimized!

------------------------------------------------------------------------

# # Proposed Quickstart Build Profiles

# ## Profile 1: Minimal (Default for MLP)

**Builds**: - ✅ llama.cpp (workers need CGO bindings) - ✅ Go binaries
(CLI, workers, orchestrator) - ✅ Docker images (LocalAI, Ollama,
Fluxibri services)

**Skips**: - ❌ ONNX Runtime (unless latent/rerank enabled) - ❌
Bitnet.cpp (Phase 4 feature) - ❌ Whisper Mini (unless voice enabled)

**Time**: \~10-15 minutes

------------------------------------------------------------------------

# ## Profile 2: Full (Developer/Research)

**Builds**: Everything (current behavior)

**Flag**: `QUICKSTART_FULL_BUILD=1`

**Time**: \~20-40 minutes

------------------------------------------------------------------------

# ## Profile 3: HTTP-Only (Pure LocalAI/Ollama)

**Theoretical** (requires worker refactor to HTTP client):

**Builds**: - ✅ Go binaries (no CGO, HTTP clients only) - ✅ Docker
images

**Skips**: - ❌ llama.cpp (workers use HTTP, not CGO) - ❌ ONNX, Bitnet,
Whisper

**Time**: \~5-8 minutes

**Status**: ⚠️ **NOT IMPLEMENTED** - requires worker architecture change

------------------------------------------------------------------------

# # Recommended Immediate Actions

# ## 1. Document Build Requirements (High Priority)

Add to `docs/technical/guides/Build_Configuration.md`:

``` markdown
# # Build Requirements by Backend

| Backend | Requires llama.cpp Build | Reason |
|---------|-------------------------|--------|
| LocalAI | ❌ No | Inference in container |
| Ollama | ❌ No | Inference in container |
| llama.cpp (workers) | ✅ **YES** | CGO bindings for in-process inference |

**Why workers still need llama.cpp**:
Workers use direct CGO bindings to llama.cpp for:
- Low-latency in-process inference
- KV cache management
- Latent steering vector injection
- Fine-grained control over sampling

LocalAI/Ollama are HTTP backends for orchestrator routing, NOT replacements for worker inference.
```

------------------------------------------------------------------------

# ## 2. Make ONNX Conditional (Medium Priority)

**File**: `scripts/quickstart/build.sh`

**Change**:

``` bash
# Before (line ~400):
bash scripts/bootstrap/setup_onnxruntime.sh

# After:
if [[ "${LATENT_REASONER_ENABLED:-0}" == "1" ]] || [[ "${RERANK_PROVIDER:-}" == "onnx" ]]; then
  bash scripts/bootstrap/setup_onnxruntime.sh
else
  flux_log_info "⏭️  Skipping ONNX Runtime (not required for current config)"
fi
```

**Impact**: Saves 10-30 min for users not using latent reasoning

------------------------------------------------------------------------

# ## 3. Skip Bitnet by Default (Low Priority)

**File**: `scripts/bootstrap/quickstart.sh`

**Change**:

``` bash
# Only build bitnet if explicitly requested
if [[ "${QUICKSTART_BUILD_BITNET:-0}" == "1" ]]; then
  bash scripts/bootstrap/setup_bitnet.sh
else
  flux_log_debug "Skipping bitnet.cpp (Phase 4 feature, not in MLP)"
fi
```

**Impact**: Saves 2-5 min for most users

------------------------------------------------------------------------

# # Long-Term DRY Optimization (Phase 2+)

# ## Refactor Workers to HTTP-Only Mode

**Goal**: Eliminate llama.cpp CGO dependency for HTTP-backend-only
deployments

**Design**:

``` go
// pkg/llm_service/service.go
func NewFromEnv(ctx context.Context) (InferenceService, error) {
    backend := viper.GetString("FLUXIBRI_BACKEND")

    switch backend {
    case "llama.cpp":
        // CGO bindings (requires llama.cpp build)
        return NewLlamaCppService(ctx)
    case "localai":
        // HTTP client (no llama.cpp needed)
        return NewLocalAIHTTPService(ctx)
    case "ollama":
        // HTTP client (no llama.cpp needed)
        return NewOllamaHTTPService(ctx)
    }
}
```

**Benefits**: - ✅ Users choosing LocalAI/Ollama can skip llama.cpp
build entirely - ✅ Faster builds (\~5-8 min vs \~15-20 min) - ✅
Smaller binaries (no CGO linkage) - ✅ Easier cross-compilation (no C++
dependencies)

**Drawbacks**: - ❌ Adds HTTP overhead vs direct CGO - ❌ Loses
fine-grained control (KV cache, steering vectors) - ❌ Requires
maintaining two worker code paths

**Timeline**: Q1-Q2 2026 (after MLP)

------------------------------------------------------------------------

# # Conclusion

# ## ✅ Current Quickstart Build is CORRECT (Not Redundant)

**Reason**: Workers use llama.cpp CGO bindings, which are **different**
from LocalAI's containerized llama.cpp.

**No major redundancy exists** - the builds serve different purposes.

# ## 🔄 Minor Optimizations Available (10-30 min savings)

1.  Make ONNX Runtime conditional (\~10-30 min)
2.  Skip Bitnet.cpp by default (\~2-5 min)
3.  Whisper already optional ✅

# ## 📚 Documentation Gap (High Priority)

Users may be confused why llama.cpp still builds when using LocalAI.

**Action**: Add clear explanation to docs distinguishing: - **Container
backends** (LocalAI/Ollama) - HTTP, no host builds - **Worker
inference** (llama.cpp CGO) - in-process, requires host llama.cpp libs

# ## 🚀 Future DRY Opportunity (Phase 2+)

Refactor workers to support HTTP-only mode for pure LocalAI/Ollama
deployments.

**Benefit**: Users can choose "fast build" (HTTP-only) vs "low latency"
(CGO).
