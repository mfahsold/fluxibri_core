---
title: "Open WebUI + Energy-Aware Backend Selection Architecture"
updated: 2026-01-09
---

# Open WebUI + Energy-Aware Backend Selection Architecture

# # Executive Summary

This document defines the **complete Phase 1+ architecture** combining:

1.  ✅ **Open WebUI Integration** (COMPLETE - 2025-10-28)
    - Direct Ollama connection working (`tinyllama:latest` responding)
    - Secure configuration (WEBUI_SECRET_KEY, privacy defaults)
    - User management (first admin auto-creation, auto-signup-disable)
2.  🔄 **Energy-Aware Backend Selection** (IN PROGRESS)
    - Energy signal flow (API → Orchestrator → Backend Selector)
    - Tier cascade with energy constraints (llm-d micro/small/big)
    - Multi-backend routing (Ollama + ollama + future vLLM/SGLang)
3.  🎯 **llm-d Tier System** (ACTIVE)
    - Query complexity classification
    - Dynamic tier escalation (micro → small → big)
    - Graceful degradation on failure

**Goal**: Provide a production-ready AI inference stack that: - Adapts
to available energy (solar + battery) - Routes queries to optimal
backends based on complexity + energy - Provides transparent web UI for
end users

------------------------------------------------------------------------

# # Current System State (2025-10-28)

# ## ✅ What Works Today

    ┌─────────────────────────────────────────────────────────────┐
    │ WORKING PHASE 1 SETUP                                       │
    ├─────────────────────────────────────────────────────────────┤
    │                                                             │
    │  User (Browser) → http://localhost:3000                    │
    │       ↓                                                     │
    │  Open WebUI (Container)                                     │
    │       ↓                                                     │
    │       ├─ ENABLE_OLLAMA_API=true ✅                         │
    │       │  Direct: POST http://ollama:11434/api/chat         │
    │       │  Models: tinyllama:latest, qwen2.5:0.5b            │
    │       │  Status: Responding (49s latency on CPU)           │
    │       │                                                     │
    │       └─ OPENAI_API_BASE_URL=http://api_server:8100/v1 ⏸️  │
    │          Issue: API Server image outdated (bc04585a)       │
    │          Missing: llmd-micro/small/big model exposure      │
    │                                                             │
    │  Orchestrator (Port 9000) ✅                                │
    │       ↓                                                     │
    │  ├─ Backend Registry: http-ollama-micro, http-ollama-small │
    │  ├─ Energy Signals: Parsed but not used in selection       │
    │  └─ Heartbeat: Ollama health check (every 30s)            │
    │                                                             │
    └─────────────────────────────────────────────────────────────┘

# ## 🔧 What Needs Integration

1.  **API Server Model Exposure**
    - Current: Only `unknown-voice-model` returned
    - Required: Expose `llmd-micro`, `llmd-small`, `llmd-big` via
        `/v1/models`
    - Blocker: API Server image at commit bc04585a (before Phase 1
        merge)
    - Solution: Rebuild API Server with commit 85c4de02+
2.  **Energy-Aware Tier Selection**
    - Current: `determineLLMDTier()` uses query complexity only
    - Required: Factor in energy signals (battery %, solar W, price)
    - Code exists: `selectWorkerTier(..., signals *pb.EnergySignals)`
        signature ready
    - Gap: Not wired into llm-d cascade flow
3.  **Multi-Backend Selection**
    - Current: Ollama-only (direct connection)
    - Required: Backend selector choosing Ollama vs ollama vs vLLM
    - Code exists: `backend_selector.go` with 6-phase selection
    - Gap: Not invoked from `determineLLMDTier()`

------------------------------------------------------------------------

# # Target Architecture (Phase 1+ Complete)

# ## 🎯 Full System Flow

    ┌───────────────────────────────────────────────────────────────────────┐
    │                        USER INTERACTION LAYER                         │
    ├───────────────────────────────────────────────────────────────────────┤
    │  Browser → http://localhost:3000 (Open WebUI)                         │
    │      ↓                                                                 │
    │  User Query: "Explain quantum entanglement"                           │
    │  Selected Model: llmd-micro (via dropdown)                            │
    │      ↓                                                                 │
    │  Open WebUI determines routing strategy:                              │
    │      ├─ Ollama Models → Direct Ollama API (/api/chat)                │
    │      └─ llmd-* Models → Fluxibri API Server (/v1/chat/completions)   │
    └───────────────────────────────────────────────────────────────────────┘
             ↓                                      ↓
    ┌─────────────────────────┐      ┌─────────────────────────────────────┐
    │  ROUTE 1: Ollama Direct │      │  ROUTE 2: llm-d Gateway (Energy)   │
    ├─────────────────────────┤      ├─────────────────────────────────────┤
    │  POST /api/chat         │      │  POST /v1/chat/completions         │
    │  → ollama:11434         │      │  → api_server:8100                 │
    │                         │      │      ↓                              │
    │  Models:                │      │  API Server parses request:        │
    │  - tinyllama:latest     │      │  - model: "llmd-micro"             │
    │  - qwen2.5:0.5b         │      │  - messages: [...]                 │
    │                         │      │  - stream: true                    │
    │  No orchestration       │      │      ↓                              │
    │  Direct inference       │      │  Optional: Extract energy headers  │
    │                         │      │  - X-Energy-Battery: 75%           │
    │  Latency: 49s (CPU)     │      │  - X-Energy-Solar: 1200W           │
    │  Quality: Good          │      │  - X-Energy-Mode: balanced         │
    └─────────────────────────┘      │      ↓                              │
                                     │  gRPC → orchestrator:9000          │
                                     │  pb.QueryRequest{                  │
                                     │    query_text: "...",              │
                                     │    energy_signals: {...}           │
                                     │  }                                 │
                                     └─────────────────────────────────────┘
                                              ↓
    ┌───────────────────────────────────────────────────────────────────────┐
    │                   ORCHESTRATOR - INTELLIGENT ROUTING                  │
    ├───────────────────────────────────────────────────────────────────────┤
    │  Energy-Aware Tier Selection (NEW)                                   │
    │      ↓                                                                 │
    │  1️⃣ Parse Energy Signals                                              │
    │     - Battery: 75% (Good)                                             │
    │     - Solar: 1200W (Excellent)                                        │
    │     - Price: 0.15 EUR/kWh (Cheap)                                     │
    │     → Energy Mode: "quality" (use GPU if available)                   │
    │      ↓                                                                 │
    │  2️⃣ Query Complexity Classification                                   │
    │     - Text: "Explain quantum entanglement"                            │
    │     - Length: 28 chars                                                │
    │     - Keywords: ["explain", "quantum"]                                │
    │     - Complexity Score: 0.65 (MEDIUM-HIGH)                            │
    │     → Initial Tier: SMALL                                             │
    │      ↓                                                                 │
    │  3️⃣ Backend Selection (6-Phase Algorithm)                             │
    │     Phase 1: Filter by Hard Constraints                               │
    │       - Air-gap: false (internet OK)                                  │
    │       - Hardware: CPU + Vulkan GPU available                          │
    │       - Candidates: [ollama-micro, ollama-small, ollama-small,       │
    │                      ollama-big, vllm-mistral-7b]                    │
    │      ↓                                                                 │
    │     Phase 2: Selection Rules                                          │
    │       - Voice Mode: false (not low-latency requirement)               │
    │       - Structured Output: false (free-form text)                     │
    │       - Energy Constraint: false (75% battery + 1200W solar)          │
    │       - Complexity: MEDIUM → prefer SMALL/BIG tiers                   │
    │       - Candidates: [ollama-small, ollama-small, ollama-big]        │
    │      ↓                                                                 │
    │     Phase 3: Feature Matching                                         │
    │       - Required: None                                                │
    │       - Preferred: Radix Attention (KV-cache reuse)                   │
    │       - Candidates: [ollama-small, ollama-big] (Radix support)      │
    │      ↓                                                                 │
    │     Phase 4: Energy Budget Filtering                                  │
    │       - Available Budget: 50,000 mW·s (from solar forecast)           │
    │       - Estimated Consumption (200 tokens):                           │
    │         * ollama-small: 500 mW/tok × 200 = 100,000 mW·s ❌          │
    │         * ollama-big: 1000 mW/tok × 200 = 200,000 mW·s ❌           │
    │       - Energy Mode: "advisory" (allow overrun with warning)          │
    │       - Candidates: [ollama-small] (most efficient of remaining)     │
    │      ↓                                                                 │
    │     Phase 5: Latency SLA Enforcement                                  │
    │       - SLA: 15000ms (from X-Energy-Budget header)                    │
    │       - ollama-small P95: 8000ms ✅                                  │
    │       - Candidates: [ollama-small]                                   │
    │      ↓                                                                 │
    │     Phase 6: Score & Rank                                             │
    │       - Priority: latency (weight=70%)                                │
    │       - Scoring:                                                      │
    │         * Latency: (15000-8000)/15000 × 70% = 32.7%                   │
    │         * Energy: (100-50)/100 × 30% = 15%                            │
    │         * Total Score: 47.7%                                          │
    │       - Selected: ollama-small                                       │
    │      ↓                                                                 │
    │  4️⃣ llm-d Tier Cascade Execution                                      │
    │     Initial Tier: SMALL → Backend: ollama-small                      │
    │      ↓                                                                 │
    │     POST http://localhost:8080/v1/completions                         │
    │     {                                                                  │
    │       "model": "mistral-7b-instruct",                                 │
    │       "prompt": "...",                                                │
    │       "stream": true                                                  │
    │     }                                                                  │
    │      ↓                                                                 │
    │     Success? → Stream tokens back to API Server                       │
    │     Failure? → Escalate to BIG tier                                   │
    │               → Backend: ollama-big (GPU)                            │
    │               → Retry with higher quality model                       │
    └───────────────────────────────────────────────────────────────────────┘
             ↓
    ┌───────────────────────────────────────────────────────────────────────┐
    │                    BACKEND EXECUTION LAYER                            │
    ├───────────────────────────────────────────────────────────────────────┤
    │  ollama (Port 8080) - CPU + Vulkan GPU                              │
    │      ↓                                                                 │
    │  Model: mistral-7b-instruct-v0.2.Q4_K_M.gguf                          │
    │  Hardware: Vulkan GPU offload (20 layers)                             │
    │  Latency: 8.2s (P95 compliant)                                        │
    │  Energy: 98,000 mW·s (advisory warning logged)                        │
    │  Quality: High (SMALL tier)                                           │
    │      ↓                                                                 │
    │  Generated Response: "Quantum entanglement is a phenomenon where..."  │
    └───────────────────────────────────────────────────────────────────────┘
             ↓
    ┌───────────────────────────────────────────────────────────────────────┐
    │                     RESPONSE STREAMING                                │
    ├───────────────────────────────────────────────────────────────────────┤
    │  ollama → Orchestrator (SSE stream)                                  │
    │  Orchestrator → API Server (gRPC stream)                              │
    │  API Server → Open WebUI (SSE stream)                                 │
    │  Open WebUI → Browser (WebSocket)                                     │
    │      ↓                                                                 │
    │  User sees tokens appearing in real-time:                             │
    │  "Quantum entanglement is a phenomenon where..." [✍️ typing...]      │
    │      ↓                                                                 │
    │  ✅ Complete response rendered (8.2s total latency)                   │
    │  ⚡ Energy telemetry logged: 98,000 mW·s (2% over budget)            │
    └───────────────────────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # Integration Points

# ## 1. Open WebUI → Fluxibri API Server

**File**: `deploy/compose/docker-compose.yml`

**Configuration**:

``` yaml
open-webui:
  environment:
# OpenAI-compatible API for llm-d models
    OPENAI_API_BASE_URL: "http://api_server:8100/v1"
    OPENAI_API_KEY: "dummy"

# Direct Ollama connection for native models
    ENABLE_OLLAMA_API: "true"
    OLLAMA_BASE_URL: "http://ollama:11434"

# Default models (displayed in dropdown)
    DEFAULT_MODELS: "llmd-micro,llmd-small,llmd-big"
```

**Model Routing Logic** (Open WebUI internal):

``` python
# Open WebUI determines routing based on model ID
if model.startswith("llmd-"):
# Route to Fluxibri API Server (OpenAI-compatible)
    response = openai_client.chat.completions.create(
        model=model,
        messages=messages,
        stream=True
    )
else:
# Route to Ollama directly
    response = ollama_client.chat(
        model=model,
        messages=messages,
        stream=True
    )
```

------------------------------------------------------------------------

# ## 2. API Server → Orchestrator (Energy Headers)

**File**: `cmd/api_server/main.go`

**Current State** (⏸️ Partially Implemented):

``` go
// LINES 390-425: llm-d models defined but not exposed properly
models := []map[string]any{
    {"id": "llmd-micro", "object": "model", "owned_by": "fluxibri", "tier": "micro"},
    {"id": "llmd-small", "object": "model", "owned_by": "fluxibri", "tier": "small"},
    {"id": "llmd-big", "object": "model", "owned_by": "fluxibri", "tier": "big"},
}
// Issue: Image at bc04585a doesn't have this code
```

**Required Changes**:

**Step 1: Rebuild API Server Image** (Immediate Fix)

``` bash
# Rebuild with current main branch (includes llmd models)
export REGISTRY=localhost:5000
export TAG=$(git rev-parse --short HEAD)
docker build -f deploy/docker/api_server.Dockerfile -t $REGISTRY/fluxibri-api_server:$TAG .
docker push $REGISTRY/fluxibri-api_server:$TAG

# Update docker-compose to use new tag
sed -i "s/TAG=bc04585a/TAG=$TAG/" deploy/compose/.env.compose
```

**Step 2: Add Energy Header Parsing** (Enhancement)

``` go
// AFTER LINE 450 in cmd/api_server/main.go
case "/v1/chat/completions":
    // ... existing request parsing ...

    // NEW: Parse energy headers
    energySignals := &pb.EnergySignals{}
    if battery := ctx.Request.Header.Peek("X-Energy-Battery"); len(battery) > 0 {
        if val, err := strconv.ParseFloat(string(battery), 32); err == nil {
            energySignals.BatteryPercent = float32(val)
        }
    }
    if solar := ctx.Request.Header.Peek("X-Energy-Solar"); len(solar) > 0 {
        if val, err := strconv.ParseFloat(string(solar), 32); err == nil {
            energySignals.SolarGenerationW = float32(val)
        }
    }
    if mode := ctx.Request.Header.Peek("X-Energy-Mode"); len(mode) > 0 {
        energySignals.CurrentMode = string(mode)
    }

    // Include in gRPC request
    grpcReq := &pb.QueryRequest{
        QueryText:     req.Messages[len(req.Messages)-1].Content,
        TopK:          req.MaxTokens,
        EnergySignals: energySignals,  // NEW
    }
```

------------------------------------------------------------------------

# ## 3. Orchestrator → Energy-Aware Tier Selection

**File**: `pkg/orchestrator/server.go`

**Current State** (✅ Foundation Ready):

``` go
// LINE 744: Signature accepts energy signals
func (s *Server) selectWorkerTier(query string, isComplex bool, signals *pb.EnergySignals) string {
    // ... energy-aware logic exists ...
}

// LINE 1689: But llm-d cascade doesn't use it
func (s *Server) determineLLMDTier(req *pb.GenerateRequest) TierType {
    role := strings.ToLower(strings.TrimSpace(req.GetRole()))
    if role != "" {
        return TierFromString(role)
    }

    decision := classifyQueryTier(req.GetPrompt(), false)
    return decision.Tier  // ❌ No energy signals considered
}
```

**Required Integration**:

**Step 1: Extract Energy Signals in GenerateStream**

``` go
// AFTER LINE 1687 in pkg/orchestrator/server.go
func (s *Server) GenerateStream(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
    if config.LLMDEnabled() && s.hasLLMDClients() {
        ctx := stream.Context()

        // NEW: Extract energy signals from context (set by Ask())
        energySignals, _ := ctx.Value(contextKeyEnergySignals).(*pb.EnergySignals)

        // NEW: Energy-aware tier determination
        initialTier := s.determineLLMDTierWithEnergy(req, energySignals)

        // ... rest of cascade logic unchanged ...
    }
}
```

**Step 2: Implement Energy-Aware Tier Selection**

``` go
// NEW FUNCTION in pkg/orchestrator/server.go (after LINE 1736)
func (s *Server) determineLLMDTierWithEnergy(req *pb.GenerateRequest, signals *pb.EnergySignals) TierType {
    // 1. Check for explicit role override
    role := strings.ToLower(strings.TrimSpace(req.GetRole()))
    if role != "" {
        return TierFromString(role)
    }

    // 2. Base tier from query complexity
    decision := classifyQueryTier(req.GetPrompt(), false)
    baseTier := decision.Tier

    // 3. No energy signals? Use base tier
    if signals == nil {
        return baseTier
    }

    // 4. Energy-aware adjustment
    battery := signals.GetBatteryPercent()
    solar := signals.GetSolarGenerationW()
    mode := strings.ToLower(signals.GetCurrentMode())

    logging.Logger.Sugar().Infow("⚡ [ENERGY_TIER_SELECTION]",
        "base_tier", baseTier.String(),
        "battery_percent", battery,
        "solar_w", solar,
        "mode", mode,
    )

    // Rule 1: Eco mode → force MICRO (most efficient)
    if mode == "eco" {
        logging.Logger.Sugar().Infow("⚡ [TIER_DOWNGRADE] Eco mode → MICRO",
            "original_tier", baseTier.String(),
        )
        return TierMicro
    }

    // Rule 2: Low battery (<20%) → downgrade one tier
    if battery > 0 && battery < 20.0 {
        if baseTier == TierBig {
            logging.Logger.Sugar().Infow("⚡ [TIER_DOWNGRADE] Low battery → SMALL",
                "original_tier", "BIG",
                "battery", battery,
            )
            return TierSmall
        }
        if baseTier == TierSmall {
            logging.Logger.Sugar().Infow("⚡ [TIER_DOWNGRADE] Low battery → MICRO",
                "original_tier", "SMALL",
                "battery", battery,
            )
            return TierMicro
        }
    }

    // Rule 3: High solar (>800W) + good battery (>60%) → allow upgrade
    if solar > 800 && battery > 60 {
        if baseTier == TierMicro && decision.Score > 0.4 {
            logging.Logger.Sugar().Infow("⚡ [TIER_UPGRADE] High solar + battery → SMALL",
                "original_tier", "MICRO",
                "solar", solar,
                "battery", battery,
            )
            return TierSmall
        }
        if baseTier == TierSmall && decision.Score > 0.7 {
            logging.Logger.Sugar().Infow("⚡ [TIER_UPGRADE] High solar + battery → BIG",
                "original_tier", "SMALL",
                "solar", solar,
                "battery", battery,
            )
            return TierBig
        }
    }

    // Default: use base tier
    return baseTier
}
```

------------------------------------------------------------------------

# ## 4. Backend Selector Integration

**File**: `pkg/orchestrator/backend_selector.go`

**Current State** (✅ Complete but Not Used): - 6-phase selection
algorithm implemented - Energy budget filtering working - Latency SLA
enforcement working - **Gap**: Not invoked from llm-d cascade

**Required Integration**:

**Modify GenerateStreamLLMD to Use Backend Selector**:

``` go
// FILE: pkg/orchestrator/llmd_stream.go
// AFTER LINE 50 (current llmClient selection logic)

func (s *Server) GenerateStreamLLMD(
    ctx context.Context,
    tier TierType,
    req *pb.GenerateRequest,
    stream pb.LLMService_GenerateStreamServer,
) error {
    // Extract energy signals
    energySignals, _ := ctx.Value(contextKeyEnergySignals).(*pb.EnergySignals)

    // Build SelectionOptions from energy signals
    selectionOptions := &SelectionOptions{}
    if energySignals != nil {
        selectionOptions.EnergyBudgetMWs = float64(energySignals.GetEnergyBudgetMws())
        selectionOptions.EnergyMode = EnergyMode(energySignals.GetCurrentMode())
        selectionOptions.EdgeDevice = energySignals.GetBatteryPercent() > 0
    }

    // Build QueryInfo from request
    queryInfo := QueryInfo{
        Text:       req.GetPrompt(),
        TextTokens: int(estimateTokens(req.GetPrompt())),
        Complexity: classifyQueryTier(req.GetPrompt(), false).Score,
        VoiceMode:  false,
    }

    // NEW: Use backend selector instead of hard-coded client
    backend, err := s.backendSelector.SelectBackend(ctx, queryInfo, selectionOptions)
    if err != nil {
        return status.Errorf(codes.Internal, "backend selection failed: %v", err)
    }

    logging.Logger.Sugar().Infow("🎯 [BACKEND_SELECTED]",
        "tier", tier.String(),
        "backend_name", backend.Name,
        "backend_type", backend.BackendType,
        "energy_budget_mws", selectionOptions.EnergyBudgetMWs,
        "estimated_energy_mws", backend.Metrics.EnergyPerTokenMW * float64(queryInfo.TextTokens),
    )

    // Select appropriate llmClient based on backend
    var llmClient LLMDClient
    switch backend.Name {
    case "http-ollama-micro", "http-ollama-small":
        llmClient = s.llmdOllamaMicro  // or s.llmdOllamaSmall
    case "http-ollama-small":
        llmClient = s.llmdollamaSmall
    case "http-ollama-big":
        llmClient = s.llmdollamaBig
    default:
        return status.Errorf(codes.Internal, "unsupported backend: %s", backend.Name)
    }

    // Proceed with streaming as before
    return llmClient.GenerateStream(ctx, req, stream)
}
```

------------------------------------------------------------------------

# # Implementation Roadmap

# ## Phase 1A: API Server Image Rebuild (IMMEDIATE - 30 min)

**Goal**: Expose llmd-micro/small/big models in `/v1/models` endpoint

**Tasks**: 1. ✅ Rebuild API Server image with current main (85c4de02+)
2. ✅ Push to local registry 3. ✅ Update docker-compose TAG 4. ✅
Restart API Server 5. ✅ Verify models exposed:
`curl http://localhost:8100/v1/models | jq '.data[].id'`

**Success Criteria**:

``` bash
$ curl -s http://localhost:8100/v1/models | jq -r '.data[].id'
llmd-micro
llmd-small
llmd-big
unknown-voice-model
```

------------------------------------------------------------------------

# ## Phase 1B: Energy Header Parsing (1-2 hours)

**Goal**: API Server extracts energy signals from HTTP headers and
passes to Orchestrator

**Tasks**: 1. Add energy header parsing in `cmd/api_server/main.go`
(lines 450+) 2. Create `pb.EnergySignals` struct from headers 3. Include
in `pb.QueryRequest.energy_signals` field 4. Add logging for energy
signal reception 5. Test with curl:
`bash    curl -X POST http://localhost:8100/v1/chat/completions \      -H "Content-Type: application/json" \      -H "X-Energy-Battery: 75.0" \      -H "X-Energy-Solar: 1200.0" \      -H "X-Energy-Mode: balanced" \      -d '{        "model": "llmd-small",        "messages": [{"role": "user", "content": "Hello"}],        "stream": false      }'`

**Success Criteria**: - Orchestrator logs show:
`⚡ [ENERGY] Signals received from client` - Battery, solar, mode values
logged correctly

------------------------------------------------------------------------

# ## Phase 1C: Energy-Aware Tier Selection (2-3 hours)

**Goal**: llm-d cascade adjusts initial tier based on energy signals

**Tasks**: 1. Extract energy signals from context in `GenerateStream()`
(line 1687) 2. Implement `determineLLMDTierWithEnergy()` function (new)
3. Add energy adjustment rules: - Eco mode → MICRO - Low battery (\<20%)
→ downgrade - High solar (\>800W) + battery (\>60%) → upgrade 4. Add
comprehensive logging for tier decisions 5. Test scenarios: - Eco mode
forces MICRO even for complex query - Low battery downgrades BIG →
SMALL - High solar upgrades MICRO → SMALL

**Success Criteria**:

``` bash
# Test 1: Eco mode
curl ... -H "X-Energy-Mode: eco" \
  -d '{"model": "llmd-big", "messages": [...]}'
# Logs show: [TIER_DOWNGRADE] Eco mode → MICRO

# Test 2: Low battery
curl ... -H "X-Energy-Battery: 15.0" \
  -d '{"model": "llmd-big", "messages": [...]}'
# Logs show: [TIER_DOWNGRADE] Low battery → SMALL

# Test 3: High solar
curl ... -H "X-Energy-Solar: 1500.0" -H "X-Energy-Battery: 80.0" \
  -d '{"model": "llmd-micro", "messages": [...]}'
# Logs show: [TIER_UPGRADE] High solar + battery → SMALL
```

------------------------------------------------------------------------

# ## Phase 1D: Backend Selector Integration (3-4 hours)

**Goal**: Use backend selector in llm-d cascade for optimal backend
routing

**Tasks**: 1. Modify `GenerateStreamLLMD()` to build `SelectionOptions`
from energy signals 2. Invoke `backendSelector.SelectBackend()` instead
of hard-coded client 3. Map selected backend to appropriate `llmClient`
(Ollama/ollama) 4. Add telemetry for backend selection (energy budget,
estimated consumption) 5. Test multi-backend scenarios: - Ollama micro
(low energy budget) - ollama small (medium complexity) - ollama big
(high complexity + high energy available)

**Success Criteria**:

``` bash
# Test 1: Low energy budget → Ollama micro
curl ... -H "X-Energy-Budget: 5000; mode=strict" \
  -d '{"model": "llmd-micro", "messages": [...]}'
# Logs: [BACKEND_SELECTED] backend_name=http-ollama-micro

# Test 2: Medium query + medium energy → ollama small
curl ... -H "X-Energy-Budget: 100000; mode=dynamic" \
  -d '{"model": "llmd-small", "messages": [...]}'
# Logs: [BACKEND_SELECTED] backend_name=http-ollama-small

# Test 3: Complex query + high energy → ollama big (GPU)
curl ... -H "X-Energy-Solar: 2000.0" -H "X-Energy-Battery: 90.0" \
  -d '{"model": "llmd-big", "messages": [...]}'
# Logs: [BACKEND_SELECTED] backend_name=http-ollama-big
```

------------------------------------------------------------------------

# ## Phase 2: Open WebUI Energy Dashboard (Optional - Future)

**Goal**: Expose energy telemetry in Open WebUI interface

**Concept**: - Custom Open WebUI plugin to display energy metrics -
Real-time battery %, solar W, energy consumed per query - Energy budget
warnings/alerts - Tier selection rationale (why MICRO vs BIG was chosen)

**Implementation**: - Extend Open WebUI with custom JavaScript - Poll
Fluxibri API Server for energy telemetry - Display in sidebar or chat
metadata

**Example UI**:

    ┌──────────────────────────────────────┐
    │ Energy Status                        │
    ├──────────────────────────────────────┤
    │ 🔋 Battery: 75% (Good)               │
    │ ☀️ Solar: 1200W (Excellent)          │
    │ ⚡ Mode: Balanced                    │
    │                                      │
    │ Last Query Energy:                   │
    │ - Budget: 100,000 mW·s               │
    │ - Used: 98,000 mW·s (98%)            │
    │ - Tier: SMALL (auto-selected)        │
    │ - Backend: ollama (Vulkan GPU)      │
    │                                      │
    │ [Switch to Eco Mode] [Details]       │
    └──────────────────────────────────────┘

------------------------------------------------------------------------

# # Testing Strategy

# ## Unit Tests

**1. Energy-Aware Tier Selection**

``` go
// FILE: pkg/orchestrator/server_test.go
func TestDetermineLLMDTierWithEnergy(t *testing.T) {
    tests := []struct {
        name           string
        prompt         string
        energySignals  *pb.EnergySignals
        expectedTier   TierType
    }{
        {
            name:   "Eco mode forces MICRO",
            prompt: "Write a detailed essay on quantum mechanics",
            energySignals: &pb.EnergySignals{
                CurrentMode: "eco",
            },
            expectedTier: TierMicro,
        },
        {
            name:   "Low battery downgrades BIG to SMALL",
            prompt: "Explain relativity in detail",
            energySignals: &pb.EnergySignals{
                BatteryPercent: 15.0,
            },
            expectedTier: TierSmall,
        },
        {
            name:   "High solar upgrades MICRO to SMALL",
            prompt: "What is photosynthesis?",
            energySignals: &pb.EnergySignals{
                SolarGenerationW: 1500.0,
                BatteryPercent:   80.0,
            },
            expectedTier: TierSmall,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            s := &Server{}
            req := &pb.GenerateRequest{Prompt: tt.prompt}
            tier := s.determineLLMDTierWithEnergy(req, tt.energySignals)
            assert.Equal(t, tt.expectedTier, tier)
        })
    }
}
```

**2. Backend Selector Integration**

``` go
// FILE: pkg/orchestrator/llmd_stream_test.go
func TestBackendSelectionWithEnergy(t *testing.T) {
    // Test that backend selector is invoked correctly
    // and energy budget is respected
}
```

------------------------------------------------------------------------

# ## Integration Tests

**1. End-to-End Flow (Open WebUI → Backend)**

``` bash
# !/bin/bash
# FILE: tests/integration/test_openwebui_energy_flow.sh

# 1. Select llmd-micro model in Open WebUI
# 2. Send query with energy headers
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "X-Energy-Battery: 25.0" \
  -H "X-Energy-Mode: eco" \
  -d '{
    "model": "llmd-micro",
    "messages": [{"role": "user", "content": "Hello"}],
    "stream": false
  }'

# 3. Verify logs show:
# - Energy signals received
# - Tier selected: MICRO (eco mode)
# - Backend selected: http-ollama-micro
# - Response returned successfully
```

**2. Tier Cascade with Energy Constraints**

``` bash
# !/bin/bash
# FILE: tests/integration/test_energy_tier_cascade.sh

# Test scenario: Low battery causes tier downgrade and backend switch
# 1. Initial tier: BIG (complex query)
# 2. Energy constraint: Battery 18% → downgrade to SMALL
# 3. Backend: ollama small (CPU) instead of big (GPU)
# 4. Verify response quality still acceptable
```

------------------------------------------------------------------------

# # Metrics & Observability

# ## Key Metrics to Track

**Energy Metrics**: - `energy_budget_requested_mws` (from
X-Energy-Budget header) - `energy_consumed_mws` (estimated from backend
metrics) - `energy_budget_overrun_count` (advisory mode warnings) -
`energy_tier_downgrade_count` (eco/low-battery adjustments) -
`energy_tier_upgrade_count` (high-solar upgrades)

**Backend Metrics**: - `backend_selection_duration_ms` (6-phase
algorithm) - `backend_selected` (label: backend_name, tier,
energy_mode) - `backend_fallback_count` (when primary backend
unavailable)

**llm-d Cascade Metrics**: - `llmd_tier_initial` (label: tier) -
`llmd_tier_final` (after escalation) - `llmd_cascade_hops` (how many
tiers tried before success)

**Latency Metrics**: - `latency_sla_met` (boolean: within
X-Energy-Budget sla-ms) - `latency_p50`, `latency_p95`, `latency_p99`
(per backend)

------------------------------------------------------------------------

# ## Prometheus Queries

``` promql
# Average energy consumption per tier
avg(energy_consumed_mws) by (tier)

# Tier downgrade rate (eco mode + low battery)
sum(rate(energy_tier_downgrade_count[5m])) by (reason)

# Backend selection distribution
sum(backend_selected) by (backend_name)

# SLA compliance rate
sum(latency_sla_met) / count(latency_sla_met)
```

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: Open WebUI shows only Ollama models, no llmd-\* models

**Symptoms**: - Model dropdown only shows `tinyllama:latest`,
`qwen2.5:0.5b` - `llmd-micro`, `llmd-small`, `llmd-big` missing

**Diagnosis**:

``` bash
# Check API Server models endpoint
curl -s http://localhost:8100/v1/models | jq -r '.data[].id'
# If only "unknown-voice-model" → API Server image outdated
```

**Fix**:

``` bash
# Rebuild API Server with current main
git log --oneline HEAD~5..HEAD -- cmd/api_server/main.go
# Should show commit 85c4de02 or later

./scripts/quickstart.sh --force-build
docker compose -f deploy/compose/docker-compose.yml restart api_server
```

------------------------------------------------------------------------

# ## Issue: Energy signals not affecting tier selection

**Symptoms**: - Eco mode doesn't force MICRO tier - Low battery doesn't
downgrade tier - Logs don't show `[ENERGY_TIER_SELECTION]` messages

**Diagnosis**:

``` bash
# Check if energy signals reach orchestrator
docker logs fluxibri-orchestrator-1 --tail=100 | grep "\[ENERGY\]"
# If no output → signals not parsed in API Server
```

**Fix**:

``` bash
# Verify API Server parses headers
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "X-Energy-Mode: eco" \
  -d '{"model": "llmd-micro", "messages": [...]}' \
  -v 2>&1 | grep "X-Energy"

# If headers not sent → check Open WebUI configuration
# Open WebUI doesn't send custom headers by default
# → Need to add energy header injection in API Server config
```

------------------------------------------------------------------------

# ## Issue: Backend selector not invoked

**Symptoms**: - Logs show hard-coded client selection (Ollama/ollama) -
No `[BACKEND_SELECTED]` log messages - Energy budget ignored

**Diagnosis**:

``` bash
# Check if GenerateStreamLLMD uses backend selector
grep -n "backendSelector.SelectBackend" pkg/orchestrator/llmd_stream.go
# If no match → integration not complete
```

**Fix**: - Apply Phase 1D changes (Backend Selector Integration) -
Rebuild orchestrator image - Restart orchestrator container

------------------------------------------------------------------------

# # Security Considerations

# ## Open WebUI Security

**Current State** (✅ Secure): - `WEBUI_SECRET_KEY`: Random 32-byte key
(not default) - `DEFAULT_USER_ROLE`: `user` (auto-activate, not
pending) - `ENABLE_ADMIN_CHAT_ACCESS`: `false` (privacy-first) -
`ENABLE_COMMUNITY_SHARING`: `false` (no external leaks) - First user
auto-admin (secure bootstrap)

**Recommendations**: - Rotate `WEBUI_SECRET_KEY` periodically (every 90
days) - Enable TLS for production (nginx reverse proxy) - Implement rate
limiting for inference requests - Monitor for suspicious energy header
values (attacks)

------------------------------------------------------------------------

# ## Energy Signal Spoofing

**Attack Scenario**: Malicious user sends fake energy headers to force
high-quality tier

**Example**:

``` bash
# Attacker claims infinite solar + battery to get GPU backend
curl -X POST ... \
  -H "X-Energy-Solar: 999999.0" \
  -H "X-Energy-Battery: 100.0" \
  -d '{"model": "llmd-big", ...}'
```

**Mitigation**: 1. **Validate energy signal ranges**:
`go    if signals.SolarGenerationW > 10000 {        logging.Logger.Warn("Suspicious solar value, capping at 10kW")        signals.SolarGenerationW = 10000    }`

2.  **Require authentication for energy headers**:
    - Only trusted clients can set energy signals
    - API key required for X-Energy-\* headers
3.  **Cross-check with actual hardware**:
    - Compare claimed battery % with system monitor
    - Reject if mismatch \> 20%

------------------------------------------------------------------------

# # Future Enhancements

# ## 1. Dynamic Energy Forecasting

**Goal**: Predict available energy for next 1-4 hours and adjust tier
selection proactively

**Implementation**: - Integrate solar forecast API (e.g., Solcast,
PVGIS) - Query electricity price API (e.g., ENTSO-E, Tibber) - Calculate
optimal tier schedule: - 10:00-14:00 (high solar) → prefer BIG tier -
18:00-22:00 (low solar, high price) → prefer MICRO tier

**Code**:

``` go
func (s *Server) getPredictedEnergyMode(hour int) string {
    forecast := s.solarForecast.GetHourlyForecast(hour)
    if forecast.SolarW > 1500 && forecast.PriceEUR < 0.20 {
        return "performance"
    }
    if forecast.SolarW < 500 || forecast.PriceEUR > 0.40 {
        return "eco"
    }
    return "balanced"
}
```

------------------------------------------------------------------------

# ## 2. User-Defined Energy Budgets

**Goal**: Allow users to set per-query energy budgets in Open WebUI

**UI**:

    ┌─────────────────────────────────┐
    │ Query Settings                  │
    ├─────────────────────────────────┤
    │ Energy Budget: [50,000] mW·s    │
    │                                 │
    │ Mode: [○] Strict                │
    │       [●] Dynamic               │
    │       [○] Advisory              │
    │                                 │
    │ Prefer: [●] Latency             │
    │         [○] Energy Efficiency   │
    │         [○] Quality             │
    │                                 │
    │ [Apply] [Reset to Auto]         │
    └─────────────────────────────────┘

**Implementation**: - Open WebUI sends X-Energy-Budget header with user
input - API Server validates range (e.g., 1000 - 1,000,000 mW·s) -
Orchestrator enforces budget via backend selector

------------------------------------------------------------------------

# ## 3. Multi-User Energy Quotas

**Goal**: Allocate energy budget per user or user group

**Use Case**: Family with 10 kWh/day solar budget shared among 4 users

**Implementation**:

``` sql
CREATE TABLE user_energy_quotas (
    user_id INT PRIMARY KEY,
    daily_quota_mws BIGINT,  -- 10 kWh = 36,000,000 mW·s
    consumed_today_mws BIGINT,
    last_reset_date DATE
);
```

**Enforcement**:

``` go
func (s *Server) checkUserEnergyQuota(userID int, estimatedMWs float64) error {
    quota := s.db.GetUserQuota(userID)
    if quota.ConsumedToday + estimatedMWs > quota.DailyQuota {
        return ErrEnergyQuotaExceeded
    }
    return nil
}
```

------------------------------------------------------------------------

# # Summary

This architecture document provides a **complete roadmap** for
integrating:

1.  ✅ **Open WebUI** (working, users can interact)
2.  🔄 **Energy-Aware Backend Selection** (code ready, needs wiring)
3.  🎯 **llm-d Tier Cascade** (working, needs energy integration)

**Key Deliverables**: - **Phase 1A**: API Server rebuild (30 min) -
**Phase 1B**: Energy header parsing (1-2 hours) - **Phase 1C**:
Energy-aware tier selection (2-3 hours) - **Phase 1D**: Backend selector
integration (3-4 hours)

**Total Effort**: \~8-10 hours for complete integration

**Expected Outcome**: Production-ready system where users can: - Chat
via Open WebUI with llm-d models - Automatically get optimal backend
based on query complexity + energy - See transparent tier selection
(MICRO/SMALL/BIG) - Benefit from energy-aware routing (eco mode, solar
boost, etc.)

**Next Steps**: 1. Rebuild API Server image (immediate) 2. Implement
energy header parsing 3. Wire energy signals into tier selection 4. Test
end-to-end with real queries

**Success Metrics**: - Model dropdown shows llmd-micro/small/big ✅ -
Energy mode changes affect tier selection ✅ - Backend selector chooses
optimal backend ✅ - Latency P95 \<15s maintained ✅ - Energy
consumption tracked and optimized ✅
