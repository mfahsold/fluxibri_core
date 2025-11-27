# llm-d InferencePool Implementation Summary

**Date**: 2025-10-27 **Phase**: Senior Task - Phases 1-2 COMPLETED ✅
**Next**: Phase 3 (Orchestrator Wiring) READY TO START

------------------------------------------------------------------------

# # Decisions Made (User-Confirmed)

# ## Q1: Model Hosting Strategy

**Decision**: **Option C - Hybrid with Ollama for specialized hardware**

-   **llm-d InferencePools**: CPU/GPU inference via vLLM (production
    K8s)
-   **Ollama backends**: Specialized hardware nodes (experimental,
    docker-compose dev)
-   **Rationale**: Harness llm-d power while preserving hardware
    flexibility

**Implementation**: - Micro tier: `TinyLlama/TinyLlama-1.1B-Chat-v1.0`
(vLLM, CPU-only) - Small tier: `microsoft/Phi-3.5-mini-instruct` (vLLM,
CPU/GPU hybrid) - Big tier: `mistralai/Mistral-7B-Instruct-v0.2` (vLLM,
GPU-required)

# ## Q2: Gateway API Provider

**Decision**: **Option A - Envoy Gateway (kgateway)**

-   **Gateway**: kgateway (CNCF-backed, lightweight)
-   **HTTPRoute**: Path-based routing (`/llmd/micro`, `/llmd/small`,
    `/llmd/big`)
-   **Rationale**: Officially tested with llm-d, minimal resource
    footprint

# ## Q3: InferencePool Replicas & Autoscaling

**Decision**: **Option A - Static replicas (2/2/1)**

-   **Micro**: 2 replicas (concurrent simple queries)
-   **Small**: 2 replicas (parallel reasoning tasks)
-   **Big**: 1 replica (single complex query)
-   **Rationale**: Simple, predictable, no HPA complexity (add
    autoscaling in Phase 2)

------------------------------------------------------------------------

# # Files Created/Modified

# ## ✅ New Helm Templates (4 files)

1.  **`deploy/helm/fluxibri/templates/llmd-inferencepools.yaml`** (500+
    lines)
    - 3 InferencePool CRDs (micro/small/big tiers)
    - vLLM container specs with startup args
    - Health probes (startup/liveness/readiness)
    - Resource requests/limits (CPU/memory/GPU)
    - Prometheus PodMonitor configs
    - Model artifacts from HuggingFace (`hf://` URIs)
2.  **`deploy/helm/fluxibri/templates/llmd-httproute.yaml`** (100+
    lines)
    - HTTPRoute for Gateway API routing
    - Path-based routing with URL rewrite filters
    - Gateway resource (if not using infra-provided)
    - Supports same-namespace and cross-namespace routing
3.  **`deploy/helm/fluxibri/templates/llmd-hf-secret.yaml`** (20 lines)
    - HuggingFace token secret for model downloads
    - Placeholder for manual kubectl creation
4.  **`deploy/helm/fluxibri/values.yaml`** (150+ lines added)
    - `llmd:` section with complete configuration
    - Per-tier settings (modelUri, replicas, resources, probes)
    - Gateway API config (kgateway, HTTPRoute)
    - Monitoring config (Prometheus interval)
    - Orchestrator env vars (LLMD\_\*\_ENDPOINT)

# ## ✅ Documentation Created (1 file)

5.  **`docs/technical/guides/LLM_D_Integration_Guide.md`** (520+ lines)
    - Complete installation guide (Prerequisites → Validation →
        Troubleshooting)
    - Gateway API CRD installation steps
    - Envoy Gateway (kgateway) setup
    - Helm deployment commands
    - 4 validation test scenarios
    - Prometheus metrics monitoring
    - Common troubleshooting scenarios with solutions
    - Uninstall procedures

------------------------------------------------------------------------

# # Architecture Overview

    ┌─────────────────────────────────────────────────────────────────┐
    │                      Fluxibri Architecture                      │
    │                    (Phase 2 - K8s Production)                   │
    └─────────────────────────────────────────────────────────────────┘

    ┌──────────────┐
    │  OpenWebUI   │  (End-user ChatGPT-like interface)
    └──────┬───────┘
           │ HTTP
           ▼
    ┌──────────────────┐
    │   API Server     │  (OpenAI-compatible API)
    │  (LoadBalancer)  │  Port: 8100
    └──────┬───────────┘
           │ gRPC
           ▼
    ┌───────────────────────┐
    │   Orchestrator        │  (Query complexity, tier selection)
    │   (ClusterIP)         │  Port: 9000
    └───┬───────────────────┘
        │
        ├─ LLMD_ENABLED=true → Route to llm-d Gateway
        │                       (CPU/GPU inference)
        │
        └─ Fallback → HTTP backends (Ollama)
                       (Specialized hardware)

    ┌─────────────────────────────────────────────────────────────────┐
    │                  llm-d Gateway API Layer                        │
    └─────────────────────────────────────────────────────────────────┘

    ┌──────────────────────┐
    │  Envoy Gateway       │  (kgateway)
    │  (Gateway API v1)    │  Port: 8000
    └────┬─────────────────┘
         │ HTTPRoute (path-based)
         ├─ /llmd/micro  → fluxibri-micro:8000
         ├─ /llmd/small  → fluxibri-small:8001
         └─ /llmd/big    → fluxibri-big:8002

    ┌─────────────────────────────────────────────────────────────────┐
    │               llm-d InferencePools (vLLM)                       │
    └─────────────────────────────────────────────────────────────────┘

    ┌─────────────────────────┐  ┌─────────────────────────┐
    │  Micro Tier (2 replicas)│  │ Small Tier (2 replicas) │
    │  TinyLlama 1.1B         │  │ Phi-3.5 Mini 3.8B       │
    │  CPU-only               │  │ CPU/GPU hybrid          │
    │  2-4s latency           │  │ 15-26s latency          │
    │  Math, quick facts      │  │ Reasoning, code gen     │
    └─────────────────────────┘  └─────────────────────────┘

    ┌─────────────────────────┐
    │  Big Tier (1 replica)   │
    │  Mistral 7B Instruct    │
    │  GPU-required           │
    │  30-60s latency         │
    │  Complex reasoning      │
    └─────────────────────────┘

------------------------------------------------------------------------

# # Configuration Highlights

# ## Micro Tier (CPU-Optimized)

``` yaml
modelUri: "hf://TinyLlama/TinyLlama-1.1B-Chat-v1.0"
replicas: 2
cpuOnly: true
maxModelLen: 2048
resources:
  requests:
    cpu: "2000m"
    memory: "4Gi"
  limits:
    cpu: "4000m"
    memory: "6Gi"
```

# ## Small Tier (CPU/GPU Hybrid)

``` yaml
modelUri: "hf://microsoft/Phi-3.5-mini-instruct"
replicas: 2
gpuEnabled: false  # Auto-detect
maxModelLen: 4096
enablePrefixCaching: true
resources:
  requests:
    cpu: "4000m"
    memory: "8Gi"
    gpu: "0"  # Optional
  limits:
    cpu: "8000m"
    memory: "12Gi"
    gpu: "1"  # Max 1 GPU
```

# ## Big Tier (GPU-Required)

``` yaml
modelUri: "hf://mistralai/Mistral-7B-Instruct-v0.2"
replicas: 1
flashAttention: true
gpuMemoryUtilization: 0.85
maxModelLen: 8192
resources:
  requests:
    cpu: "4000m"
    memory: "16Gi"
    nvidia.com/gpu: "1"
  limits:
    cpu: "8000m"
    memory: "24Gi"
    nvidia.com/gpu: "1"
```

# ## Orchestrator Environment Variables

``` yaml
LLMD_ENABLED: "true"
LLMD_GATEWAY_HOST: "fluxibri-gateway.fluxibri.svc.cluster.local"
LLMD_GATEWAY_PORT: "8000"
LLMD_MICRO_ENDPOINT: "http://fluxibri-gateway.fluxibri.svc.cluster.local:8000/llmd/micro"
LLMD_SMALL_ENDPOINT: "http://fluxibri-gateway.fluxibri.svc.cluster.local:8000/llmd/small"
LLMD_BIG_ENDPOINT: "http://fluxibri-gateway.fluxibri.svc.cluster.local:8000/llmd/big"
```

------------------------------------------------------------------------

# # Testing Strategy

# ## Phase 3 Testing Plan (Orchestrator Wiring)

1.  **Unit tests** (2 hours):
    - Test `executeInferencePoolInference()` with mock Gateway
        endpoints
    - Verify tier selection logic (micro/small/big routing)
    - Test error handling (Gateway unavailable, 503 timeout)
2.  **Integration tests** (2 hours):
    - Deploy to kind cluster with llm-d enabled
    - Test simple query → micro tier routing
    - Test complex query → small/big tier routing
    - Verify cascade fallback (llm-d → HTTP backend)
3.  **Load tests** (1 hour):
    - Concurrent requests to each tier
    - Measure P50/P95/P99 latencies
    - Verify static replicas handle load (no autoscaling)

# ## Validation Checklist

-   [ ] Gateway API CRDs installed (v1.3.0)
-   [ ] Envoy Gateway (kgateway) running
-   [ ] HuggingFace token secret created
-   [ ] 3 InferencePools deployed (micro/small/big)
-   [ ] HTTPRoute accepted (Gateway programmed)
-   [ ] Orchestrator env vars set (LLMD\_\*\_ENDPOINT)
-   [ ] Direct vLLM inference works (curl to Gateway)
-   [ ] Fluxibri API routes to llm-d (tier selection logs)
-   [ ] Prometheus metrics scraped (PodMonitors)
-   [ ] Cascade fallback tested (llm-d failure → Ollama)

------------------------------------------------------------------------

# # Known Limitations & Future Work

# ## Current Limitations

1.  **No autoscaling**: Static replicas (2/2/1) only
    - **Impact**: May overload under burst traffic
    - **Mitigation**: Monitor queue length, manually scale if needed
    - **Future**: Add HPA in Phase 2 (after load testing)
2.  **CPU-only testing**: No GPU available in kind cluster
    - **Impact**: Big tier will be slow (CPU fallback)
    - **Mitigation**: Document GPU setup in guide
    - **Future**: Test on GKE with NVIDIA GPUs
3.  **No model caching**: emptyDir volumes for big tier
    - **Impact**: Re-download 14GB model on every pod restart
    - **Mitigation**: Set `persistence.enabled=true` in production
    - **Future**: PVC for model cache (50Gi)
4.  **Whisper not integrated**: Still uses standalone binary
    - **Impact**: Voice transcription not in llm-d
    - **Mitigation**: Continue using `WHISPER_BIN` for now
    - **Future**: Mid task (research Whisper.cpp in K8s)

# ## Phase 2 Enhancements (Future)

1.  **Autoscaling**:
    - Install Metrics Server
    - Add HPA per tier (min 1, max 3)
    - Target: 70% CPU utilization or custom metric (requests/sec)
2.  **GPU optimization**:
    - Enable FlashAttention-2 for big tier
    - Test chunked prefill (reduce TTFT)
    - Benchmark vLLM vs SGLang for structured output
3.  **Observability**:
    - Grafana dashboards (llm-d metrics)
    - Distributed tracing (OpenTelemetry)
    - Custom alerts (queue length, latency SLOs)
4.  **Production hardening**:
    - TLS for Gateway API (`secure: true`)
    - Network policies (isolate InferencePools)
    - Resource quotas per namespace
    - Pod disruption budgets (PDBs)

------------------------------------------------------------------------

# # Next Steps (Phase 3 - Immediate)

# ## Task: Wire Orchestrator to llm-d Endpoints

**Estimated Time**: 2 hours **Files to modify**:
`pkg/orchestrator/worker_cascade.go`

**Changes needed**:

1.  **Update `executeInferencePoolInference()`**:

    ``` go
    // Current: Uses kubeconfig to create InferencePool client
    // New: Use LLMD_*_ENDPOINT env vars directly (HTTP client)

    endpoint := os.Getenv("LLMD_MICRO_ENDPOINT")  // Example for micro tier
    resp, err := http.Post(endpoint + "/v1/chat/completions", ...)
    ```

2.  **Update tier routing logic**:

    ``` go
    switch tier {
    case "micro":
        endpoint = viper.GetString("LLMD_MICRO_ENDPOINT")
    case "small":
        endpoint = viper.GetString("LLMD_SMALL_ENDPOINT")
    case "big":
        endpoint = viper.GetString("LLMD_BIG_ENDPOINT")
    }
    ```

3.  **Add error handling**:

    - Gateway timeout (30s for micro, 60s for small/big)
    - 503 Service Unavailable → cascade to HTTP backend
    - Connection refused → disable llm-d, use Ollama only

4.  **Testing**:

    ``` bash
# Deploy to kind
    helm upgrade fluxibri . --set llmd.enabled=true

# Port-forward Gateway
    kubectl port-forward -n fluxibri svc/fluxibri-gateway 8000:8000 &

# Test via Fluxibri API
    curl -X POST http://localhost:8100/v1/chat/completions \
      -d '{"model":"auto","messages":[{"role":"user","content":"2+2?"}]}'

# Check logs for tier selection
    kubectl logs -n fluxibri -l app.kubernetes.io/component=orchestrator | grep LLM-D
    ```

**Success criteria**: - ✅ Orchestrator routes to llm-d Gateway
endpoints - ✅ Tier selection logic works (micro/small/big) - ✅ Error
handling tested (Gateway down → Ollama fallback) - ✅ Logs show
`[LLM-D_ROUTE]` and `[LLM-D_SUCCESS]` events

------------------------------------------------------------------------

# # Summary

**Completed** ✅: - Phase 1: Research & Design (2 hours) - Phase 2: Helm
Templates Creation (3 hours) - Phase 4: Documentation (1 hour)

**Total time**: 6 hours (on schedule for 6-8h estimate)

**Ready for** 🚀: - Phase 3: Orchestrator Wiring (2 hours remaining)

**Files delivered**: - 4 Helm templates (llmd-inferencepools,
llmd-httproute, llmd-hf-secret, values.yaml) - 1 integration guide
(LLM_D_Integration_Guide.md) - Configuration for 3 InferencePools
(micro/small/big) - Gateway API routing (kgateway + HTTPRoute)

**Architecture alignment**: - ✅ Hybrid: llm-d for CPU/GPU + Ollama for
special hardware - ✅ Envoy Gateway (kgateway) for routing - ✅ Static
replicas (2/2/1) for simplicity - ✅ Production-ready health probes and
metrics

**Next action**: Start Phase 3 (Orchestrator wiring) - ready to
implement!
