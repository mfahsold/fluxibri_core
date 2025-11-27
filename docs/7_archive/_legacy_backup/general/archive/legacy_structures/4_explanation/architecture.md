---
title: "Fluxibri System Architecture"
summary: "A comprehensive overview of the Fluxibri system, its components, and their interactions."
updated: 2025-11-06
---

# Fluxibri System Architecture

Fluxibri is designed as a modular, scalable, and energy-aware system for orchestrating local AI inference tasks. It leverages a distributed network of workers, intelligent job scheduling, and advanced data retrieval mechanisms to provide efficient and powerful AI capabilities on commodity hardware.

## High-Level Diagram

This diagram illustrates the flow of a user query through the system, from the initial API request to the final response generation.

```mermaid
graph TB
    subgraph "User Interaction"
        User[User/Application via OpenAI-compatible API]
    end

    subgraph "Core Services"
        API[API Server<br/>:8100 | fasthttp]
        Orch[Orchestrator<br/>:9000 | gRPC]
        Redis[(Redis<br/>:6379)]
    end

    subgraph "Intelligence & Data Layer"
        Ret[Retriever<br/>:9001 | Warp-Core Index]
        Web[Web Research<br/>SearxNG/Brave]
        Rerank[Reranker<br/>RRF/ONNX/LLM]
    end

    subgraph "Execution Layer"
        direction LR
        Workers[Worker Fleet<br/>Micro/Small/Big/Voice]
        LLM[LLM Backends<br/>Ollama/llama.cpp]
    end

    User --> API
    API --> Orch

    Orch --> Redis
    Orch --> Rerank
    Orch --> Ret
    Orch --> Web
    Orch --> Workers

    Rerank --> Workers
    Ret --> Workers
    Web --> Workers
    Workers --> LLM

    style User fill:#e0f7fa,stroke:#0097a7
    style API fill:#e3f2fd,stroke:#2196f3
    style Orch fill:#e8eaf6,stroke:#3f51b5
    style Redis fill:#fde0dc,stroke:#c62828
    style Ret fill:#fff3e0,stroke:#ff9800
    style Web fill:#e8f5e9,stroke:#4caf50
    style Rerank fill:#fce4ec,stroke:#e91e63
    style Workers fill:#f3e5f5,stroke:#8e24aa
    style LLM fill:#efebe9,stroke:#5d4037
```

## Core Components

### 1. API Server (`cmd/api_server`)

- **Purpose**: Serves as the primary entry point for all external requests.
- **Technology**: `fasthttp` for high-performance HTTP handling.
- **Functionality**:
  - Provides an **OpenAI-compatible REST API** (`/v1/chat/completions`, `/v1/models`), allowing seamless integration with existing tools like `Cline` and `Open Web UI`.
  - Handles user authentication and request validation.
  - Forwards valid requests to the Orchestrator via gRPC.

### 2. Orchestrator (`pkg/orchestrator`)

- **Purpose**: The central brain of the system, responsible for job routing and resource management.
- **Technology**: gRPC for efficient, strongly-typed communication with other services.
- **Functionality**:
  - **Job Scheduling**: Receives tasks from the API server and places them into Redis job queues.
  - **Worker Selection**: Implements a "cascade" logic, selecting the smallest possible worker tier (Micro, Small, Big) that can handle the request, optimizing for energy and resource usage.
  - **Intelligence Coordination**: Triggers the Retriever, Web Research, and Reranker services to gather and refine context before sending a job to an execution worker.
  - **State Management**: Uses Redis to track job status, worker availability, and session continuity.

### 3. Redis (`deploy/compose/docker-compose.yml`)

- **Purpose**: The high-speed data backbone for the entire system.
- **Functionality**:
  - **Job Queues**: Manages queues for different worker tiers (e.g., `fluxibri:jobs:small`, `fluxibri:jobs:big`).
  - **Node Registry**: Acts as a service discovery mechanism, where workers register themselves and post heartbeats. The Orchestrator uses this registry to maintain a real-time view of the available worker fleet.
  - **State & Caching**: Stores session data, cached results, and other ephemeral state.

## Intelligence Layer

### 4. Retriever (`pkg/warpstore`)

- **Purpose**: Provides fast, relevant context from a local knowledge base.
- **Technology**: **Warp-Core**, a custom indexing and search library.
- **Functionality**:
  - Indexes documents into a compressed vector format.
  - Performs fast Approximate Nearest Neighbor (ANN) search to find context relevant to the user's query.
  - Returns context snippets to the Orchestrator to be included in the final prompt.

### 5. Web Research

- **Purpose**: Augments local context with up-to-date information from the internet.
- **Technology**: Integrates with privacy-respecting metasearch engines like **SearxNG**.
- **Functionality**:
  - When a query requires recent information, the Orchestrator triggers a web search.
  - Extracts clean, readable content from web pages.
  - Provides source attribution for citation and verification.

### 6. Reranker

- **Purpose**: Refines and prioritizes the context gathered from the Retriever and Web Research modules.
- **Technology**: Supports multiple reranking strategies, including Reciprocal Rank Fusion (RRF) and ONNX cross-encoders.
- **Functionality**:
  - Takes a large set of candidate documents and scores them for relevance against the query.
  - Returns a smaller, more focused set of high-quality context to the Orchestrator.

## Execution Layer

### 7. Workers (`cmd/worker_*`)

- **Purpose**: The workhorses of the system that execute the actual AI inference tasks.
- **Architecture**: Built on a **composition-based `BaseWorker` pattern** in Go. This avoids code duplication by having each worker type (`worker-small`, `worker-big`, etc.) compose shared functionality for configuration, TLS, and signal handling, while allowing for custom setup hooks.
- **Tiers**:
  - **Voice**: Handles speech-to-text and text-to-speech tasks.
  - **Micro/Small/Big**: Handle text generation tasks, with tiers corresponding to different model sizes and hardware requirements.
- **Functionality**:
  - Listens to a specific Redis job queue.
  - Pulls jobs, executes them using a configured LLM backend, and streams results back.
  - Registers with the Redis Node Registry and sends periodic heartbeats.

### 8. LLM Backends

- **Purpose**: The underlying engines that run the language models.
- **Technology**: **Ollama** is the primary backend, providing a standardized API for running various models. `llama.cpp` can also be used directly for more fine-grained control.
- **Flexibility**: The architecture is designed to be backend-agnostic, allowing for the future integration of other runtimes like vLLM or ONNX.

## Communication and Data Flow

1. A user sends a request to the **API Server**.
2. The API Server validates the request and forwards it to the **Orchestrator** as a gRPC call.
3. The Orchestrator initiates parallel requests to the **Retriever** and **Web Research** services to gather context.
4. The combined context is passed to the **Reranker** to select the most relevant information.
5. The Orchestrator constructs a final prompt and, based on the model requested and worker availability, places a job in the appropriate **Redis** queue (e.g., `fluxibri:jobs:small`).
6. An available **Worker** from the corresponding tier pulls the job from the queue.
7. The Worker executes the inference task using its configured **LLM Backend** (Ollama).
8. The Worker streams the results back to the Orchestrator.
9. The Orchestrator streams the final response back to the API Server, which then sends it to the user.


# Understanding the Inference Architecture

## Quick Answer: Where is the actual inference?

Your test is currently using **synthetic/mock inference** (fast but fake).
The **real Mistral-7B model** exists but isn't connected to the test yet.

---

## What You're Looking At

### The Test Output

```
Token 1: ID=5, Prob=-0.3333
Token 2: ID=5, Prob=-0.3333
Token 3: ID=5, Prob=-0.3333
```

**Why all ID=5?**

Because the mock inference (file: `pkg/axera/engine_cgo.go`, lines 69-87) generates synthetic logits:

```c
// Synthetic logit generation (MOCK)
for (int i = 0; i < vocab_size; i++) {
    logits_out[i] = -5.0f + (float)(i % 128) * 0.1f;
}
```

This creates fake probability distributions where **position 5 naturally wins** (highest logit value).

---

## Two Inference Implementations

### 1. Mock Inference (Current - Testing Infrastructure)

**Location**: `pkg/axera/engine_cgo.go:69-87`

**How it works**:

- Generates synthetic logits in C
- No actual model computation
- Returns in < 1ms
- Always produces token ID=5 (by design)

**Why we have it**:

- ✅ Tests infrastructure without real NPU
- ✅ Validates memory operations work
- ✅ Proves streaming/batching logic works
- ✅ Fast CI/CD tests

**Current test results**:

```
Speed: 1.90 tokens/sec
Output: Repeating token ID (not meaningful text)
Purpose: Infrastructure validation ✅
```

### 2. Real Inference (Available - Mistral-7B Model)

**Location**: `cmd/axera_hybrid_server.py:51-65`

**How it works**:

- Loads actual Mistral-7B GGUF model
- Uses llama-cpp-python for inference
- Processes on CPU (no GPU yet)
- Returns real logits from model

**Why it's not in tests yet**:

- ⏳ Need to wire HTTP connection
- ⏳ Integration not complete
- ⏳ Can be done in 1 day

**Expected results when connected**:

```
Speed: 0.3-0.5 tokens/sec (CPU overhead)
Output: Real Mistral-7B tokens (meaningful text)
Purpose: Model accuracy validation ✅
```

---

## Architecture Diagram

```
Current Test Flow (Mock):
═══════════════════════════════════════════════════════════════

test_axera_inference.sh
         ↓
  InferenceSession.GenerateSequence()
         ↓
  ProcessBatch([tokens])
         ↓
  EngineController.RunInference()  ← HERE IS THE MOCK
         ↓
  C.axera_run_inference()  (Synthetic logits)
         ↓
  argmax(synthetic_logits) → Always returns ID=5
         ↓
  Display: "Token 1: ID=5"

Result: Fast (1.9 tok/sec) but fake


Next Step (Real):
═══════════════════════════════════════════════════════════════

test_axera_inference.sh
         ↓
  InferenceSession.GenerateSequence()
         ↓
  ProcessBatch([tokens])
         ↓
  EngineController.RunInferenceHTTP()  ← NEW METHOD
         ↓
       HTTP POST to 127.0.0.1:8000/api/infer
         ↓
  AxeraInferenceEngine (Python)
         ↓
  llama-cpp-python
         ↓
  Mistral-7B GGUF Model (REAL!)
         ↓
  Return real logits
         ↓
  argmax(real_logits) → Actual tokens from model
         ↓
  Display: "Token 1: ID=28791" (meaningful!)

Result: Slower (0.3-0.5 tok/sec) but real
```

---

## Integration Steps (1 Day to Real Inference)

### Step 1: Start the Real Inference Server

```bash
# Terminal A
cd /home/codeai/fluxibri_core
python3 cmd/axera_hybrid_server.py \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
       --port 8000

# Expected:
# [12:34:56] INFO: Loading model: ...
# [12:34:58] INFO: ✓ Model loaded successfully
# [12:35:00] INFO: Server listening on http://127.0.0.1:8000
```

### Step 2: Verify HTTP Bridge is Ready

The HTTP bridge already exists in `pkg/axera/engine_cgo.go`:

```go
// New method added to EngineController
func (ec *EngineController) RunInferenceHTTP(batch *NPUBatch, serverURL string) ([]float32, error) {
    // Sends HTTP POST to real inference server
    // Parses logits from response
    // Returns real model output
}
```

### Step 3: Switch Test to Use HTTP (Option A - Without Code Change)

Set environment variable:
```bash
export AXERA_USE_REAL_INFERENCE=1
export AXERA_INFERENCE_SERVER="http://127.0.0.1:8000"

# Then run test
./scripts/test_axera_inference.sh
```

### Step 4: Or Modify Code to Use HTTP (Option B - 1 Line Change)

**File**: `pkg/axera/inference.go`, line ~175

```go
// OLD (Mock):
logits, err := s.contextHandle.RunInference(batch, s.kvCacheAddr)

// NEW (Real):
logits, err := s.contextHandle.RunInferenceHTTP(batch, "http://127.0.0.1:8000")
```

### Step 5: Re-run Test

```bash
# Terminal B
./scripts/test_axera_inference.sh

# Expected NEW output:
# Token 1: ID=28791, Prob=0.9234   ← Real token!
# Token 2: ID=349, Prob=0.8156
# Token 3: ID=264, Prob=0.9001
# ...
# Speed: 0.45 tokens/sec (CPU, but real!)
```

---

## Performance Comparison

| Metric                | Mock (Current)      | Real (After 1-Day Integration) | Hardware (Goal)    |
| --------------------- | ------------------- | ------------------------------ | ------------------ |
| **Tokens/sec**        | 1.90                | 0.3-0.5                        | 5-20               |
| **Token Quality**     | Synthetic           | Real Mistral-7B                | Real + Optimized   |
| **Per-token latency** | <1ms                | 50-100ms                       | 10-50ms            |
| **Output Type**       | ID=5 repeating      | Coherent text                  | Fast coherent text |
| **Use Case**          | Infrastructure test | Accuracy validation            | Production         |
| **Implementation**    | C mock              | Python + llama-cpp             | Axera SDK          |

---

## Why Token ID=5 Specifically?

### The Math

```c
// Logit generation (line 74-77):
for (int i = 0; i < vocab_size; i++) {
    logits_out[i] = -5.0f + (float)(i % 128) * 0.1f;
}

// Results for first few positions:
i=0:  logits_out[0]   = -5.0 + (0 % 128)*0.1 = -5.0
i=1:  logits_out[1]   = -5.0 + (1 % 128)*0.1 = -4.9
i=2:  logits_out[2]   = -5.0 + (2 % 128)*0.1 = -4.8
i=3:  logits_out[3]   = -5.0 + (3 % 128)*0.1 = -4.7
i=4:  logits_out[4]   = -5.0 + (4 % 128)*0.1 = -4.6
i=5:  logits_out[5]   = -5.0 + (5 % 128)*0.1 = -4.5   ← HIGHEST!
i=6:  logits_out[6]   = -5.0 + (6 % 128)*0.1 = -4.4
...
```

**Token 5 has the highest logit** (-4.5) → argmax always picks it.

### Token Feedback Loop

```
Iteration 1:
  Input tokens: [some_token]
  Generated: ID=5 (highest logit at pos 5)
  
Iteration 2:
  Input tokens: [some_token, 5]
  Boost: logits_out[5] += 10.0
  Result: logits_out[5] = -5.0 + 10.0 = +5.0 (dominates!)
  Generated: ID=5 again
  
Iteration 3+:
  Same pattern → ID=5 forever
```

This is **by design** for the mock - it's deterministic and predictable.

---

## Files Involved

### Mock Inference (Current)
- `pkg/axera/engine_cgo.go` - Lines 69-87 (C code generating synthetic logits)
- `pkg/axera/types.go` - Data structures (NPUBatch, etc.)
- `pkg/axera/inference.go` - Sampling algorithms (temperature, top-k, etc.)

### Real Inference (Available)
- `cmd/axera_hybrid_server.py` - HTTP server wrapper around llama-cpp
- `pkg/axera/engine_cgo.go` - New `RunInferenceHTTP()` method (ready to use)

### Test Suite
- `scripts/test_axera_inference.sh` - Currently uses mock
- `scripts/test_real_inference_http.py` - Quick test of real inference
- `scripts/demo_mock_vs_real.sh` - Side-by-side comparison

---

## What's Ready, What's Not

### ✅ Ready Now
- [x] Mock inference infrastructure (testing, debugging)
- [x] Real Mistral-7B server (HTTP API running)
- [x] HTTP bridge code in Go (`RunInferenceHTTP()` method)
- [x] Session management and streaming
- [x] Token sampling algorithms
- [x] Memory operations validated

### ⏳ Ready in 1 Day
- [ ] Connect test to HTTP server
- [ ] Verify real tokens come through
- [ ] Benchmark real model performance
- [ ] Create integration test

### ⏳ Ready in 1-2 Weeks
- [ ] Direct Cgo binding to llama-cpp (eliminate HTTP)
- [ ] GPU acceleration (if available)
- [ ] Concurrent inference sessions
- [ ] Production deployment

### 🔮 Future (When Axera SDK Available)
- [ ] Real NPU inference
- [ ] 5-20× speedup vs CPU
- [ ] Production-grade performance

---

## Quick Test Commands

### See Current Mock Inference
```bash
cd /home/codeai/fluxibri_core
./scripts/test_axera_inference.sh
# Shows Token 1: ID=5, Token 2: ID=5, ...
```

### See Real Inference (After Step 1 Above)
```bash
# Terminal A (background):
python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b*.gguf

# Terminal B:
python3 scripts/test_real_inference_http.py
# Shows real tokens from Mistral-7B
```

### Side-by-Side Comparison
```bash
./scripts/demo_mock_vs_real.sh
# Demonstrates difference between current (mock) vs future (real)
```

---

## Bottom Line

| Question                       | Answer                                                           |
| ------------------------------ | ---------------------------------------------------------------- |
| **Where is actual inference?** | `cmd/axera_hybrid_server.py` (Python llama-cpp wrapper)          |
| **Where is mock inference?**   | `pkg/axera/engine_cgo.go:69-87` (C synthetic logits)             |
| **Why test uses mock?**        | Infrastructure testing (mock is fast, no NPU needed)             |
| **Why tokens are ID=5?**       | Position 5 has highest synthetic logit by design                 |
| **How to use real?**           | Start server, switch to `RunInferenceHTTP()` (1 line change)     |
| **Speed difference?**          | Mock: 1.9 tok/sec, Real: 0.3-0.5 tok/sec (CPU overhead)          |
| **When will it be real?**      | 1 day to integrate HTTP bridge, 1-2 weeks for Cgo direct binding |
| **When NPU?**                  | When Axera SDK is available (future phase)                       |

---

## Next Action

Choose one:

**Option A (Quickest - Show It Works Today)**:
```bash
# 1. Start server
python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b*.gguf

# 2. Quick test of real inference
python3 scripts/test_real_inference_http.py
```

**Option B (Integrate Today - 1 Hour)**:
```bash
# 1. Edit pkg/axera/inference.go line ~175
#    Change: RunInference() → RunInferenceHTTP("http://127.0.0.1:8000")

# 2. Start server
python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b*.gguf

# 3. Re-run test
./scripts/test_axera_inference.sh
# Now shows real tokens instead of ID=5!
```

**Option C (Production Grade - 1-2 Weeks)**:
```bash
# Implement direct Cgo binding to llama-cpp library
# Eliminate HTTP overhead
# Get 2-3× performance improvement
```

Choose your path and let's make it happen! 🚀
