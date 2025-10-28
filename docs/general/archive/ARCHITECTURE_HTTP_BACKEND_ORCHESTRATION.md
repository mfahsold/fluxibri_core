# # 🎯 The Problem & Solution

**Problem**: Your error was `cascade execution failed` because the
orchestrator couldn't connect to the workers or the cascade wasn't
routing correctly to HTTP backends.

**Solution**: Fluxibri uses a **two-layer architecture**:

1.  **Orchestrator Layer** - Intelligent cascade routing (gRPC service
    at port 9000)
2.  **HTTP Backend Layer** - LocalAI/Ollama microservices (HTTP ports
    8080, 11434)

The orchestrator decides which backend to use based on query complexity
and routes directly via HTTP.

------------------------------------------------------------------------

# # 📐 Complete Architecture Diagram

    ┌─────────────────────────────────────────────────────────────────────┐
    │                          USER (CLI/API)                             │
    │                                                                       │
    │  ./fluxibri ask "what is fluxibri?"                                 │
    │  curl http://localhost:8100/v1/chat/completions                     │
    └────────────────────────────┬────────────────────────────────────────┘
                                 │
                                 ▼
    ┌─────────────────────────────────────────────────────────────────────┐
    │         API SERVER (cmd/api_server - HTTP Port 8100)               │
    │                                                                      │
    │  - Receives OpenAI-compatible requests                             │
    │  - Routes to orchestrator via gRPC                                 │
    │  - Aggregates results from cascade                                 │
    └────────────────────────────┬────────────────────────────────────────┘
                                 │
                                 ▼ gRPC Ask()
    ┌─────────────────────────────────────────────────────────────────────┐
    │      ORCHESTRATOR (cmd/orchestrator - gRPC Port 9000)              │
    │                                                                      │
    │  Phase 1: Query Analysis                                           │
    │  ├─ Retrieve context (Warp-Core index)                            │
    │  ├─ Calculate query complexity (micro/small/big)                  │
    │  ├─ Determine backend routing                                      │
    │  └─ Apply latent reasoning steering vectors                        │
    │                                                                      │
    │  Phase 2: Intelligent Cascade Routing ⭐ MAIN DECISION POINT      │
    │  ├─ Start with complexity-matched tier                            │
    │  │                                                                   │
    │  ├─ Decision: Is it an HTTP backend tier?                         │
    │  │                                                                   │
    │  │  ┌──── YES (node="http-ollama-small", "http-localai-big")      │
    │  │  │                                                               │
    │  │  ├→ executeHttpBackendInference()                              │
    │  │  │  ├─ Connect to HTTP backend (Ollama/LocalAI)               │
    │  │  │  ├─ Send GenerateRequest directly                          │
    │  │  │  ├─ Get response + confidence score                        │
    │  │  │  └─ Return CascadeResult                                   │
    │  │  │                                                               │
    │  │  └──── NO (node="micro", "small", "big" gRPC workers)         │
    │  │                                                                   │
    │  │     └→ enqueueJob() (legacy gRPC workers)                      │
    │  │        ├─ Queue job in Redis                                   │
    │  │        ├─ Wait for gRPC worker to pull job                    │
    │  │        ├─ Receive execution response                           │
    │  │        └─ Return CascadeResult                                │
    │  │                                                                   │
    │  └─ If confidence < threshold: Escalate to next tier             │
    │     ├─ micro (0.6× token limit) → small (1.0×)                  │
    │     ├─ small → big (1.5× token limit)                           │
    │     └─ Repeat until high confidence or max tier reached          │
    │                                                                      │
    │  Phase 3: Result Assembly                                         │
    │  └─ Return final answer + confidence + tier metadata             │
    └────────────────────────────┬────────────────────────────────────────┘
                                 │
            ┌────────────────────┼────────────────────┐
            ▼                    ▼                    ▼
    ┌──────────────┐      ┌──────────────┐      ┌──────────────┐
    │   OLLAMA     │      │   LOCALAI    │      │   REDIS      │
    │ (Port 11434) │      │ (Port 8080)  │      │ (Port 6379)  │
    │              │      │              │      │              │
    │ http-ollama- │      │ http-localai-│      │ Job Queue    │
    │ {micro,small}│      │ {small, big} │      │ (gRPC only)  │
    │              │      │              │      │              │
    │ Models:      │      │ Models:      │      │              │
    │ - TinyLlama  │      │ - Mistral 7B │      │              │
    │ - Qwen       │      │ - Whisper    │      │              │
    │   1.1B       │      │   (voice)    │      │              │
    └──────────────┘      └──────────────┘      └──────────────┘

------------------------------------------------------------------------

# # 🔧 Key Injection Points - Where Fluxibri Orchestrates

# ## 1. **Node Registration** (pkg/orchestrator/server.go:2620)

When orchestrator starts, it **registers HTTP backend nodes**:

``` go
// Register HTTP backends as pseudo-workers
if s.ollamaClient != nil {
    go s.heartbeatHttpBackend(ctx, "http-ollama-micro", s.ollamaClient, 30*time.Second)
    go s.heartbeatHttpBackend(ctx, "http-ollama-small", s.ollamaClient, 30*time.Second)
}

if s.localaiClient != nil {
    go s.heartbeatHttpBackend(ctx, "http-localai-small", s.localaiClient, 30*time.Second)
    go s.heartbeatHttpBackend(ctx, "http-localai-big", s.localaiClient, 30*time.Second)
}
```

**Effect**: These nodes appear in the worker registry alongside
traditional gRPC workers.

# ## 2. **Query Complexity Calculation** (pkg/orchestrator/query_complexity.go:64)

Fluxibri analyzes the query to determine which tier it needs:

``` go
// Complexity levels based on query analysis:
// - ComplexityMicro:  Simple factual questions       → http-ollama-micro (TinyLlama)
// - ComplexitySmall:  Moderate reasoning            → http-ollama-small or http-localai-small
// - ComplexityBig:    Complex multi-step reasoning  → http-localai-big (Mistral 7B)

complexity := analyzeQueryComplexity(query)
initialWorkerTier := complexity.WorkerTier()  // Returns: "micro", "small", or "big"
```

# ## 3. **Cascade Routing Decision** (pkg/orchestrator/worker_cascade.go:450-490) ⭐

**THIS IS WHERE THE MAGIC HAPPENS**

The orchestrator decides: Should this use HTTP backend or gRPC?

``` go
// Line 455: Check if this is an HTTP backend node
if isHttpBackendNode(node) {

    // ✅ YES - Execute via HTTP directly
    logging.Logger.Sugar().Infow("📡 [HTTP_BACKEND_ROUTE] Routing to HTTP backend",
        "tier", currentTier,          // "small" or "micro" or "big"
        "node", node,                 // "http-ollama-micro", "http-localai-big", etc.
        "backend", backend,           // "ollama" or "localai"
    )

    // 🔌 INJECTION POINT #1: Direct HTTP Call
    cascadeResult, err := s.executeHttpBackendInference(ctx, j, node, attemptJobID)

} else {

    // ❌ NO - Execute via gRPC queue (legacy workers)
    _, err = s.enqueueJob(ctx, j, node)
}
```

# ## 4. **HTTP Backend Inference Execution** (pkg/orchestrator/worker_cascade.go:1318)

``` go
func (s *Server) executeHttpBackendInference(
    ctx context.Context,
    j job,
    nodeName string,
    jobID string,
) (*CascadeResult, error) {

    // Determine which backend client to use
    var client InferenceBackend
    var backendName string

    if strings.Contains(nodeName, "ollama") {
        backendName = "Ollama"
        if s.ollamaClient == nil {
            return nil, fmt.Errorf("executeHttpBackendInference: Ollama client not initialized")
        }
        client = s.ollamaClient

    } else if strings.Contains(nodeName, "localai") {
        backendName = "LocalAI"
        if s.llmClient == nil {
            return nil, fmt.Errorf("executeHttpBackendInference: LocalAI client not initialized")
        }
        client = s.llmClient
    }

    // 🔌 INJECTION POINT #2: Convert Fluxibri Job to Backend Request
    req := GenerateRequest{
        Model:           j.QueryType,              // "ollama:qwen" or "localai:mistral"
        Prompt:          j.Prompt,                 // The actual prompt from user
        MaxTokens:       j.MaxTokens,              // Tier-specific token limit
        Temperature:    float64(j.Temperature),
        TopP:           float64(j.TopP),
        // ... other params
    }

    // 🔌 INJECTION POINT #3: Execute Directly on HTTP Backend
    resp, err := client.Generate(ctx, req)

    // 🔌 INJECTION POINT #4: Convert Backend Response to Fluxibri Result
    return &CascadeResult{
        AnswerText:      resp.Text,
        Confidence:      calculateConfidence(resp),  // Extract confidence from response
        WorkerTier:      extractTierFromNodeName(nodeName),
        TotalTokens:     resp.TokensGenerated,
        TokensPerSecond: resp.TokensPerSecond,
    }, nil
}
```

# ## 5. **Confidence Scoring** (pkg/orchestrator/worker_cascade.go:700+)

After getting a response, Fluxibri evaluates confidence:

``` go
// Extract confidence from response
confidence := resp.Confidence  // 0.0-1.0

// Decision logic:
if confidence >= confidenceThreshold {
    // ✅ Good enough! Return result
    return cascadeResult, nil

} else if currentTier != "big" {
    // ❌ Not confident enough, escalate to bigger tier
    currentTier = escalateTier(currentTier)  // "micro" → "small", or "small" → "big"
    continue  // Try again with larger model
}
```

------------------------------------------------------------------------

# # 🎛️ Configuration Points

# ## Environment Variables for HTTP Backend Selection

``` bash
# Enable LocalAI HTTP backend
LOCALAI_ADDR=http://localhost:8080
LOCALAI_MODEL=mistral-7b
LOCALAI_TIMEOUT=120s

# Enable Ollama HTTP backend
OLLAMA_ADDR=http://localhost:11434
OLLAMA_MODEL=qwen2.5:0.5b
OLLAMA_TIMEOUT=60s

# Backend selection strategy
FLUXIBRI_BACKEND=localai  # or "ollama" or "hybrid"

# Tier-to-backend mapping (auto-detected or explicit)
TIER_MICRO_BACKEND=ollama           # Small queries → Ollama TinyLlama
TIER_SMALL_BACKEND=ollama           # Medium queries → Ollama or LocalAI
TIER_BIG_BACKEND=localai            # Complex queries → LocalAI Mistral 7B
```

# ## How Fluxibri Selects Backend

``` go
// pkg/orchestrator/server.go:594
if backend == "ollama" || backend == "hybrid" {
    ollamaClient, err := NewOllamaClient(
        viper.GetString("OLLAMA_ADDR"),        // http://localhost:11434
        viper.GetString("OLLAMA_MODEL"),       // qwen2.5:0.5b
        viper.GetDuration("OLLAMA_TIMEOUT"),
    )
    if err == nil {
        s.ollamaClient = ollamaClient
    }
}

if backend == "localai" || backend == "hybrid" {
    localaiClient, err := NewLocalAIClient(
        viper.GetString("LOCALAI_ADDR"),       // http://localhost:8080
        viper.GetString("LOCALAI_MODEL"),      // mistral-7b
        viper.GetDuration("LOCALAI_TIMEOUT"),
    )
    if err == nil {
        s.llmClient = localaiClient
    }
}
```

------------------------------------------------------------------------

# # 🚦 Actual Flow Example: "What is Fluxibri?"

Let me trace your exact error scenario:

# ## Step 1: API Server Receives Request

    POST /v1/chat/completions
    {
      "messages": [
        {"role": "user", "content": "what is fluxibri?"}
      ],
      "model": "default"
    }

# ## Step 2: Orchestrator Analyzes Query

    Query: "what is fluxibri?"
    Character count: 19 (SHORT)
    Has retrieval trigger: None
    Question type: Definition/explanation

    ↓ ComplexityCalculation
    → Type: "definition"
    → Tokens needed: ~50-100 (simple answer)
    → Initial tier: "micro" (would normally use TinyLlama)
    → Confidence threshold: 0.4 (low bar for simple questions)

# ## Step 3: Node Selection

    Available nodes:
      ✓ http-ollama-micro (TinyLlama 1.1B)
      ✓ http-ollama-small (TinyLlama with more resources)
      ✓ http-localai-small (Mistral 7B)
      ✓ http-localai-big (Mistral 7B with more tokens)

    Selected: http-ollama-micro (matches complexity)

# ## Step 4: HTTP Backend Routing

``` go
// In worker_cascade.go:450
if isHttpBackendNode("http-ollama-micro") {  // TRUE

    cascadeResult, err := s.executeHttpBackendInference(
        ctx,
        job{
            Prompt: "What is Fluxibri?\nContext: ...",
            MaxTokens: 80,        // micro tier limit (0.6×)
            Temperature: 0.7,
        },
        "http-ollama-micro",
        "job-12345",
    )
}
```

# ## Step 5: Call to Ollama HTTP API

``` bash
curl -X POST http://localhost:11434/api/generate \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2.5:0.5b",
    "prompt": "What is Fluxibri?\nContext: ...",
    "stream": false,
    "num_predict": 80,
    "temperature": 0.7
  }'
```

# ## Step 6: Response Processing

``` json
{
  "model": "qwen2.5:0.5b",
  "created_at": "2025-10-22T12:27:50Z",
  "response": "Fluxibri is an intelligent orchestration system...",
  "done": true,
  "context": [/* tokens */],
  "total_duration": 2500000000,    // 2.5 seconds
  "load_duration": 150000000,      // 150ms (model load)
  "prompt_eval_count": 25,
  "prompt_eval_duration": 500000000,
  "eval_count": 42,
  "eval_duration": 1850000000
}
```

# ## Step 7: Confidence Calculation

``` go
confidence := 0.92  // High confidence for simple definition

if confidence >= 0.4 {  // threshold
    ✅ Return result immediately
    "Small tier on http-ollama-micro"
} else {
    ❌ Escalate to next tier
}
```

------------------------------------------------------------------------

# # 🐛 Why Your Cascade Failed

Based on your error:
`cascade execution failed: cascade execution failed`

**Likely causes**:

1.  **Ollama/LocalAI not running or not responding**

    ``` bash
# Check if services are accessible
    curl http://localhost:11434/api/tags   # Ollama
    curl http://localhost:8080/v1/models    # LocalAI
    ```

2.  **Model not loaded in backend**

    ``` bash
# For Ollama:
    ollama pull qwen2.5:0.5b

# For LocalAI - models should be in /models
    ls -la /models/
    ```

3.  **Cascade timeout exceeded (default 60s)**

    ``` bash
# Check logs for timeout
    ./fluxibri logs orchestrator | grep "timeout\|timeout_sec"
    ```

4.  **HTTP backend client not initialized**

    ``` bash
# Check if environment variables are set
    echo $OLLAMA_ADDR
    echo $LOCALAI_ADDR
    ```

------------------------------------------------------------------------

# # ✅ Fix Checklist

-   [ ] Verify Ollama running: `curl http://localhost:11434/api/tags`
-   [ ] Verify LocalAI running: `curl http://localhost:8080/v1/models`
-   [ ] Verify models loaded in each backend
-   [ ] Set environment variables for HTTP backends
-   [ ] Restart orchestrator: `./fluxibri logs orchestrator`
-   [ ] Retry request: `./fluxibri ask "what is fluxibri?"`

------------------------------------------------------------------------

# # 📊 Summary Table: Where Fluxibri Injects Its Logic

  ------------------------------------------------------------------------------------------------------------------
  Stage    Component      File                                   Function                        What Happens
  -------- -------------- -------------------------------------- ------------------------------- -------------------
  **1**    API Server     cmd/api_server/main.go                 POST /v1/chat                   Receives request,
                                                                                                 calls orchestrator

  **2**    Orchestrator   pkg/orchestrator/server.go             Ask()                           Retrieves context,
                                                                                                 analyzes complexity

  **3**    Query Analyzer pkg/orchestrator/query_complexity.go   analyzeQueryComplexity()        Determines worker
                                                                                                 tier
                                                                                                 (micro/small/big)

  **4**    Registry       pkg/orchestrator/registry.go           lookupWorker()                  Finds available
                                                                                                 node matching tier

  **5**    Cascade Router pkg/orchestrator/worker_cascade.go     executeWorkerCascade()          **Decides: HTTP or
                                                                                                 gRPC?**

  **6**    HTTP Executor  pkg/orchestrator/worker_cascade.go     executeHttpBackendInference()   **Calls HTTP
                                                                                                 backend directly**

  **7**    HTTP Client    pkg/orchestrator/inference_client.go   Generate()                      Sends request to
                                                                                                 Ollama/LocalAI

  **8**    Backend        Ollama/LocalAI                         /api/generate or                **Executes
                                                                 /v1/completions                 inference**

  **9**    Result Handler pkg/orchestrator/worker_cascade.go     processResponse()               Extracts
                                                                                                 confidence, decides
                                                                                                 if escalate

  **10**   Response       pkg/orchestrator/server.go             buildAskResponse()              Formats final
           Builder                                                                               answer for user
  ------------------------------------------------------------------------------------------------------------------

------------------------------------------------------------------------

**Your next steps**: Check if Ollama/LocalAI are actually running and if
the environment variables are set correctly. Then we can debug why the
cascade is failing specifically.
