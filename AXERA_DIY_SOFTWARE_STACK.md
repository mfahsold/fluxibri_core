---
title: "Axera NPU - DIY Software Stack Implementation"
summary: "Build custom software using open-source Axera SDKs and existing drivers"
updated: 2025-10-27
---

## EXCELLENT NEWS: You Have Everything You Need! 🎉

**Current Situation:**
- ✅ You HAVE Axera hardware (AX650/AX620)
- ✅ You HAVE open-source Axera engine API (`ax_engine_api.h`)
- ✅ You HAVE working examples (`ax-samples`)
- ✅ You HAVE runtime libraries in SDK
- ✅ You DON'T need proprietary compiler

**Key Insight:** The Axera hardware can run models directly IF they're in the right format. You can:
1. **Bypass the compiler entirely** by using llama.cpp on hardware with custom NPU bridge
2. **Write custom C++ code** that uses the public Axera engine API
3. **Leverage existing llama.cpp infrastructure** you already have working

---

## Architecture: What Actually Happens on Axera Hardware

```
User Query → Fluxibri Orchestrator → Axera Backend Bridge
                                            ↓
                        ┌───────────────────┼──────────────────┐
                        ↓                   ↓                  ↓
                    llama.cpp          NPU Inference      CPU Fallback
                  (GGUF models)        (via ax_engine)    (backup)
                        ↓                   ↓                  ↓
                   libllama.so      libnpu_bridge.so    libc/libm
                        ↓                   ↓                  ↓
                    ┌─────────────────────────────────────┐
                    │   Axera Hardware (AX650/AX620)      │
                    │  ┌──────────────────────────────┐   │
                    │  │  NPU Accelerator             │   │
                    │  │  (VNPU/BNPU)                 │   │
                    │  └──────────────────────────────┘   │
                    │  ┌──────────────────────────────┐   │
                    │  │  ARM CPU cores               │   │
                    │  └──────────────────────────────┘   │
                    └─────────────────────────────────────┘
```

---

## Available Resources (Already in Your Environment)

### 1. **Axera Engine API** ✅
- **Location**: `/home/codeai/ax-llm/build/msp_3.6.2/out/include/ax_engine_api.h`
- **Key Functions**:
  ```c
  AX_ENGINE_Init()           // Initialize NPU
  AX_ENGINE_CreateHandle()   // Load model
  AX_ENGINE_RunSync()        // Run inference
  AX_ENGINE_Deinit()         // Cleanup
  ```
- **Status**: Fully documented, public API

### 2. **Axera Runtime Libraries** ✅
- **Location**: `/home/codeai/ax-llm/build/msp_3.6.2/out/lib/`
- **Key Libraries**:
  - `libax_engine.so` - NPU engine
  - `libax_sys.so` - System utilities
  - `libax_interpreter.so` - Model interpreter
- **Status**: Pre-built, ready to use

### 3. **Working Examples** ✅
- **Location**: `/home/codeai/ax-samples/examples/`
- **Examples**: 40+ computer vision models with complete inference code
- **Pattern**: Same `AX_ENGINE_*` API calls we can adapt for LLM

### 4. **ax-llm Reference Implementation** ✅
- **Location**: `/home/codeai/ax-llm/src/runner/`
- **Key Files**:
  - `ax_model_runner_ax650.hpp` - Model runner (we can adapt)
  - `LLM.hpp` - LLM inference logic
- **Status**: Open-source, we can fork and extend

---

## Three Implementation Strategies

### STRATEGY 1: Wrap GGUF in NPU Native Container (FASTEST)

**Concept**: Create a `.axmodel-compatible` wrapper that:
1. Takes GGUF weights (Mistral-7B)
2. Wraps them with Axera NPU headers
3. Makes them loadable by `AX_ENGINE_CreateHandle()`

**Pros:**
- ✅ Reuses existing Mistral weights
- ✅ Works on real hardware
- ✅ Avoids proprietary compiler
- ✅ Can be done in 1-2 weeks

**Cons:**
- ❌ Uncertain if Axera engine can run GGUF directly
- ❌ May need reverse-engineering .axmodel format

**Implementation Sketch**:
```cpp
// Pseudo-code for GGUF wrapper
class GGUFToAxeraAdapter {
    std::vector<uint8_t> gguf_weights;
    
    std::vector<uint8_t> CreateAxModelWrapper() {
        // 1. Read GGUF file
        // 2. Extract weights and metadata
        // 3. Wrap in Axera container format
        // 4. Add NPU instruction hints
        // 5. Return as .axmodel-compatible binary
        
        return axmodel_bytes;
    }
};
```

**Risk**: You'll need to discover `.axmodel` binary format through reverse-engineering

---

### STRATEGY 2: Direct Axera Engine Integration with llama.cpp (RECOMMENDED)

**Concept**: Create C++ bridge between llama.cpp and Axera engine:

```cpp
// axera_llm_bridge.hpp
class AxeraLLMBridge {
public:
    // Initialize NPU
    bool InitNPU();
    
    // Load GGUF model and optimize for NPU
    bool LoadModel(const std::string& gguf_path);
    
    // Run inference on NPU when beneficial, fall back to CPU
    LLMOutput Inference(const LLMInput& input);
    
private:
    AX_ENGINE_HANDLE npu_handle;
    llama_context* cpu_fallback;
};
```

**Execution Strategy**:
1. Parse GGUF and identify layers suitable for NPU
2. For each layer: decide CPU vs NPU execution
3. Use NPU for matrix multiplications (heavy compute)
4. Use CPU for control flow, embeddings, sampling
5. Orchestrate data flow between CPU and NPU

**Pros:**
- ✅ Leverages existing llama.cpp infrastructure
- ✅ Clear separation: CPU logic + NPU acceleration
- ✅ Hybrid execution = best performance
- ✅ Fallback to 100% CPU always works
- ✅ Proven architecture pattern (TensorFlow does this)

**Cons:**
- ⚠️ More complex development
- ⚠️ Requires understanding both llama.cpp internals and Axera engine
- ⚠️ Estimated 2-4 weeks development

**Timeline**: 2-4 weeks

---

### STRATEGY 3: Run Existing ONNX Compiler + .axmodel on Hardware

**Concept**: Use community-discovered or self-built ONNX → .axmodel converter

**If you find Docker image or compiler**:
```bash
# Convert GGUF → ONNX
python3 scripts/export_embedding_onnx.py \
  --model mistral-7b.gguf \
  --output mistral-7b.onnx

# Compile ONNX → .axmodel (if compiler available)
docker run axera/compiler:latest \
  axc_compile mistral-7b.onnx -o mistral-7b.axmodel

# Deploy on hardware
scp mistral-7b.axmodel root@axera-device:/models/
./main_api --model mistral-7b.axmodel
```

**Pros:**
- ✅ Simplest if compiler found
- ✅ Uses official Axera toolchain
- ✅ Best performance on hardware

**Cons:**
- ❌ Proprietary compiler not available yet
- ❌ Waiting game for compiler access

**Timeline**: 3-7 days (to get compiler) + 1 day setup

---

## IMMEDIATE ACTION: Start with Strategy 2 (Hybrid CPU+NPU)

### Phase 1: Proof of Concept (Week 1)

**Step 1.1: Study Axera Engine API**
```bash
cd /home/codeai/ax-llm/build/msp_3.6.2/out/include

# Read core APIs
cat ax_engine_api.h | grep -A 5 "AX_ENGINE_Init\|AX_ENGINE_CreateHandle\|AX_ENGINE_RunSync"

# Understand types
cat ax_engine_type.h | head -200
```

**Step 1.2: Analyze ax-samples Vision Examples**
```bash
cd /home/codeai/ax-samples/examples/ax650

# Study one simple example (classification)
head -200 ax_classification_steps.cc

# Extract the inference pattern:
# 1. Load model binary
# 2. AX_ENGINE_CreateHandle(model_data)
# 3. Setup input/output buffers
# 4. AX_ENGINE_RunSync()
# 5. Read results
```

**Step 1.3: Map llama.cpp Architecture**
```bash
# Understand llama.cpp structure
head -100 /home/codeai/fluxibri_core/cmd/axera_hybrid_server.py

# Key insight: llama.cpp already has abstraction for:
# - Model loading
# - Inference loops
# - Token generation
# - Context management
```

**Step 1.4: Create Bridge Stub**
```cpp
// cmd/axera_npu_bridge/main.cpp
#include "ax_engine_api.h"

class AxeraNPUBridge {
public:
    bool Init() {
        // 1. Initialize Axera NPU
        AX_ENGINE_NPU_ATTR_T npu_attr = {0};
        return AX_ENGINE_Init(&npu_attr) == 0;
    }
    
    bool LoadModel(const char* model_path) {
        // 2. Load model from file
        // 3. Create Axera engine handle
        return true;  // TODO
    }
    
    void Inference() {
        // 4. Run inference on NPU
        // For now: pass-through to CPU llama.cpp
    }
};

int main() {
    AxeraNPUBridge bridge;
    bridge.Init();
    bridge.LoadModel("mistral-7b.gguf");
    return 0;
}
```

**Step 1.5: Test Compilation**
```bash
cd /home/codeai/fluxibri_core
mkdir -p cmd/axera_npu_bridge

cat > cmd/axera_npu_bridge/CMakeLists.txt << 'EOF'
add_executable(axera_npu_bridge main.cpp)
target_include_directories(axera_npu_bridge PRIVATE
    /home/codeai/ax-llm/build/msp_3.6.2/out/include
)
target_link_directories(axera_npu_bridge PRIVATE
    /home/codeai/ax-llm/build/msp_3.6.2/out/lib
)
target_link_libraries(axera_npu_bridge ax_engine ax_sys pthread)
EOF

cmake --build . --target axera_npu_bridge
```

### Phase 2: Layer Extraction (Week 2)

**Goal**: Extract GGUF layers and identify NPU-suitable operations

**Step 2.1: GGUF Parser**
- Create parser that extracts layer weights from GGUF
- Identify layer types (attention, MLP, embeddings)
- Measure layer sizes

**Step 2.2: NPU Compatibility Check**
- Which GGUF operations map to Axera NPU instructions?
- Which layers would benefit from acceleration?
- Estimate speedup vs CPU baseline

**Step 2.3: Data Flow Design**
- Design CPU ↔ NPU data movement
- Optimize for memory bandwidth
- Minimize context switches

### Phase 3: Integration (Weeks 3-4)

**Step 3.1**: Integrate with axera_hybrid_server.py
- Add NPU backend option
- Fall back to CPU if NPU fails
- Measure performance improvement

**Step 3.2**: Create Fluxibri Adapter
- Connect to orchestrator
- Handle query routing
- Collect metrics

**Step 3.3**: Benchmarking
- Compare CPU-only vs CPU+NPU hybrid
- Measure throughput, latency, power
- Document findings

---

## What You'll Need (All Available)

| Component | Location | Status |
|-----------|----------|--------|
| Axera Engine API | `/home/codeai/ax-llm/build/msp_3.6.2/out/include/` | ✅ Ready |
| Runtime libs | `/home/codeai/ax-llm/build/msp_3.6.2/out/lib/` | ✅ Ready |
| Examples | `/home/codeai/ax-samples/examples/` | ✅ Ready |
| Compiler (ARM) | `/home/codeai/ax-llm/build/gcc-arm-*/` | ✅ Ready |
| llama.cpp source | `/home/codeai/fluxibri_core/` | ✅ Ready |
| GGUF models | `~/fluxibri_models/mistral-7b.gguf` | ✅ Ready |

---

## Recommended Path Forward

### OPTION A: Start with Vision Example Understanding
**Time**: 4 hours
```bash
# 1. Read one complete vision inference example
cat /home/codeai/ax-samples/examples/ax650/ax_classification_steps.cc

# 2. Understand the pattern
# 3. Create equivalent for LLM (matrix multiplication focus)

# 4. Test on real hardware when available
```

### OPTION B: Immediate Hybrid Bridge Development
**Time**: 1-2 weeks
```bash
# 1. Create stub C++ wrapper
# 2. Link against Axera engine
# 3. Test basic NPU operations
# 4. Gradually integrate llama.cpp

# Result: Working hybrid CPU+NPU inference
```

### OPTION C: Wait for Docker/Compiler, Use Official Path
**Time**: 3-7 days (waiting) + 1 day setup
```bash
# If you find pre-built .axmodel or compiler:
# 1. Compile Mistral-7B to .axmodel
# 2. Deploy main_api on hardware
# 3. Done
```

---

## My Recommendation

**START WITH OPTION B + OPTION A**:

1. **This week**: Understand vision examples + create NPU bridge stub
2. **Next week**: Get to real hardware and test actual NPU communication
3. **Week 3**: Integrate with llama.cpp incrementally
4. **Parallel**: Keep trying to find compiler (Option C) as backup

**Why**: You'll learn the real constraints and opportunities quickly with actual hardware access. Software-only development is too speculative.

---

## First Task: What Should I Build?

Choose one:

**🟢 A**: Create detailed step-by-step guide to adapt ax-samples classification example to LLM pattern
- Includes code walkthrough
- Explains every Axera API call
- Ready to copy-paste for development

**🔵 B**: Create CMake-based C++ project skeleton
- Axera engine integration structure
- Build system ready
- Placeholder for llama.cpp bridging

**🟡 C**: Create comprehensive research doc on .axmodel format
- Reverse-engineering strategy
- Tools and techniques
- Potential solutions

**What'll it be?**

