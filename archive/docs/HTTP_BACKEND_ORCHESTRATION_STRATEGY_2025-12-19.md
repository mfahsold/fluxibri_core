---
title: "HTTP BACKEND ORCHESTRATION STRATEGY (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

> **Status (2025-11-11):** Fluxibri now supports only two inference
> backends:
> **KubeAI** (production-grade distributed vLLM) and **Petals** (energy-aware experimental swarm).
> All other HTTP adapter experiments (Ollama-only, LocalAI, CGO workers) are retired.

## Current Backends (2025-11)

### 1. KubeAI (Production-Ready)

- **Role:** Canonical inference entry point for every OpenAI-compatible request.
- **Access:** `KUBEAI_ENDPOINT` / `OPENAI_API_BASE_URL` environment variables (default `https://kubeai.fluxibri.lan/openai/v1`).
- **Implementation:** API server forwards `/v1/*` traffic to KubeAI; orchestrator aliases (`llmd-*`) resolve to KubeAI-hosted models/tiered queues.
- **Configuration touch points:**
  - `.env` / `.env.example`: define `KUBEAI_ENDPOINT`, keep `LLMD_*` vars mapped to gateway-hosted models for compatibility.
  - `deploy/k3s/*`: Traefik + gateway manifests expose `kubeai.fluxibri.lan`.
    - Docs: `docs/2_how-to/deploy/UNIFIED_SERVICE_ENDPOINTS_GUIDE.md`, `docs/2_how-to/integrate/Claude_Router_Setup.md`.

### 2. Petals (Experimental Swarm)

- **Role:** Optional, energy-aware peer-to-peer inference tier for very large models.
- **Access:** CLI/scripts under `scripts/petals/*` plus new env knobs (`PETALS_MODEL_NAME`, `PETALS_COORDINATOR_ADDR`, `PETALS_GATEWAY_URL`).
- **Deployment:** Runs outside K3s; nodes join via `join_petals_swarm.sh`. Only explicitly selected workloads hit the swarm.
- **Docs:** `DEPLOYMENT_PLAN_HYBRID.md`, `docs/architecture/02_Duale_Inferenz_Backend_Strategie.md`.

---

## Legacy (October 2025)

> The remainder of this document preserves the original HTTP adapter plan
> (Ollama/LocalAI virtual workers). Use it only for historical context.

# # Problem Statement

**Current Issue**: Stack starts successfully, but
`./fluxibri ask "test"` fails with:

``` bash
cascade failed: rpc error: code = ResourceExhausted desc = no active workers available for tier big
```

**Root Cause**:

1.  Orchestrator expects workers registered in Redis with tier
    information (pico/micro/small/big)
2.  CGO workers (llama.cpp) were registered this way
3.  HTTP backends (ollama/Ollama) **are not** workers - they're HTTP
    services
4.  When cascade logic looks for "big" tier worker, it finds nothing
5.  Query fails instead of routing to ollama (which should handle "big"
    tier)

**Architecture Mismatch**:

``` bash
OLD MODEL (CGO):
Query → Orchestrator → Find "big" tier worker → gRPC to worker:9003 → llama.cpp

NEW MODEL (HTTP-only):
Query → Orchestrator → Find "big" tier ??? → HTTP to ollama:8080
                      (Nothing to find!)
```

------------------------------------------------------------------------

# # Solution: HTTP Backend Adapter

We need to **make HTTP backends behave like workers** to the
orchestrator, without breaking the registry system.

# ## Design: Three-Layer Approach

    Layer 1: HTTP Backend Services (unchanged)
    ├─ ollama (http://localhost:8080)
    └─ Ollama (http://localhost:11434)

    Layer 2: Virtual Worker Registry (NEW)
    ├─ ollamaWorker (tier="big", registers as virtual worker)
    ├─ OllamaWorkerSmall (tier="small", registers as virtual worker)
    └─ OllamaWorkerMicro (tier="micro", registers as virtual worker)

    Layer 3: Orchestrator Cascade Logic (updated)
    ├─ Query → Find tier "big" → Discovers ollamaWorker → HTTP call
    ├─ Query → Find tier "small" → Discovers OllamaWorkerSmall → HTTP call
    └─ Fallback: Best-effort from registered workers

------------------------------------------------------------------------

# # Implementation Steps

# ## Step 1: Define Virtual Worker Type

**File**: `pkg/orchestrator/http_worker.go` (NEW)

``` go
package orchestrator

import (
    "context"
    "fmt"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/workerregistry"
)

// HttpBackendWorker represents an HTTP-based inference backend
// (ollama, Ollama) wrapped as a virtual worker for the orchestrator.
type HttpBackendWorker struct {
    Name          string        // "ollama", "ollama_small", etc.
    Tier          string        // "pico", "micro", "small", "big"
    Endpoint      string        // HTTP endpoint (e.g., "http://localhost:8080")
    Model         string        // Model name (e.g., "mistral", "tinyllama")
    MaxTokens     int           // Max output tokens supported
    Capabilities  []string      // ["vision", "structured_output", etc.]

    // Registry integration
    registryKey   string        // Redis key for this worker
    lastHeartbeat time.Time
    healthy       bool
}

// Register adds this HTTP backend to the worker registry as a pseudo-worker
func (h *HttpBackendWorker) Register(ctx context.Context, reg workerregistry.Registry) error {
    // Create a workerregistry.Worker entry
    worker := workerregistry.Worker{
        Name:      h.Name,
        Tier:      h.Tier,
        Endpoint:  h.Endpoint,    // HTTP endpoint instead of gRPC
        Healthy:   true,
        LastSeen:  time.Now(),
        Features:  h.Capabilities,
        Metadata: map[string]string{
            "backend_type": "http",
            "model":        h.Model,
            "max_tokens":   fmt.Sprintf("%d", h.MaxTokens),
        },
    }

    // Register in Redis
    return reg.Register(h.Name, h.Endpoint, h.getTLSMAC(), worker.Options())
}

// Heartbeat updates the worker's health status in registry
func (h *HttpBackendWorker) Heartbeat(ctx context.Context, reg workerregistry.Registry) error {
    // Quick HTTP GET to /health endpoint
    // If successful, update lastHeartbeat and refresh TTL in Redis
    if err := h.checkHealth(ctx); err != nil {
        h.healthy = false
        return fmt.Errorf("http backend %s unhealthy: %w", h.Name, err)
    }

    h.healthy = true
    h.lastHeartbeat = time.Now()

    // Re-register with new TTL (e.g., 5 minutes)
    return h.Register(ctx, reg)
}

// checkHealth performs a simple health check via HTTP
func (h *HttpBackendWorker) checkHealth(ctx context.Context) error {
    // For ollama: GET http://localhost:8080/v1/models (OpenAI-compatible)
    // For Ollama: GET http://localhost:11434/api/tags

    // Example implementation (simplified):
    client := &http.Client{Timeout: 2 * time.Second}
    healthURL := fmt.Sprintf("%s/health", h.Endpoint)

    resp, err := client.Get(healthURL)
    if err != nil {
        return err
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return fmt.Errorf("health check failed: %d", resp.StatusCode)
    }
    return nil
}

func (h *HttpBackendWorker) getTLSMAC() string {
    // MAC address placeholder for HTTP backends
    // Use hash of endpoint instead
    return fmt.Sprintf("http_%x", hashString(h.Endpoint))
}
```

# ## Step 2: Factory for Creating HTTP Workers

**File**: `pkg/orchestrator/http_worker_factory.go` (NEW)

``` go
package orchestrator

import (
    "context"
    "fmt"

    "github.com/spf13/viper"
)

// HttpWorkerFactory creates HTTP backend workers based on configuration
type HttpWorkerFactory struct {
    registry Registry
}

// CreateollamaWorker creates a ollama worker with appropriate tier
func (f *HttpWorkerFactory) CreateollamaWorker(ctx context.Context) (*HttpBackendWorker, error) {
    endpoint := viper.GetString("ollama_URL")
    if endpoint == "" {
        endpoint = "http://localhost:8080"
    }

    worker := &HttpBackendWorker{
        Name:         "ollama-primary",
        Tier:         "big",                    // ollama is powerful
        Endpoint:     endpoint,
        Model:        "mistral",                // Default model
        MaxTokens:    2048,
        Capabilities: []string{"text", "vision", "structured_output"},
    }

    if err := worker.Register(ctx, f.registry); err != nil {
        return nil, fmt.Errorf("register ollama worker: %w", err)
    }

    return worker, nil
}

// CreateOllamaWorkers creates Ollama workers for small/micro tiers
func (f *HttpWorkerFactory) CreateOllamaWorkers(ctx context.Context) ([]* HttpBackendWorker, error) {
    endpoint := viper.GetString("OLLAMA_URL")
    if endpoint == "" {
        endpoint = "http://localhost:11434"
    }

    workers := []*HttpBackendWorker{
        {
            Name:         "ollama-small",
            Tier:         "small",
            Endpoint:     endpoint,
            Model:        "mistral",
            MaxTokens:    2048,
            Capabilities: []string{"text"},
        },
        {
            Name:         "ollama-micro",
            Tier:         "micro",
            Endpoint:     endpoint,
            Model:        "tinyllama",
            MaxTokens:    512,
            Capabilities: []string{"text"},
        },
    }

    for _, w := range workers {
        if err := w.Register(ctx, f.registry); err != nil {
            return nil, fmt.Errorf("register ollama %s: %w", w.Name, err)
        }
    }

    return workers, nil
}

// StartHeartbeats begins periodic health checks for all HTTP workers
func (f *HttpWorkerFactory) StartHeartbeats(ctx context.Context, workers []*HttpBackendWorker, interval time.Duration) {
    for _, worker := range workers {
        go func(w *HttpBackendWorker) {
            ticker := time.NewTicker(interval)
            defer ticker.Stop()

            for {
                select {
                case <-ctx.Done():
                    return
                case <-ticker.C:
                    if err := w.Heartbeat(ctx, f.registry); err != nil {
                        logging.Logger.Sugar().Warnw("HTTP worker heartbeat failed",
                            "worker", w.Name,
                            "error", err,
                        )
                    }
                }
            }
        }(worker)
    }
}
```

# ## Step 3: Update Server Initialization

**File**: `pkg/orchestrator/server.go` (MODIFY)

Current code (around line 573):

``` go
// Initialize direct backend clients (added 2025-10-21, ollama/Ollama integration)
if config.ollamaEnabled() {
    ollamaURL := config.ollamaURL()
    // ... create ollamaClient
}
```

Replace with:

``` go
// Initialize HTTP backend workers (updated 2025-10-22)
// These register as virtual workers in Redis so cascade routing can find them
httpWorkerFactory := &HttpWorkerFactory{registry: s.Registry}

if config.ollamaEnabled() {
    ollamaWorker, err := httpWorkerFactory.CreateollamaWorker(ctx)
    if err != nil {
        logging.Logger.Sugar().Warnw("Failed to register ollama worker", "error", err)
    } else {
        logging.Logger.Sugar().Infow("ollama registered as virtual worker",
            "tier", ollamaWorker.Tier,
            "endpoint", ollamaWorker.Endpoint,
        )
        s.httpBackendWorkers = append(s.httpBackendWorkers, ollamaWorker)
    }
}

if config.OllamaEnabled() {
    ollamaWorkers, err := httpWorkerFactory.CreateOllamaWorkers(ctx)
    if err != nil {
        logging.Logger.Sugar().Warnw("Failed to register Ollama workers", "error", err)
    } else {
        for _, w := range ollamaWorkers {
            logging.Logger.Sugar().Infow("Ollama registered as virtual worker",
                "name", w.Name,
                "tier", w.Tier,
                "endpoint", w.Endpoint,
            )
        }
        s.httpBackendWorkers = append(s.httpBackendWorkers, ollamaWorkers...)
    }
}

// Start heartbeats for HTTP workers
if len(s.httpBackendWorkers) > 0 {
    httpWorkerFactory.StartHeartbeats(ctx, s.httpBackendWorkers, 30*time.Second)
}
```

Add to Server struct:

``` go
httpBackendWorkers []*HttpBackendWorker  // NEW
```

# ## Step 4: Update Cascade Logic to Handle HTTP Workers

**File**: `pkg/orchestrator/worker_cascade.go` (MODIFY)

Current code (around line 241-243):

``` go
if currentTier == "big" && !s.hasActiveWorkerTier("big") {
    return finalizeWithBest("big_tier_unavailable")
}
```

Replace with:

``` go
if !s.hasActiveWorkerTier(currentTier) && !s.hasHttpBackend(currentTier) {
    // No traditional worker AND no HTTP backend for this tier
    return finalizeWithBest(fmt.Sprintf("%s_tier_unavailable", currentTier))
}
```

Add new method to Server:

``` go
// hasHttpBackend checks if an HTTP backend (ollama/Ollama) supports this tier
func (s *Server) hasHttpBackend(tier string) bool {
    for _, worker := range s.httpBackendWorkers {
        if strings.ToLower(strings.TrimSpace(worker.Tier)) == strings.ToLower(tier) {
            if worker.healthy {  // Only count healthy backends
                return true
            }
        }
    }
    return false
}
```

# ## Step 5: Route HTTP Backend Execution

**File**: `pkg/orchestrator/worker_cascade.go` (MODIFY around line
300-400)

Current code tries gRPC to worker. Add HTTP routing:

``` go
// Inside executeWorkerCascade loop, after building job for currentTier:

// Check if this is an HTTP backend worker or gRPC worker
if s.isHttpBackendTier(currentTier) {
    // Execute via HTTP backend
    cascadeRes, err := s.executeHttpBackendCascade(
        ctx,
        jobID,
        preparedQuery,
        promptText,
        currentTier,
        maxTokens,
        samplingParams,
    )
    if err != nil {
        logging.Logger.Sugar().Warnw("HTTP backend execution failed",
            "job_id", jobID,
            "tier", currentTier,
            "error", err,
        )
        // Escalate to next tier
        escalated = true
        escalationReason = fmt.Sprintf("http_backend_failed: %v", err)
        currentTier = escalateTier(currentTier)
        continue
    }

    return cascadeRes, nil
} else {
    // Execute via gRPC worker (existing code)
    // ... gRPC execution ...
}
```

Add method:

``` go
func (s *Server) isHttpBackendTier(tier string) bool {
    for _, worker := range s.httpBackendWorkers {
        if strings.ToLower(worker.Tier) == strings.ToLower(tier) {
            return true
        }
    }
    return false
}

func (s *Server) executeHttpBackendCascade(
    ctx context.Context,
    jobID string,
    preparedQuery string,
    promptText string,
    tier string,
    maxTokens int,
    samplingParams SamplingParams,
) (*CascadeResult, error) {
    // Find HTTP backend worker for this tier
    var backendWorker *HttpBackendWorker
    for _, w := range s.httpBackendWorkers {
        if w.Tier == tier && w.healthy {
            backendWorker = w
            break
        }
    }

    if backendWorker == nil {
        return nil, fmt.Errorf("no healthy http backend for tier %s", tier)
    }

    // Call HTTP backend (delegate to appropriate client)
    // Use existing ollamaClient or ollamaClient
    if backendWorker.Name == "ollama-primary" {
        return s.executeollamaInference(ctx, promptText, maxTokens)
    } else if backendWorker.Tier == "small" || backendWorker.Tier == "micro" {
        return s.executeOllamaInference(ctx, promptText, maxTokens)
    }

    return nil, fmt.Errorf("unknown http backend: %s", backendWorker.Name)
}
```

------------------------------------------------------------------------

# # Testing Plan

# ## Test 1: Worker Registration

``` bash
# After orchestrator starts, check Redis for worker registry
redis-cli KEYS "fluxibri:workers:*"
# Should show:
# - fluxibri:workers:ollama-primary
# - fluxibri:workers:ollama-small
# - fluxibri:workers:ollama-micro
```

# ## Test 2: Cascade Routing

``` bash
# Test simple query
./fluxibri ask "hello"
# Expected: Routes to ollama-micro (tier small/micro)

# Test complex query
./fluxibri ask "explain the theory of relativity in detail"
# Expected: Routes to ollama-primary (tier big)
```

# ## Test 3: Tier Detection

``` go
// In test:
s := setupServer()
assert(s.hasHttpBackend("big"), "Should have big tier via ollama")
assert(s.hasHttpBackend("small"), "Should have small tier via Ollama")
assert(!s.hasHttpBackend("pico"), "Should NOT have pico tier")
```

# ## Test 4: Health Checks

``` bash
# Check worker health
redis-cli GET "fluxibri:workers:ollama-primary:health"
# Should periodically update

# Simulate backend failure
docker stop ollama
# After 60 seconds, orchestrator should mark unhealthy
redis-cli GET "fluxibri:workers:ollama-primary:health"
# Should show unhealthy
```

------------------------------------------------------------------------

# # Configuration (`.env` / `.env.local`)

Add to `pkg/config/config.go` defaults:

``` go
viper.SetDefault("HTTP_WORKER_HEARTBEAT_INTERVAL_SEC", 30)
viper.SetDefault("HTTP_WORKER_REGISTRY_TTL_SEC", 90)
viper.SetDefault("HTTP_BACKEND_ollama_ENABLED", true)
viper.SetDefault("HTTP_BACKEND_OLLAMA_ENABLED", true)
viper.SetDefault("HTTP_BACKEND_ollama_TIER_OVERRIDE", "big")
viper.SetDefault("HTTP_BACKEND_OLLAMA_TIERS", "small,micro")
```

Allow override in `.env.local`:

``` bash
# Optional: Use ollama for small tier instead of big
# HTTP_BACKEND_ollama_TIER_OVERRIDE=small

# Optional: Disable Ollama
# HTTP_BACKEND_OLLAMA_ENABLED=false
```

------------------------------------------------------------------------

# # Rollout Plan

# ## Phase 1 (Today): Implementation

-   [ ] Create `http_worker.go` with `HttpBackendWorker` type
-   [ ] Create `http_worker_factory.go` with factory functions
-   [ ] Update `server.go` initialization
-   [ ] Update cascade logic in `worker_cascade.go`
-   [ ] Add unit tests

# ## Phase 2 (Tomorrow): Integration Testing

-   [ ] Rebuild stack: `./scripts/quickstart.sh`
-   [ ] Start stack: `./fluxibri up --quick`
-   [ ] Test cascade routing: `./fluxibri ask "test"`
-   [ ] Verify no "no active workers" error
-   [ ] Test tier escalation manually

# ## Phase 3 (Next): Documentation

-   [ ] Update AGENTS.md with HTTP backend architecture
-   [ ] Document worker registration system
-   [ ] Add troubleshooting guide

------------------------------------------------------------------------

# # Expected Outcomes

**Before Fix**:

    $ ./fluxibri ask "test"
    Error: cascade failed: rpc error: code = ResourceExhausted desc = no active workers available for tier big

**After Fix**:

    $ ./fluxibri ask "test"
    ✓ Query routed to ollama-primary (tier big)
    ✓ Inference successful (using ollama Mistral 7B)
    ✓ Result: "Testing is a great..."

------------------------------------------------------------------------

# # Files to Modify

  ------------------------------------------------------------------------------------------------------------------
  File                                                         Change                  Priority
  ------------------------------------------------------------ ----------------------- -----------------------------
  pkg/orchestrator/http_worker.go                              CREATE                  High

  pkg/orchestrator/http_worker_factory.go                      CREATE                  High

  pkg/orchestrator/server.go                                   MODIFY (init)           High

  pkg/orchestrator/worker_cascade.go                           MODIFY (routing)        High

  pkg/config/config.go                                         MODIFY (defaults)       Medium

  docs/7_archive/research/ORCHESTRATION_RESEARCH_FINDINGS.md   Created                 Reference
  ------------------------------------------------------------------------------------------------------------------

------------------------------------------------------------------------

**Document Version**: 1.0 **Created**: 2025-10-22 **Status**: Ready for
Implementation **Next Review**: After Phase 2 integration testing
