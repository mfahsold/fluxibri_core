---
title: "FLUXIBRI LOCALAI INJECTION GUIDE (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# # 🎯 Executive Summary

Fluxibri **injects its orchestration logic** into the inference pipeline
at **5 critical points**:

1.  **Backend Initialization** - Create HTTP clients (ollama, Ollama)
2.  **Virtual Worker Registration** - Register backends as
    pseudo-workers in registry
3.  **Query Complexity Analysis** - Determine which tier to start with
4.  **Cascade Routing Decision** - Choose between HTTP backend or gRPC
    worker
5.  **Confidence-Based Escalation** - Decide whether to escalate to next
    tier

**Result**: ollama/Ollama HTTP backends become discoverable nodes in
the cascade system, enabling intelligent tier-based routing.

------------------------------------------------------------------------

# # 🔌 Injection Point #1: Backend Initialization

**Location**: `pkg/orchestrator/server.go` lines 580-607

**When**: During orchestrator startup (NewServer → initBackends)

**What**: Creates HTTP clients for ollama and Ollama

``` go
// Lines 580-607: Initialize ollama and Ollama HTTP backends
if config.ollamaEnabled() {
    ollamaURL := config.ollamaURL()
    ollamaModel := config.ollamaModel()
    ollamaTimeout := config.ollamaTimeout()

    if ollamaClient, err := NewollamaClient(ollamaURL, ollamaModel, ollamaTimeout); err != nil {
        logging.Logger.Sugar().Warnf("⚠️ Failed to initialize ollama client: %v (continuing without ollama)", err)
    } else {
        s.ollamaClient = ollamaClient
        logging.Logger.Sugar().Infof("✅ ollama client initialized: url=%s, model=%s, timeout=%v",
            ollamaURL, ollamaModel, ollamaTimeout)
    }
}

if config.OllamaEnabled() {
    ollamaURL := config.OllamaURL()
    ollamaModel := config.OllamaModel()
    ollamaTimeout := config.OllamaTimeout()

    if ollamaClient, err := NewOllamaClient(ollamaURL, ollamaModel, ollamaTimeout); err != nil {
        logging.Logger.Sugar().Warnf("⚠️ Failed to initialize Ollama client: %v (continuing without Ollama)", err)
    } else {
        s.ollamaClient = ollamaClient
        logging.Logger.Sugar().Infof("✅ Ollama client initialized: url=%s, model=%s, timeout=%v",
            ollamaURL, ollamaModel, ollamaTimeout)
    }
}
```

**Key Clients Created**:

-   `s.ollamaClient` - Implements `InferenceBackend` interface
-   `s.ollamaClient` - Implements `InferenceBackend` interface

Both clients have the same interface:

``` go
type InferenceBackend interface {
    Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)
    Health(ctx context.Context) (bool, error)
}
```

------------------------------------------------------------------------

# # 🔌 Injection Point #2: Virtual Worker Registration

**Location**: `pkg/orchestrator/server.go` lines 2544-2608

**When**: After backend clients initialized (during server startup)

**What**: Registers HTTP backends as discoverable nodes in the registry

``` go
// Lines 2544-2608: Register HTTP backends as virtual workers
func (s *Server) registerHttpBackendWorkers(ctx context.Context) error {
    if s.Registry == nil {
        return fmt.Errorf("registerHttpBackendWorkers: registry is nil")
    }

    // Register ollama as "big" tier if enabled and reachable
    if s.ollamaClient != nil {
        registerCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
        if err := s.ollamaClient.Health(registerCtx); err == nil {
            nodeOpts := noderegistry.NodeOptions{
                Tier:      "big",
                Models:    []string{"gpt-3.5-turbo"},
                Backends:  []string{"ollama"},
                WarmCache: true,
            }
            // Use unique virtual MAC: 00:00:00:00:00:01
            if err := s.Registry.Register("http-ollama-big", "127.0.0.1", "00:00:00:00:00:01", nodeOpts); err != nil {
                return fmt.Errorf("registerHttpBackendWorkers: register ollama failed: %w", err)
            }
            logging.Logger.Sugar().Infof("✅ Registered ollama as virtual worker: name=http-ollama-big, tier=big")
        }
        cancel()
    }

    // Register Ollama as "small" and "micro" tiers if enabled and reachable
    if s.ollamaClient != nil {
        registerCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
        if err := s.ollamaClient.Health(registerCtx); err == nil {
            // Register small tier
            smallOpts := noderegistry.NodeOptions{
                Tier:      "small",
                Models:    []string{"qwen2.5:0.5b"},
                Backends:  []string{"ollama"},
                WarmCache: true,
            }
            // Use unique virtual MAC: 00:00:00:00:00:02
            if err := s.Registry.Register("http-ollama-small", "127.0.0.11", "00:00:00:00:00:02", smallOpts); err != nil {
                return fmt.Errorf("registerHttpBackendWorkers: register ollama small failed: %w", err)
            }
            logging.Logger.Sugar().Infof("✅ Registered Ollama as virtual worker: name=http-ollama-small, tier=small")

            // Register micro tier (same backend, different tier)
            microOpts := noderegistry.NodeOptions{
                Tier:      "micro",
                Models:    []string{"qwen2.5:0.5b"},
                Backends:  []string{"ollama"},
                WarmCache: true,
            }
            // Use unique virtual MAC: 00:00:00:00:00:03
            if err := s.Registry.Register("http-ollama-micro", "127.0.0.12", "00:00:00:00:00:03", microOpts); err != nil {
                return fmt.Errorf("registerHttpBackendWorkers: register ollama micro failed: %w", err)
            }
            logging.Logger.Sugar().Infof("✅ Registered Ollama as virtual worker: name=http-ollama-micro, tier=micro")
        }
        cancel()
    }

    return nil
}
```

**Effect**: Registry now contains:

    Registry entries:
    ├─ "http-ollama-big" (tier: big, backend: ollama, MAC: 00:00:00:00:00:01)
    ├─ "http-ollama-small" (tier: small, backend: ollama, MAC: 00:00:00:00:00:02)
    └─ "http-ollama-micro" (tier: micro, backend: ollama, MAC: 00:00:00:00:00:03)

------------------------------------------------------------------------

# # 💓 Heartbeat Monitoring

**Location**: `pkg/orchestrator/server.go` lines 2614-2665

**When**: Runs continuously in background goroutines

**What**: Keeps virtual workers alive in registry via periodic health
checks

``` go
// Lines 2614-2665: Start HTTP backend heartbeats
func (s *Server) startHttpBackendHeartbeats(ctx context.Context) {
    if s.ollamaClient != nil {
        go s.heartbeatHttpBackend(ctx, "http-ollama-big", s.ollamaClient, 30*time.Second)
    }
    if s.ollamaClient != nil {
        go s.heartbeatHttpBackend(ctx, "http-ollama-small", s.ollamaClient, 30*time.Second)
        go s.heartbeatHttpBackend(ctx, "http-ollama-micro", s.ollamaClient, 30*time.Second)
    }
}

// Periodic health checking goroutine
func (s *Server) heartbeatHttpBackend(
    ctx context.Context,
    workerName string,
    client InferenceBackend,
    interval time.Duration,
) {
    ticker := time.NewTicker(interval)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            // Every 30 seconds: health check + update registry
            healthCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
            if err := client.Health(healthCtx); err == nil {
                if s.Registry.UpdateHeartbeat(workerName) {
                    logging.Logger.Sugar().Debugf("✅ Heartbeat OK: %s", workerName)
                }
            } else {
                logging.Logger.Sugar().Warnf("❌ Heartbeat FAILED for %s: %v", workerName, err)
            }
            cancel()
        }
    }
}
```

**Effect**: Virtual workers remain discoverable for the entire server
lifetime.

------------------------------------------------------------------------

# # 🔌 Injection Point #3: Query Complexity Analysis

**Location**: `pkg/orchestrator/query_complexity.go` line 64

**When**: User submits query via `server.Ask()`

**What**: Determines starting tier based on query characteristics

``` go
// In server.Ask() -> orchestrator startup
complexity := analyzeQueryComplexity(query)
// Returns: micro (simple) | small (moderate) | big (complex)

initialWorkerTier := complexity.WorkerTier()
```

**Complexity Calculation** (pkg/orchestrator/query_complexity.go):

-   Simple questions (length \< 50, no context): **micro**
-   Moderate questions (reasoning needed): **small**
-   Complex questions (multi-step, RAG): **big**

------------------------------------------------------------------------

# # 🔌 Injection Point #4: Cascade Routing Decision ⭐

**Location**: `pkg/orchestrator/worker_cascade.go` lines 450-490

**When**: For each tier in the cascade loop

**What**: **THE KEY DECISION** - Route to HTTP backend or gRPC worker?

``` go
// Lines 450-490: Cascade routing decision loop
for currentTier := initialTier; ; currentTier = escalateTier(currentTier) {

    // Get available nodes for current tier
    availableNodes, err := s.getNodesForTier(ctx, currentTier)
    if err != nil {
        continue
    }

    for _, node := range availableNodes {

        // ⭐ KEY DECISION POINT: Is this an HTTP backend node?
        // Node names contain the backend type:
        // - "http-ollama-micro" → YES (HTTP backend)
        // - "http-ollama-big" → YES (HTTP backend)
        // - "worker-gRPC-node1" → NO (traditional gRPC)

        if isHttpBackendNode(node) {
            // ✅ YES - Execute via HTTP directly
            logging.Logger.Sugar().Infow("📡 [HTTP_BACKEND_ROUTE] Routing to HTTP backend",
                "tier", currentTier,
                "node", node,
                "backend", extractBackendFromNodeName(node),
            )

            // 🔌 INJECTION POINT #4A: Direct HTTP call
            cascadeResult, err = s.executeHttpBackendInference(
                ctx, j, node, attemptJobID)

        } else {
            // ❌ NO - Execute via gRPC queue (legacy workers)
            logging.Logger.Sugar().Infow("🔗 [GRPC_WORKER_ROUTE] Routing to gRPC worker",
                "tier", currentTier,
                "node", node,
            )

            _, err = s.enqueueJob(ctx, j, node)
        }
    }
}
```

The `isHttpBackendNode()` function:

``` go
func isHttpBackendNode(nodeName string) bool {
    return strings.Contains(nodeName, "http-ollama") ||
           strings.Contains(nodeName, "http-ollama")
}
```

------------------------------------------------------------------------

# # 🔌 Injection Point #4A: HTTP Backend Inference Execution

**Location**: `pkg/orchestrator/worker_cascade.go` line 1318

**When**: When HTTP backend node is selected

**What**: Converts Fluxibri job to HTTP request and calls backend
directly

``` go
// Lines 1318-1380: Execute HTTP backend inference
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

    } else if strings.Contains(nodeName, "ollama") {
        backendName = "ollama"
        if s.llmClient == nil {
            return nil, fmt.Errorf("executeHttpBackendInference: ollama client not initialized")
        }
        client = s.ollamaClient
    }

    // 🔌 INJECTION POINT #4B: Convert Fluxibri job to HTTP request
    req := GenerateRequest{
        Model:           j.QueryType,              // "qwen2.5:0.5b" or "gpt-3.5-turbo"
        Prompt:          j.Prompt,                 // The user's prompt
        MaxTokens:       j.MaxTokens,              // Tier-specific token limit
        Temperature:    float64(j.Temperature),
        TopP:           float64(j.TopP),
        SystemPrompt:   j.SystemPromptSuffix,     // Steering vector from latent reasoner
        // ... other parameters
    }

    logging.Logger.Sugar().Infow("🚀 [HTTP_BACKEND_EXECUTE] Calling " + backendName,
        "node", nodeName,
        "model", req.Model,
        "max_tokens", req.MaxTokens,
        "tier", extractTierFromNodeName(nodeName),
    )

    // 🔌 INJECTION POINT #4C: Direct HTTP call to backend
    resp, err := client.Generate(ctx, req)
    if err != nil {
        return nil, fmt.Errorf("executeHttpBackendInference: %s generate failed: %w", backendName, err)
    }

    // 🔌 INJECTION POINT #4D: Convert backend response to Fluxibri result
    return &CascadeResult{
        AnswerText:      resp.Text,
        Confidence:      calculateConfidence(resp),
        WorkerTier:      extractTierFromNodeName(nodeName),
        TokensGenerated: resp.TokensGenerated,
        TokensPerSecond: resp.TokensPerSecond,
    }, nil
}
```

------------------------------------------------------------------------

# # 🔌 Injection Point #5: Confidence-Based Escalation

**Location**: `pkg/orchestrator/worker_cascade.go` line 700+

**When**: After receiving response from HTTP backend

**What**: Evaluates confidence and decides whether to escalate to next
tier

``` go
// Lines 700+: Confidence evaluation and escalation decision
confidence := calculateConfidence(cascadeResult)

logging.Logger.Sugar().Infow("📊 [CONFIDENCE_SCORE]",
    "confidence", confidence,
    "tier", currentTier,
    "threshold", confidenceThreshold,
)

if confidence >= confidenceThreshold {
    // ✅ GOOD ENOUGH - Return result immediately
    logging.Logger.Sugar().Infow("✅ [CONFIDENCE_PASSED] Result accepted",
        "tier", currentTier,
        "confidence", confidence,
    )
    return cascadeResult, nil

} else if currentTier != "big" {
    // ❌ NOT CONFIDENT - Escalate to next tier
    nextTier := escalateTier(currentTier)
    logging.Logger.Sugar().Infow("📈 [ESCALATION] Confidence too low, trying next tier",
        "current_tier", currentTier,
        "next_tier", nextTier,
        "confidence", confidence,
        "threshold", confidenceThreshold,
    )
    currentTier = nextTier
    continue  // Loop continues with next tier

} else {
    // ❌ MAX TIER REACHED - Return best result
    logging.Logger.Sugar().Warnw("⚠️ [MAX_TIER_REACHED] Using best available result",
        "confidence", confidence,
    )
    return cascadeResult, nil
}
```

**Escalation Path**:

    Query received
        ↓
    Tier: micro (Ollama TinyLlama 1.1B)
      Confidence: 0.35 (too low)
        ↓
    Tier: small (Ollama TinyLlama with more tokens)
      Confidence: 0.68 (still low)
        ↓
    Tier: big (ollama Mistral 7B)
      Confidence: 0.92 (good!)
        ↓
    RETURN RESULT

------------------------------------------------------------------------

# # 📊 Complete Data Flow

    User Input: "./fluxibri ask 'what is fluxibri?'"
        ↓
    API Server (port 8100)
        ├─ Receive OpenAI-compatible request
        ├─ Convert to orchestrator Request
        └─ Call orchestrator.Ask() via gRPC
            ↓
        Orchestrator (port 9000)
            ├─ Analyze query complexity
            │   └─ Result: "micro" tier
            │
            ├─ Look up nodes for "micro"
            │   └─ Found: http-ollama-micro (from registry)
            │
            ├─ Check: isHttpBackendNode("http-ollama-micro")?
            │   └─ TRUE
            │
            ├─ Call executeHttpBackendInference()
            │   ├─ Client: s.ollamaClient
            │   ├─ Create HTTP GenerateRequest
            │   └─ HTTP POST to Ollama
            │       ↓
            │   Ollama HTTP API (port 11434)
            │   ├─ Endpoint: POST /api/generate
            │   ├─ Model: qwen2.5:0.5b
            │   ├─ Prompt: "What is Fluxibri?"
            │   └─ Response: "Fluxibri is..."
            │
            ├─ Calculate confidence: 0.92
            ├─ Check: confidence ≥ 0.4?
            │   └─ TRUE
            └─ Return CascadeResult
                └─ AnswerText, Confidence, Tier
                    ↓
        API Server
        └─ Format as OpenAI response
            └─ Send to user

------------------------------------------------------------------------

# # 🔧 Configuration Environment Variables

``` bash
# Enable/Disable backends
ollama_ENABLED=true          # Enable ollama backend
OLLAMA_ENABLED=true           # Enable Ollama backend

# ollama connection
ollama_ADDR=http://localhost:8080    # ollama API URL
ollama_MODEL=gpt-3.5-turbo           # Model for ollama
ollama_TIMEOUT=120s                  # Request timeout

# Ollama connection
OLLAMA_ADDR=http://localhost:11434    # Ollama API URL
OLLAMA_MODEL=qwen2.5:0.5b             # Model for Ollama
OLLAMA_TIMEOUT=60s                    # Request timeout

# Cascade routing
ORCHESTRATOR_CASCADE_TIMEOUT=180s      # Max cascade time
CONFIDENCE_THRESHOLD=0.4               # Min confidence to accept
```

**Cascade Flow in Code** (pkg/orchestrator/server.go line 608):

``` go
// During server startup:
if err := s.registerHttpBackendWorkers(initCtx); err != nil {
    logging.Logger.Sugar().Warnf("Failed to register HTTP backends: %v", err)
} else {
    // Start heartbeat monitoring (runs in background)
    go s.startHttpBackendHeartbeats(context.Background())
}
```

------------------------------------------------------------------------

# # ✅ Verification Checklist

**Before running cascade**:

-   [ ] ollama running: `curl http://localhost:8080/v1/models`
-   [ ] Ollama running: `curl http://localhost:11434/api/tags`
-   [ ] Both have models loaded
-   [ ] Environment variables set (see above)
-   [ ] Orchestrator logs show: `✅ ollama client initialized`
-   [ ] Orchestrator logs show: `✅ Ollama client initialized`
-   [ ] Orchestrator logs show:
    `✅ Registered ollama as virtual worker`
-   [ ] Orchestrator logs show: `✅ Registered Ollama as virtual worker`

**After sending query**:

-   [ ] Orchestrator logs show:
    `📡 [HTTP_BACKEND_ROUTE] Routing to HTTP backend`
-   [ ] Orchestrator logs show:
    `🚀 [HTTP_BACKEND_EXECUTE] Calling Ollama` or `ollama`
-   [ ] Orchestrator logs show: `📊 [CONFIDENCE_SCORE]` with score
-   [ ] Orchestrator logs show: `✅ [CONFIDENCE_PASSED]` OR
    `📈 [ESCALATION]`

------------------------------------------------------------------------

# # 🐛 Debugging Cascade Failures

# ## Scenario 1: "Cascade execution failed"

Check orchestrator logs for:

    ⚠️ Failed to initialize ollama client
    ⚠️ Failed to initialize Ollama client

**Fix**: Ensure backends are running and environment variables are
correct.

# ## Scenario 2: Nodes not registered

Check logs:

    ✅ Registered ollama as virtual worker
    ✅ Registered Ollama as virtual worker

If missing: Backends failed health check at startup.

**Fix**: Check backend connectivity and health.

# ## Scenario 3: Routing not happening

Check logs:

    📡 [HTTP_BACKEND_ROUTE] Routing to HTTP backend

If missing: May be routing to gRPC workers instead.

**Fix**: Verify node names contain "http-ollama" or "http-ollama".

# ## Scenario 4: HTTP backend call fails

Check logs:

    🚀 [HTTP_BACKEND_EXECUTE] Calling Ollama

Then errors like:

    executeHttpBackendInference: Ollama generate failed: connection refused

**Fix**: Verify backend is accessible at configured URL.

------------------------------------------------------------------------

# # 📋 Summary: Where Fluxibri Injects Orchestration

  --------------------------------------------------------------------------------------
  \#   Injection Point           File                  Lines       What Happens
  ---- ------------------------- --------------------- ----------- ---------------------
  1    Backend Init              server.go             580-607     Create HTTP clients

  2    Worker Registry           server.go             2544-2608   Register as virtual
                                                                   nodes

  2b   Heartbeat                 server.go             2614-2665   Keep alive with
                                                                   health checks

  3    Complexity                query_complexity.go   64+         Determine starting
                                                                   tier

  4    Routing Decision          worker_cascade.go     450-490     Choose HTTP or gRPC

  4a   HTTP Execution            worker_cascade.go     1318-1380   Call backend directly

  5    Escalation                worker_cascade.go     700+        Decide to escalate
  --------------------------------------------------------------------------------------

**Result**: Fluxibri successfully injects its intelligent cascade
routing into the inference pipeline. ollama/Ollama backends are treated
as first-class workers with tier-based selection, confidence scoring,
and automatic escalation. The user sees a single unified interface that
intelligently routes to the appropriate backend.
