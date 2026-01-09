---
title: "# 🎯 Core Architecture"
updated: 2026-01-09
---

# # 🎯 Core Architecture

Fluxibri uses a two-layer architecture:

-   **Orchestrator Layer** - Intelligent cascade routing (gRPC port
    9000)
-   **HTTP Backend Layer** - ollama/Ollama microservices (ports 8080,
    11434)

The orchestrator intercepts queries, analyzes complexity, and routes to
the appropriate backend tier.

------------------------------------------------------------------------

# # 🔍 Key Injection Points

# ## 1. Node Registration (Injection Point #1)

**File**: `pkg/orchestrator/server.go` lines 2620-2623 **When**: During
orchestrator startup **What**: HTTP backends are registered as
pseudo-worker nodes

``` go
// Register HTTP backends as pseudo-workers
go s.heartbeatHttpBackend(ctx, "http-ollama-micro", s.ollamaClient, 30*time.Second)
go s.heartbeatHttpBackend(ctx, "http-ollama-small", s.ollamaClient, 30*time.Second)
go s.heartbeatHttpBackend(ctx, "http-ollama-small", s.ollamaClient, 30*time.Second)
go s.heartbeatHttpBackend(ctx, "http-ollama-big", s.ollamaClient, 30*time.Second)
```

Effect: HTTP backends appear in the worker registry alongside gRPC
workers.

------------------------------------------------------------------------

# ## 2. Query Complexity Analysis (Injection Point #2)

**File**: `pkg/orchestrator/query_complexity.go` line 64 **When**: User
submits query **What**: Determines which tier (micro/small/big) to start
with

``` go
complexity := analyzeQueryComplexity(query)
// Returns: micro (simple), small (moderate), big (complex)

initialTier := complexity.WorkerTier()
```

Complexity levels:

-   **Micro**: Simple factual questions (19 chars, no retrieval needed)
-   **Small**: Moderate reasoning tasks
-   **Big**: Complex multi-step reasoning

------------------------------------------------------------------------

# ## 3. Cascade Routing Decision (Injection Point #3) ⭐

**File**: `pkg/orchestrator/worker_cascade.go` lines 450-490 **When**:
For each tier attempt in cascade **What**: Decides between HTTP backend
or gRPC worker

``` go
if isHttpBackendNode(node) {
    // Direct HTTP call to Ollama/ollama
    cascadeResult, err := s.executeHttpBackendInference(
        ctx, j, node, attemptJobID)
} else {
    // Queue job for gRPC worker
    _, err = s.enqueueJob(ctx, j, node)
}
```

This is where the orchestration logic **injects** itself into the
inference pipeline.

------------------------------------------------------------------------

# ## 4. HTTP Backend Execution (Injection Point #4)

**File**: `pkg/orchestrator/worker_cascade.go` line 1318 **When**: HTTP
backend node is selected **What**: Converts Fluxibri job to HTTP request
and executes

``` go
func (s *Server) executeHttpBackendInference(
    ctx context.Context,
    j job,
    nodeName string,
    jobID string,
) (*CascadeResult, error) {

    // Determine backend: Ollama or ollama
    if strings.Contains(nodeName, "ollama") {
        client = s.ollamaClient
    } else if strings.Contains(nodeName, "ollama") {
        client = s.llmClient
    }

    // Convert job to HTTP request
    req := GenerateRequest{
        Model:       j.QueryType,
        Prompt:      j.Prompt,
        MaxTokens:   j.MaxTokens,      // Tier-specific: micro=0.6x, small=1.0x, big=1.5x
        Temperature: float64(j.Temperature),
    }

    // Execute directly on HTTP backend
    resp, err := client.Generate(ctx, req)

    // Return structured result
    return &CascadeResult{
        AnswerText:  resp.Text,
        Confidence:  calculateConfidence(resp),
        WorkerTier:  extractTierFromNodeName(nodeName),
    }, nil
}
```

------------------------------------------------------------------------

# ## 5. Confidence-Based Escalation (Injection Point #5)

**File**: `pkg/orchestrator/worker_cascade.go` line 700+ **When**: After
response received **What**: Decides whether to escalate to next tier

``` go
confidence := calculateConfidence(cascadeResult)

if confidence >= confidenceThreshold {
    // ✅ Good enough - return result
    return cascadeResult, nil
} else if currentTier != "big" {
    // ❌ Low confidence - escalate
    currentTier = escalateTier(currentTier)  // micro→small→big
    continue  // Retry with larger model
}
```

------------------------------------------------------------------------

# # 🎨 Complete Flow Diagram

    User Query
        ↓
    API Server (port 8100)
        ↓ gRPC Ask()
    Orchestrator (port 9000)
        ├─ Analyze query complexity
        ├─ Look up nodes: "http-ollama-micro", "http-ollama-small"
        │
        ├─→ Decision: isHttpBackendNode()? YES
        │
        ├─→ executeHttpBackendInference()
        │   ├─ Create GenerateRequest
        │   └─ Call s.ollamaClient.Generate(ctx, req)
        │
        ├─→ Ollama HTTP API (port 11434)
        │   └─ POST /api/generate
        │       └─ qwen2.5:0.5b inference
        │           (TinyLlama 1.1B model)
        │
        ├─→ Get response + calculate confidence
        │   ├─ If confidence ≥ threshold: return
        │   └─ Else: escalate to http-ollama-small
        │
        └─→ Return CascadeResult to API Server

            Response back to user

------------------------------------------------------------------------

# # 📊 Node Mapping Table

  Node Name            Backend   Model              Token Limit   Latency
  -------------------- --------- ------------------ ------------- -------------------
  http-ollama-micro    Ollama    qwen2.5:0.5b       60%           Fast (sub-second)
  http-ollama-small    Ollama    qwen2.5:1.5b       100%          2-3s
  http-ollama-small   ollama   mistral-7b         100%          5-8s
  http-ollama-big     ollama   mistral-7b-large   150%          10-20s

------------------------------------------------------------------------

# # 🔧 Configuration

Environment variables control backend selection:

``` bash
# Ollama backend
export OLLAMA_ADDR=http://localhost:11434
export OLLAMA_MODEL=qwen2.5:0.5b
export OLLAMA_TIMEOUT=60s

# ollama backend
export ollama_ADDR=http://localhost:8080
export ollama_MODEL=mistral-7b
export ollama_TIMEOUT=120s

# Backend strategy
export FLUXIBRI_BACKEND=hybrid  # "ollama", "ollama", or "hybrid"
```

------------------------------------------------------------------------

# # ⚙️ How Backends Are Initialized

In `pkg/orchestrator/server.go` line 594:

``` go
// Initialize Ollama backend
ollamaClient, err := NewOllamaClient(
    viper.GetString("OLLAMA_ADDR"),        // http://localhost:11434
    viper.GetString("OLLAMA_MODEL"),       // qwen2.5:0.5b
    viper.GetDuration("OLLAMA_TIMEOUT"),
)
s.ollamaClient = ollamaClient

// Initialize ollama backend
ollamaClient, err := NewollamaClient(
    viper.GetString("ollama_ADDR"),       // http://localhost:8080
    viper.GetString("ollama_MODEL"),      // mistral-7b
    viper.GetDuration("ollama_TIMEOUT"),
)
s.llmClient = ollamaClient
```

Both clients implement the `InferenceBackend` interface:

``` go
type InferenceBackend interface {
    Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)
    Health(ctx context.Context) (bool, error)
}
```

------------------------------------------------------------------------

# # 🔌 Real Flow Example: "What is Fluxibri?"

# ## Step 1: Query Arrives

    ./fluxibri ask "what is fluxibri?"

# ## Step 2: Complexity Analysis

    Query: "what is fluxibri?"
    Length: 19 characters
    Type: Definition/explanation
    Needs retrieval: No
    Reasoning steps: 0
    → Complexity: micro
    → Initial tier: http-ollama-micro

# ## Step 3: Cascade Routing Check

``` go
// In worker_cascade.go:452
if isHttpBackendNode("http-ollama-micro") {  // TRUE

    // Execute HTTP backend directly
    cascadeResult = s.executeHttpBackendInference(ctx, job, "http-ollama-micro", jobID)
}
```

# ## Step 4: HTTP Request to Ollama

    POST http://localhost:11434/api/generate
    Content-Type: application/json

    {
      "model": "qwen2.5:0.5b",
      "prompt": "What is Fluxibri?\nContext: ...",
      "stream": false,
      "num_predict": 60,
      "temperature": 0.7
    }

# ## Step 5: Ollama Processes and Responds

``` json
{
  "model": "qwen2.5:0.5b",
  "response": "Fluxibri is an intelligent orchestration system...",
  "done": true,
  "eval_count": 42,
  "eval_duration": 1850000000
}
```

# ## Step 6: Confidence Scoring

    Response length: 42 tokens
    Expected for micro: 40-70 tokens
    Confidence: 0.92 (high)
    Threshold: 0.4
    → Confidence ≥ threshold ✅
    → Return result immediately

# ## Step 7: Result Back to User

    Answer: "Fluxibri is an intelligent orchestration system..."
    Confidence: 0.92
    Tier: micro
    Source: http-ollama-micro

------------------------------------------------------------------------

# # ❌ Why Your Cascade Failed

Error: `cascade execution failed: rpc error: code = Internal`

Likely causes:

1.  **HTTP backends not running**
    - Check: `curl http://localhost:11434/api/tags`
    - Check: `curl http://localhost:8080/v1/models`
2.  **Models not loaded**
    - Ollama: `ollama pull qwen2.5:0.5b`
    - ollama: Models in `/models` directory
3.  **Environment variables not set**
    - Check: `echo $OLLAMA_ADDR`
    - Check: `echo $ollama_ADDR`
4.  **Timeout exceeded**
    - Default: 60 seconds
    - Increase: `export ORCHESTRATOR_CASCADE_TIMEOUT=120s`

------------------------------------------------------------------------

# # ✅ Validation Checklist

-   [ ] Ollama running: `curl http://localhost:11434/api/tags`
-   [ ] ollama running: `curl http://localhost:8080/v1/models`
-   [ ] Models loaded in each backend
-   [ ] Environment variables set: `OLLAMA_ADDR`, `ollama_ADDR`
-   [ ] Orchestrator started: `cmd/orchestrator`
-   [ ] API server started: `cmd/api_server`
-   [ ] Test request: `./fluxibri ask "hello"`

------------------------------------------------------------------------

# # 📋 Summary: Where Fluxibri Injects Orchestration

  Stage   Component           Injection Type
  ------- ------------------- ----------------------------------------------
  1       API Server          Receives HTTP request
  2       Orchestrator        Analyzes complexity (injects tier selection)
  3       Registry            Looks up matching node
  4       Cascade Router      **Decides: HTTP backend or gRPC?**
  5       HTTP Client         **Calls Ollama/ollama directly**
  6       Backend             Executes inference
  7       Confidence Scorer   **Decides: escalate or return?**
  8       Response Builder    Formats result for user

**Key Injection Points**: - **2**: Query complexity determines tier
(micro→small→big) - **4**: HTTP backend decision
(worker_cascade.go:452) - **5**: Direct HTTP call to backend
(worker_cascade.go:1318) - **7**: Escalation logic
(worker_cascade.go:700+)
