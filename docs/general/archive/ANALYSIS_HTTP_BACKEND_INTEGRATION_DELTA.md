# # Executive Summary

**Status**: 🟡 **70% READY** - Most infrastructure exists, critical gap
is HTTP backend → worker registry bridge

**Current State**: - ✅ OllamaClient + LocalAIClient HTTP clients
implemented - ✅ Server initialization of HTTP clients - ✅ Worker
registry with tier support (noderegistry) - ✅ Cascade routing logic
with tier selection - ⚠️ **GAP**: No virtual worker registration for
HTTP backends - ⚠️ **GAP**: No hasActiveWorkerTier check for HTTP
backends - ⚠️ **GAP**: No HTTP backend execution path in cascade

**Problem**: When `./fluxibri ask "test"` runs: 1. Query enters cascade
with complexity → tier selection (e.g., "big") 2. Cascade calls
`hasActiveWorkerTier("big")` → checks Redis registry only 3. Redis has
NO workers because HTTP backends never registered 4. Returns: "no active
workers available for tier big" 5. **Missing step**: Virtual worker
adapter to register HTTP clients in Redis

------------------------------------------------------------------------

# # Part 1: Current Implementation Inventory

# ## 1.1 HTTP Backend Clients (EXISTING ✅)

**File**: `pkg/orchestrator/inference_client.go` (256 lines)

**What exists**:

``` go
// OllamaClient struct with methods:
- NewOllamaClient(baseURL, model, timeout) → *OllamaClient
- Generate(ctx, req) → GenerateResponse + error
- Health(ctx) → error
- Close() → error

// LocalAIClient (implicit, tested in e2e_localai_test.go)
- NewLocalAIClient(url, model, timeout) → *LocalAIClient
- Similar interface to OllamaClient
```

**Status**: ✅ Production-ready, tested in e2e_localai_test.go

**Code location examples**: - Line 30: `type OllamaClient struct` with
fields: baseURL, modelName, timeout, httpClient - Line 67:
`func NewOllamaClient()` with validation and connection pooling - Line
115: `func (c *OllamaClient) Generate()` with full request/response
handling

------------------------------------------------------------------------

# ## 1.2 Server Integration (PARTIAL ⚠️)

**File**: `pkg/orchestrator/server.go` (lines 265-266, 579-600)

**What exists**:

``` go
type Server struct {
    // ... other fields ...
    localaiClient InferenceBackend  // Line 265
    ollamaClient  InferenceBackend  // Line 266
}

func NewServer() {
    // Lines 579-585: LocalAI initialization
    if config.LocalAIEnabled() {
        if localaiClient, err := NewLocalAIClient(...) {
            s.localaiClient = localaiClient
            logging.Logger.Sugar().Infof("✅ LocalAI client initialized: ...")
        }
    }

    // Lines 591-600: Ollama initialization
    if config.OllamaEnabled() {
        if ollamaClient, err := NewOllamaClient(...) {
            s.ollamaClient = ollamaClient
            logging.Logger.Sugar().Infof("✅ Ollama client initialized: ...")
        }
    }
}
```

**Status**: ✅ HTTP clients created and stored in Server struct

**Gap**: 🔴 No heartbeat monitoring, no registration as virtual workers

------------------------------------------------------------------------

# ## 1.3 Worker Registry (EXISTING ✅)

**Files**: - `pkg/noderegistry/registry_iface.go` (interface
definition) - `pkg/noderegistry/redis_registry.go` (Redis
implementation) - `pkg/noderegistry/registry.go` (in-memory fallback)

**What exists**:

``` go
// NodeEntry structure (line ~34 in registry.go)
type NodeEntry struct {
    Name          string    // Worker name
    IP            string    // IP address
    MAC           string    // MAC address
    Tier          string    // TIER: "micro", "small", "big", "pico"
    Models        []string  // Models the worker supports
    Heartbeat     time.Time // Last seen
    HardwareInfo  []byte    // Optional hardware metadata
}

// Registration flow
Registry.Register(name, ip, mac, NodeOptions{Tier: "big", Models: [...], ...})

// Lookup by tier
entries := Registry.ActiveSince(time.Minute)  // All active nodes in last minute
for entry := range entries {
    if entry.Tier == "big" { /* found */ }
}
```

**Status**: ✅ Full registry with tier support implemented

**Used by**: `hasActiveWorkerTier()` in worker_cascade.go (line 1172)

------------------------------------------------------------------------

# ## 1.4 Cascade Logic (EXISTING ✅)

**File**: `pkg/orchestrator/worker_cascade.go` (1229 lines)

**What exists** (lines 241, 408, 1172):

``` go
// Line 1172: Check if tier has active workers
func (s *Server) hasActiveWorkerTier(tier string) bool {
    if s.Registry == nil {
        return false
    }
    normalized := strings.ToLower(strings.TrimSpace(tier))
    entries := s.Registry.ActiveSince(time.Minute)
    for _, entry := range entries {
        if strings.ToLower(strings.TrimSpace(entry.Tier)) == normalized {
            return true  // ← Found at least one worker with this tier
        }
    }
    return false  // ← NO WORKERS FOUND → cascade fails here!
}

// Line 241: Escalation check
if currentTier == "big" && !s.hasActiveWorkerTier("big") {
    return finalizeWithBest("big_tier_unavailable")
}

// Line 408: Another escalation check
if nodeTier == "" && !s.hasActiveWorkerTier("big") {
    return finalizeWithBest("big_tier_unavailable")
}
```

**Status**: ✅ Cascade logic complete, but fails because HTTP backends
not in registry

**Critical flow**: 1. Query complexity → tier (e.g., "big") ✅ 2. Check
if tier active: `hasActiveWorkerTier("big")` → **FAILS** 🔴 3. Execute
on worker → skipped because no workers found

------------------------------------------------------------------------

# ## 1.5 Configuration (EXISTING ✅)

**Files**: `.env`, `.env.example`, `pkg/config/config.go`

**What exists**:

``` bash
# .env (lines 115-152)
LOCALAI_URL=http://localhost:8080
LOCALAI_MODEL=gpt-3.5-turbo
LOCALAI_TIMEOUT=30s
LOCALAI_ENABLED=true

OLLAMA_URL=http://localhost:11434
OLLAMA_MODEL=qwen2.5:0.5b
OLLAMA_TIMEOUT=30s
OLLAMA_ENABLED=true

# pkg/config/config.go (lines ~475+)
viper.SetDefault("LOCALAI_URL", "http://localhost:8080")
viper.SetDefault("OLLAMA_URL", "http://localhost:11434")
```

**Status**: ✅ Full configuration infrastructure in place

------------------------------------------------------------------------

# ## 1.6 Testing Infrastructure (EXISTING ✅)

**File**: `pkg/orchestrator/e2e_localai_test.go` (350+ lines)

**What exists**:

``` go
// Test 1: Direct LocalAI generation
func TestE2E_LocalAI_DirectGeneration(t *testing.T) { ... }

// Test 2: Direct Ollama generation
func TestE2E_Ollama_DirectGeneration(t *testing.T) { ... }

// Test 3: Backend comparison
func TestE2E_BackendComparison(t *testing.T) { ... }

// Tests validate:
- Health checks work
- Model inference works
- Latency/throughput measurements
- Both backends respond correctly
```

**Status**: ✅ E2E tests validate HTTP clients work independently

------------------------------------------------------------------------

# # Part 2: Missing Pieces (The Delta)

# ## 2.1 Virtual Worker Adapter (MISSING 🔴)

**What's needed**: Bridge between HTTP clients and worker registry

``` go
// FILE: pkg/orchestrator/http_worker_adapter.go (NEW)

type HttpBackendWorker struct {
    ID          string              // Virtual worker ID (e.g., "http-localai-big")
    Backend     string              // "localai" or "ollama"
    Tier        string              // "big", "small", "micro"
    Client      InferenceBackend    // Reference to OllamaClient or LocalAIClient
    HealthURL   string              // Health endpoint URL
    LastHealth  time.Time           // Last successful health check
    Healthy     bool                // Current health status
}

// Registration function
func (s *Server) registerHttpBackendWorkers() error {
    // Create virtual worker entries for HTTP backends
    // Register in Redis as pseudo-workers
    // Start heartbeat monitoring
}

// Heartbeat function
func (w *HttpBackendWorker) CheckHealth(ctx context.Context) bool {
    // Ping /health endpoint
    // Update LastHealth timestamp
    // Return health status
}
```

**Why it's needed**: - Cascade logic checks Redis registry via
`hasActiveWorkerTier()` - HTTP backends are services, not registered
workers - Solution: Create virtual worker entries that mimic gRPC
workers

------------------------------------------------------------------------

# ## 2.2 HTTP Backend Execution Path (MISSING 🔴)

**What's needed**: Execute queries on HTTP backends when cascade selects
them

**Current flow** (line \~370 in worker_cascade.go):

``` go
// Current: Only works for gRPC workers
j := job{ JobID, Prompt, Role: "big", ... }
_, err := s.enqueueJob(ctx, j, node)  // node is gRPC worker address
```

**Needed addition**:

``` go
// New: Detect HTTP backend and execute directly
if isHttpBackendWorker(node) {
    // Execute directly via HTTP client
    resp, err := s.executeHttpBackendInference(ctx, j, backend)
} else {
    // Existing: Send to gRPC worker
    _, err := s.enqueueJob(ctx, j, node)
}
```

**New function needed**:

``` go
// FILE: pkg/orchestrator/worker_cascade.go (EXTEND)

func (s *Server) executeHttpBackendInference(
    ctx context.Context,
    job job,
    backendName string,
) (*CascadeResult, error) {
    // Select appropriate HTTP client (localai vs ollama)
    var client InferenceBackend
    if backendName == "localai" {
        client = s.localaiClient
    } else if backendName == "ollama" {
        client = s.ollamaClient
    } else {
        return nil, fmt.Errorf("unknown HTTP backend: %s", backendName)
    }

    // Convert job to GenerateRequest
    req := GenerateRequest{
        Prompt:      job.Prompt,
        MaxTokens:   job.MaxTokens,
        Temperature: float64(job.Temperature),
    }

    // Execute inference
    startTime := time.Now()
    resp, err := client.Generate(ctx, req)
    duration := time.Since(startTime)

    // Parse response and return CascadeResult
    return &CascadeResult{
        AnswerText:      resp.Response,
        Confidence:      resp.Confidence,
        WorkerTier:      job.Role,
        TokensPerSecond: float64(resp.TokensGenerated) / duration.Seconds(),
        GenerationMS:    float64(duration.Milliseconds()),
    }, nil
}
```

------------------------------------------------------------------------

# ## 2.3 Virtual Worker Registration (MISSING 🔴)

**What's needed**: Register HTTP backends as workers in Redis

**Location**: `pkg/orchestrator/server.go` (NewServer function, after
line 600)

``` go
// NEW CODE (after HTTP client initialization)

func NewServer(...) (*Server, error) {
    // ... existing code ...

    // Lines 579-600: Initialize HTTP clients ✅

    // NEW: Register HTTP backends as virtual workers
    if err := s.registerHttpBackendWorkers(ctx); err != nil {
        logging.Logger.Sugar().Warnf("Failed to register HTTP backend workers: %v", err)
        // Don't fail startup, just continue without HTTP workers
    }

    return s, nil
}

// NEW FUNCTION
func (s *Server) registerHttpBackendWorkers(ctx context.Context) error {
    // Register LocalAI as "big" tier if enabled and healthy
    if s.localaiClient != nil {
        if err := s.localaiClient.Health(ctx); err == nil {
            nodeOpts := noderegistry.NodeOptions{
                Tier:      "big",
                Models:    []string{"gpt-3.5-turbo"},
                Backends:  []string{"localai"},
                WarmCache: true,
            }
            s.Registry.Register("http-localai-big", "127.0.0.1", "", nodeOpts)
            logging.Logger.Sugar().Infof("✅ Registered LocalAI as virtual worker tier=big")
        }
    }

    // Register Ollama as "small" + "micro" tiers if enabled and healthy
    if s.ollamaClient != nil {
        if err := s.ollamaClient.Health(ctx); err == nil {
            // Register small tier
            nodeOpts := noderegistry.NodeOptions{
                Tier:      "small",
                Models:    []string{"qwen2.5:0.5b"},
                Backends:  []string{"ollama"},
                WarmCache: true,
            }
            s.Registry.Register("http-ollama-small", "127.0.0.1", "", nodeOpts)

            // Register micro tier (same backend, different tier)
            nodeOpts.Tier = "micro"
            s.Registry.Register("http-ollama-micro", "127.0.0.1", "", nodeOpts)

            logging.Logger.Sugar().Infof("✅ Registered Ollama as virtual workers tier=small,micro")
        }
    }

    return nil
}
```

------------------------------------------------------------------------

# ## 2.4 Heartbeat Monitoring (MISSING 🔴)

**What's needed**: Periodic health checks to keep virtual workers alive
in registry

**Location**: New function in `pkg/orchestrator/server.go`

``` go
// NEW FUNCTION
func (s *Server) startHttpBackendHeartbeats(ctx context.Context) {
    // Start goroutines for health checks
    if s.localaiClient != nil {
        go s.heartbeatHttpBackend(ctx, "http-localai-big", s.localaiClient, 30*time.Second)
    }
    if s.ollamaClient != nil {
        go s.heartbeatHttpBackend(ctx, "http-ollama-small", s.ollamaClient, 30*time.Second)
        go s.heartbeatHttpBackend(ctx, "http-ollama-micro", s.ollamaClient, 30*time.Second)
    }
}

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
            // Health check
            healthCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
            if err := client.Health(healthCtx); err == nil {
                // Update heartbeat in registry
                s.Registry.UpdateHeartbeat(workerName)
                // logging.Logger.Sugar().Debugf("✅ Heartbeat OK: %s", workerName)
            } else {
                logging.Logger.Sugar().Warnf("❌ Heartbeat FAILED: %s, error: %v", workerName, err)
            }
            cancel()
        }
    }
}
```

**Call location**: `NewServer()` function

``` go
// In NewServer, after registerHttpBackendWorkers()
ctx, _ = context.WithCancel(context.Background())  // Use app context
go s.startHttpBackendHeartbeats(ctx)
```

------------------------------------------------------------------------

# ## 2.5 Cascade Routing Update (MISSING 🔴)

**What's needed**: Update `executeWorkerCascade()` to handle HTTP
backend execution

**Location**: `pkg/orchestrator/worker_cascade.go` (line \~370, after
job enqueueing)

**Current code** (lines \~370-380):

``` go
// Enqueue job
_, err := s.enqueueJob(ctx, j, node)
if err != nil {
    logging.Logger.Sugar().Errorw("cascade enqueue failed", ...)
    // ... escalation logic ...
}
```

**Needed modification**:

``` go
// Check if node is HTTP backend or gRPC worker
if isHttpBackendNode(node) {
    // Execute directly via HTTP backend
    result, err := s.executeHttpBackendInference(ctx, j)
    if err == nil {
        // Success: return result
        logging.Logger.Sugar().Infow("✅ HTTP backend inference successful",
            "tier", currentTier,
            "backend", backend,
            "latency_ms", result.GenerationMS,
        )
        return result, nil
    }
} else {
    // Execute via gRPC worker (existing code)
    _, err := s.enqueueJob(ctx, j, node)
    if err != nil {
        // ... existing error handling ...
    }
}
```

**Helper function needed**:

``` go
func isHttpBackendNode(nodeName string) bool {
    return strings.HasPrefix(nodeName, "http-localai-") ||
           strings.HasPrefix(nodeName, "http-ollama-")
}
```

------------------------------------------------------------------------

# # Part 3: Implementation Roadmap

# ## Phase 1: Virtual Worker Adapter (Critical Path)

**Files to create**: 1. ✍️ `pkg/orchestrator/http_worker_adapter.go`
(\~150 LOC) - HttpBackendWorker struct - Factory functions for
LocalAI/Ollama

**Files to modify**: 1. ✍️ `pkg/orchestrator/server.go` (\~30-40 LOC
added) - Add registerHttpBackendWorkers() call - Add
startHttpBackendHeartbeats() call - Implement both functions

**Behavior after Phase 1**:

    Query → Cascade → hasActiveWorkerTier("big") → Finds virtual LocalAI worker ✅
            ↓
            Execute on HTTP backend → Response ✅

------------------------------------------------------------------------

# ## Phase 2: Execution Path Integration

**Files to modify**: 1. ✍️ `pkg/orchestrator/worker_cascade.go` (\~50-60
LOC added) - Add isHttpBackendNode() helper - Add
executeHttpBackendInference() method - Update cascade loop to route to
HTTP backends

**Behavior after Phase 2**:

    Query → Cascade → Select HTTP backend → Direct execution → Response ✅
                                          vs gRPC worker → enqueue → Response ✅

------------------------------------------------------------------------

# ## Phase 3: Advanced Heuristics (Optional)

**Files to create**: 1. ✍️ `pkg/orchestrator/http_backend_heuristics.go`
(\~300 LOC) - Operating mode selection (Eco/Power/Performance/Turbo) -
Power budget tracking - Confidence-based escalation

**Files to modify**: 1. ✍️ `pkg/orchestrator/worker_cascade.go` (\~30
LOC) - Integrate heuristics into tier selection

------------------------------------------------------------------------

# # Part 4: Current vs. Planned Comparison Table

  ---------------------------------------------------------------------------------------
  Component          Current      Planned         LOC Change File(s)
                     Status       Enhancement                
  ------------------ ------------ --------------- ---------- ----------------------------
  HTTP Clients       ✅ Complete  No change       +0         inference_client.go
  (Ollama/LocalAI)                needed                     

  Server             ✅ Partial   Add worker      +40        server.go
  initialization                  registration               

  Worker registry    ✅ Complete  No change       +0         noderegistry/\*
                                  needed                     

  Cascade logic      ✅ Partial   Add HTTP        +60        worker_cascade.go
                                  execution path             

  Virtual worker     🔴 Missing   **Create from   +150       http_worker_adapter.go
  adapter                         scratch**                  

  Heartbeat          🔴 Missing   **Create from   +50        server.go
  monitoring                      scratch**                  

  HTTP backend       🔴 Missing   **Add to        +60        worker_cascade.go
  execution                       cascade**                  

  Operating modes    🔴 Missing   **Create from   +300       http_backend_heuristics.go
                                  scratch**                  

  **TOTAL**                                       **+660**   5 files
                                                  LOC        
  ---------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Part 5: Code Reuse Strategy (DRY)

# ## What NOT to duplicate

1.  ✅ **HTTP client initialization** → Already in server.go
    (NewLocalAIClient, NewOllamaClient)
2.  ✅ **Registry interface** → Already generic (Register, List,
    UpdateHeartbeat)
3.  ✅ **Configuration access** → Use existing Viper pattern
    (config.LocalAIURL(), etc.)
4.  ✅ **Tier mapping logic** → Reuse complexity.WorkerTier() function
5.  ✅ **Logging** → Use existing logging.Logger.Sugar() infrastructure
6.  ✅ **Error handling** → Follow EH-001 pattern (fmt.Errorf with %w)

# ## What to refactor (improve existing)

1.  ⚠️ **hasActiveWorkerTier()** → Extend to check HTTP backends
    - Current: Only checks Registry
    - Enhanced: Also check if HTTP client is available
    - Location: worker_cascade.go line 1172
2.  ⚠️ **SelectWorker()** → Update to return HTTP backend node names
    - Current: Returns gRPC worker addresses
    - Enhanced: Return "http-localai-big" or "http-ollama-small"
    - Location: worker_cascade.go

------------------------------------------------------------------------

# # Part 6: Critical Integration Points

# ## How it fits into existing flow

    User: ./fluxibri ask "test"
      ↓
    Server.Ask() [server.go]
      ↓
    executeWorkerCascade() [worker_cascade.go]
      ├─ complexity.WorkerTier() → "big" ✅ (existing)
      ├─ hasActiveWorkerTier("big") → Now checks HTTP workers! ⭐ (CHANGE)
      ├─ SelectWorker("big") → Returns "http-localai-big" ⭐ (CHANGE)
      ├─ isHttpBackendNode("http-localai-big") → true ⭐ (NEW)
      ├─ executeHttpBackendInference(ctx, job) ⭐ (NEW)
      │  ├─ s.localaiClient.Generate(ctx, req)
      │  └─ Return CascadeResult
      └─ Return response to user ✅

# ## Backward compatibility

-   ✅ gRPC workers still work (SelectWorker returns gRPC addresses)
-   ✅ If HTTP client fails, cascade escalates to next tier
-   ✅ Health check integration optional (non-blocking)

------------------------------------------------------------------------

# # Part 7: Quick Reference - What's Already Working

# ## Green lights (no changes needed)

``` go
// ✅ Configuration loading
config.LoadAll()
config.LocalAIEnabled() → bool
config.LocalAIURL() → string
config.OllamaURL() → string

// ✅ HTTP clients
NewLocalAIClient(url, model, timeout) → *LocalAIClient
NewOllamaClient(url, model, timeout) → *OllamaClient
client.Generate(ctx, req) → GenerateResponse
client.Health(ctx) → error

// ✅ Worker registry
Registry.Register(name, ip, mac, opts)
Registry.List() → []NodeEntry
Registry.UpdateHeartbeat(name) → bool
Registry.ActiveSince(duration) → []NodeEntry

// ✅ Cascade tier selection
complexity.WorkerTier() → "micro"/"small"/"big"
complexity.ConfidenceThreshold() → float64

// ✅ Error handling standard
fmt.Errorf("context: %w", err) // EH-001 pattern
```

# ## Red lights (needs changes)

``` go
// 🔴 No HTTP backend in registry
Registry.ActiveSince(time.Minute) // Doesn't find HTTP backends
hasActiveWorkerTier("big") // Fails because no workers registered

// 🔴 No HTTP execution path
executeWorkerCascade() // Only knows gRPC workers
enqueueJob() // Only for gRPC workers

// 🔴 No heartbeat for HTTP backends
// No periodic health checks
// No automatic deregistration if backend dies
```

------------------------------------------------------------------------

# # Part 8: Success Criteria

# ## Before Implementation

``` bash
$ ./fluxibri ask "what is 2+2?"
Error: cascade failed: no active workers available for tier big
Exit code: 1
```

# ## After Phase 1 Implementation

``` bash
$ ./fluxibri ask "what is 2+2?"
✅ [CASCADE_INIT] Initial tier selection: big
✅ [WORKER_SELECT] Worker node selected: http-localai-big
✅ [HTTP_INFERENCE] HTTP backend inference successful
Response: "2 + 2 = 4"
Exit code: 0
```

# ## After Phase 2 Implementation

``` bash
$ ./fluxibri ask "explain quantum computing"
✅ [CASCADE_INIT] Initial tier selection: big
✅ [WORKER_SELECT] Worker node selected: http-localai-big
✅ [HTTP_BACKEND_INFERENCE] Direct inference (latency: 2345ms)
Response: "Quantum computing uses quantum bits..."
Exit code: 0
```

------------------------------------------------------------------------

# # Part 9: Refactoring Opportunities

# ## 1. Consolidate tier mapping logic

**Current**: Scattered across multiple files - `complexity.WorkerTier()`
→ complexity.go - Worker tier checks → worker_cascade.go - HTTP backend
tier assignment → NEW (scattered)

**Proposed**: Create `tier_strategy.go` with:

``` go
type TierStrategy interface {
    GetTierFor(backend string, model string) string
    IsCapable(tier string, backend string) bool
}

// Usage
strategy := NewHttpBackendTierStrategy()
tier := strategy.GetTierFor("localai", "gpt-3.5-turbo") // → "big"
```

# ## 2. Consolidate health checking

**Current**: Each client implements Health() separately **Proposed**:
Common interface + shared retry logic

``` go
type HealthChecker interface {
    Health(ctx context.Context) error
}

func (s *Server) checkWorkerHealth(w HealthChecker, retries int) bool {
    // Shared retry logic with exponential backoff
}
```

# ## 3. Consolidate response parsing

**Current**: Each client returns different response types **Proposed**:
Normalize to common GenerateResponse

``` go
type GenerateResponse struct {
    Response string
    TokensGenerated int
    Latency time.Duration
    Confidence float64  // NEW: Add confidence estimation
}

// All clients (HTTP + gRPC) return this
```

------------------------------------------------------------------------

# # Summary: Implementation Delta

  ---------------------------------------------------------------------------
  Phase           What         Complexity         Reuses        New
  --------------- ------------ ------------------ ------------- -------------
  **1             Virtual      Medium             Registry,     Adapter,
  (Critical)**    worker                          Client,       Heartbeat
                  adapter                         Config        

  **2             HTTP         Medium             Cascade,      Executor,
  (Important)**   execution                       Client        Router
                  path                                          

  **3             Advanced     High               Cascade,      Heuristics,
  (Optional)**    heuristics                      Config        Budget
  ---------------------------------------------------------------------------

**Start with Phase 1** → Get functional, then add Phase 2 → Then
optimize with Phase 3
