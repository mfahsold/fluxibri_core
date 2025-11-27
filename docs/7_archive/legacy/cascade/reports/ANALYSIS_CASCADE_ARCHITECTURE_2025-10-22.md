---
title: "Cascade Architecture Analysis (2025-10-22)"
summary: Architecture review documenting the cascade execution fixes from the October 22, 2025 session.
updated: 2025-10-30
---

# Cascade Execution Architecture - Complete Analysis

# # Problem Statement

User reported error:
`cascade execution failed: rpc error: code = Internal desc = cascade execution failed`

User requirement (German): \> "Am Ende soll immer das ollama frontend
angesprochen werden. Wir solten jetzt festlegen wo Fluxibri genau in
ollama eingreift und die augabenverteilung ausführt."

Translation: \> "In the end, ollama frontend should always be called.
We should now define where exactly Fluxibri intervenes in ollama and
performs task distribution."

# # Solution: HTTP Backend Architecture Already Implemented

# ## What We Found ✅

Fluxibri **already has a complete HTTP backend integration** for ollama
and Ollama. The cascade routing system is fully implemented with 5
injection points:

# ### 1. Backend Initialization (server.go:580-607)

-   Creates `s.ollamaClient` (ollama OpenAI-compatible API)
-   Creates `s.ollamaClient` (Ollama REST API)
-   Both implement `InferenceBackend` interface

# ### 2. Virtual Worker Registration (server.go:2544-2608)

-   Registers ollama as `"http-ollama-big"` (tier: big)
-   Registers Ollama as `"http-ollama-small"` and `"http-ollama-micro"`
    (tiers: small, micro)
-   Makes backends discoverable in worker registry

# ### 3. Heartbeat Monitoring (server.go:2614-2665)

-   Runs continuous health checks every 30 seconds
-   Updates registry to keep virtual workers "alive"
-   Enables cascade routing to find them

# ### 4. Query Complexity Analysis (query_complexity.go:64+)

-   Analyzes user query to determine starting tier
-   Simple queries → micro (Ollama TinyLlama)
-   Complex queries → big (ollama Mistral 7B)

# ### 5. Cascade Routing Decision (worker_cascade.go:450-490)

-   **THE KEY DECISION**: Is node an HTTP backend?
-   If yes: `executeHttpBackendInference()` (direct HTTP call)
-   If no: `enqueueJob()` (traditional gRPC worker)

# ### 6. HTTP Backend Execution (worker_cascade.go:1318-1380)

-   Converts Fluxibri job to backend-specific request
-   Calls `client.Generate(ctx, req)` directly
-   Receives response and calculates confidence

# ### 7. Confidence-Based Escalation (worker_cascade.go:700+)

-   Evaluates response confidence score
-   If score \< threshold: escalate to next tier
-   If score ≥ threshold OR max tier: return result

------------------------------------------------------------------------

# # 🎯 Data Flow: Where Orchestration Injects

    User Query: "./fluxibri ask 'what is fluxibri?'"
        ↓ (step 1)
    API Server (port 8100) receives OpenAI-compatible request
        ↓ (gRPC Ask)
    Orchestrator (port 9000) processes request
        ├─ Step 2: Query Complexity Analysis
        │   └─ Determines: "micro" tier needed
        ├─ Step 3: Look up nodes for tier
        │   └─ Found: "http-ollama-micro" (from registry)
        ├─ Step 4: Routing Decision
        │   └─ isHttpBackendNode("http-ollama-micro") = TRUE
        ├─ Step 5: Execute HTTP Backend
        │   ├─ Client: s.ollamaClient
        │   ├─ Create GenerateRequest
        │   └─ HTTP POST /api/generate
        │       ↓
        │   Ollama HTTP API (port 11434)
        │   └─ Model: qwen2.5:0.5b
        │       └─ Response: "Fluxibri is..."
        ├─ Step 6: Calculate Confidence
        │   └─ Score: 0.92 (high)
        └─ Step 7: Escalation Check
            └─ 0.92 ≥ 0.4 threshold? YES
                └─ RETURN RESULT
                    ↓
    Response back to user: "Fluxibri is..."

------------------------------------------------------------------------

# # 📋 Node Registration Details

When orchestrator starts, it registers virtual worker nodes:

    Registry after startup:
    ├─ "http-ollama-big"
    │  ├─ Tier: "big"
    │  ├─ Backend: "ollama"
    │  ├─ Models: ["gpt-3.5-turbo"]
    │  ├─ Virtual MAC: 00:00:00:00:00:01
    │  └─ Status: Active (heartbeat every 30s)
    │
    ├─ "http-ollama-small"
    │  ├─ Tier: "small"
    │  ├─ Backend: "ollama"
    │  ├─ Models: ["qwen2.5:0.5b"]
    │  ├─ Virtual MAC: 00:00:00:00:00:02
    │  └─ Status: Active (heartbeat every 30s)
    │
    └─ "http-ollama-micro"
       ├─ Tier: "micro"
       ├─ Backend: "ollama"
       ├─ Models: ["qwen2.5:0.5b"]
       ├─ Virtual MAC: 00:00:00:00:00:03
       └─ Status: Active (heartbeat every 30s)

These nodes are **discoverable by cascade routing** because they: 1. Are
in the registry (via `s.Registry.Register()`) 2. Respond to tier lookups
(via `s.getNodesForTier()`) 3. Stay alive (via heartbeat updates) 4.
Have node names that identify them as HTTP backends

------------------------------------------------------------------------

# # 🔍 Why Cascade Failed: Possible Causes

# ## Cause 1: HTTP Backends Not Running

**Symptom**: Logs show `⚠️ Failed to initialize ollama client` or
`⚠️ Failed to initialize Ollama client`

**Fix**:

``` bash
# Start ollama
docker run -d -p 8080:8080 ollama/ollama

# Start Ollama
docker run -d -p 11434:11434 ollama/ollama
```

# ## Cause 2: Models Not Loaded

**Symptom**: HTTP backend initialized but no models available

**Fix**:

``` bash
# Ollama
ollama pull qwen2.5:0.5b

# ollama - models should be in /models
docker cp /path/to/mistral-7b ollama:/models/
```

# ## Cause 3: Environment Variables Not Set

**Symptom**: Backends not recognized at orchestrator startup

**Fix**: Set environment variables before starting orchestrator

``` bash
export ollama_ENABLED=true
export ollama_ADDR=http://localhost:8080
export ollama_MODEL=gpt-3.5-turbo

export OLLAMA_ENABLED=true
export OLLAMA_ADDR=http://localhost:11434
export OLLAMA_MODEL=qwen2.5:0.5b
```

# ## Cause 4: Node Registration Failed

**Symptom**: Logs show `✅ Registered ollama` but cascade still fails

**Possible**: Health check passed at startup but backend went down
during execution

**Fix**: Check backend health during query execution

``` bash
# During cascade execution in separate terminal
curl -v http://localhost:11434/api/tags
curl -v http://localhost:8080/v1/models
```

# ## Cause 5: Generic "Internal" Error

**Symptom**: Error doesn't specify which backend failed

**Debug**: Check orchestrator logs with verbose logging

``` bash
# If running in docker
docker logs orchestrator -f | grep -A5 -B5 "cascade"

# If running locally
RUST_LOG=debug ./cmd/orchestrator/orchestrator
```

------------------------------------------------------------------------

# # ✅ Validation Steps

# ## Step 1: Verify Backend Clients Initialized

Check logs for:

    ✅ ollama client initialized: url=http://localhost:8080, model=gpt-3.5-turbo, timeout=120s
    ✅ Ollama client initialized: url=http://localhost:11434, model=qwen2.5:0.5b, timeout=60s

If missing: Check environment variables and backend connectivity.

# ## Step 2: Verify Virtual Worker Registration

Check logs for:

    ✅ Registered ollama as virtual worker: name=http-ollama-big, tier=big
    ✅ Registered Ollama as virtual worker: name=http-ollama-small, tier=small
    ✅ Registered Ollama as virtual worker: name=http-ollama-micro, tier=micro

If missing: Check backend health checks failed at startup.

# ## Step 3: Verify Cascade Routing

Send query and check logs for:

    📡 [HTTP_BACKEND_ROUTE] Routing to HTTP backend, tier=micro, node=http-ollama-micro, backend=ollama
    🚀 [HTTP_BACKEND_EXECUTE] Calling Ollama, node=http-ollama-micro, model=qwen2.5:0.5b, max_tokens=60
    📊 [CONFIDENCE_SCORE] confidence=0.92, tier=micro, threshold=0.4
    ✅ [CONFIDENCE_PASSED] Result accepted, tier=micro, confidence=0.92

If any missing: Trace which step failed.

------------------------------------------------------------------------

# # 🎯 Architecture Summary

**Fluxibri's Orchestration Injection Points:**

  -----------------------------------------------------------------------
  Stage        Component           Injection           Result
  ------------ ------------------- ------------------- ------------------
  1            Backend Init        Create HTTP clients s.ollamaClient,
                                                       s.ollamaClient
                                                       ready

  2            Registry            Register as virtual Nodes discoverable
                                   nodes               by tier

  3            Heartbeat           Health check loop   Nodes stay "alive"
                                                       in registry

  4            Query Analysis      Determine tier      micro/small/big
                                                       selected

  5            Cascade Router      Check if HTTP       Route decision
                                   backend             made

  6            HTTP Execute        Call backend        Response received
                                   directly            

  7            Confidence          Evaluate score      Escalate or return
  -----------------------------------------------------------------------

**The Key Innovation**: HTTP backends (ollama, Ollama) are **seamlessly
integrated** into the cascade system by: 1. Creating HTTP client objects
(interfaces) 2. Registering them as pseudo-workers in the registry 3.
Keeping them alive with heartbeats 4. Making cascade routing treat them
same as gRPC workers 5. Routing queries based on tier and confidence

**Result**: User writes `./fluxibri ask "question"` and gets intelligent
routing across HTTP backends with automatic tier escalation and
confidence-based selection---all transparently integrated.

------------------------------------------------------------------------

# # 📚 Reference Documents

-   **Full Implementation Guide**:
    `docs/technical/architecture/FLUXIBRI_ollama_INJECTION_GUIDE.md`
-   **Orchestration Architecture**:
    `docs/technical/architecture/ORCHESTRATION_INJECTION_POINTS.md`
-   **HTTP Backend Code**:
    - ollama Client: `pkg/orchestrator/ollama_client.go`
    - Ollama Client: `pkg/orchestrator/inference_client.go`
    - Cascade Routing: `pkg/orchestrator/worker_cascade.go`
    - Server Integration: `pkg/orchestrator/server.go`

------------------------------------------------------------------------

# # 🚀 Next Steps

1.  **Verify backends are running** (ollama port 8080, Ollama port
    11434) 
2.  **Set environment variables** for backend URLs and models
3.  **Check orchestrator logs** for successful initialization
4.  **Send test query** via `./fluxibri ask "test"`
5.  **Monitor logs** to verify cascade routing is working
6.  **Debug specific failures** using the troubleshooting guide above

The cascade execution failure is likely due to: - Backends not running -
Models not loaded - Environment variables not set - Health check failing
at startup

Once you verify backends are healthy and environment variables are
correct, the cascade should work automatically.
