---
title: "Latency Logging Best Practices for Fluxibri"
updated: 2026-01-09
---

# Latency Logging Best Practices for Fluxibri

# # Overview

This guide documents best practices for adding latency logging to
Fluxibri's distributed AI inference system, based on OpenTelemetry, Go
context patterns, and distributed tracing research.

# # Research Foundation

**Sources:** - OpenTelemetry Go Instrumentation:
https://opentelemetry.io/docs/languages/go/instrumentation/ - Go Context
Patterns: https://go.dev/blog/context - Distributed Tracing Overview:
https://www.datadoghq.com/knowledge-center/distributed-tracing/

**Key Insights:** 1. **Structured Logging**: Use structured logs with
zap for machine-parseable timing data 2. **Context Propagation**: Pass
`context.Context` to track request lifetimes 3. **Distributed Tracing**:
OpenTelemetry spans provide cross-service latency analysis 4.
**Histograms \> Gauges**: Use Prometheus histograms for latency
percentiles (p50, p95, p99) 5. **Decentralized Logging**: Each service
logs locally, aggregate via OpenTelemetry Collector

# # Critical Timing Metrics

# ## 1. Model Loading Phase

``` go
// BEFORE: Model load happens silently
model, err := llmservice.NewFromEnv()

// AFTER: Add timing log
start := time.Now()
model, err := llmservice.NewFromEnv()
modelLoadDuration := time.Since(start)
logging.Logger.Sugar().Infow("⏱️ TIMING_MODEL_LOAD",
    "duration_ms", modelLoadDuration.Milliseconds(),
    "model_path", viper.GetString("MODEL_PATH"),
    "cache_hit", false, // TODO: detect cache hits
)
```

**Why:** Model loading is often the longest initialization phase (2-10
seconds). Distinguishing cache hits vs cold loads helps identify
infrastructure bottlenecks.

# ## 2. Time-to-First-Token (TTFT)

``` go
// BEFORE: No visibility into prompt processing time
err := l.Generate(ctx, prompt, opts, func(tok string) bool {
    builder.WriteString(tok)
    return true
})

// AFTER: Track TTFT explicitly
start := time.Now()
var ttft time.Duration
firstToken := true
err := l.Generate(ctx, prompt, opts, func(tok string) bool {
    if firstToken {
        ttft = time.Since(start)
        logging.Logger.Sugar().Infow("⏱️ TIMING_TTFT",
            "job_id", j.JobID,
            "ttft_ms", ttft.Milliseconds(),
            "prompt_tokens", promptTokenCount,
        )
        firstToken = false
    }
    builder.WriteString(tok)
    return true
})
```

**Why:** TTFT (Time-to-First-Token) is the most critical latency metric
for streaming inference. It includes: - Prompt tokenization (10-50ms) -
KV-cache initialization (50-200ms) - Prompt evaluation/prefill
(500-5000ms depending on length) - First token generation (50-200ms)

# ## 3. Token Generation Rate

``` go
// BEFORE: Only final rate logged
logging.Logger.Sugar().Infof("Generated %d tokens at %.2f tok/s", count, rate)

// AFTER: Track windowed rates
var tokenTimes []time.Time
err := l.Generate(ctx, prompt, opts, func(tok string) bool {
    tokenTimes = append(tokenTimes, time.Now())
    builder.WriteString(tok)

    // Log windowed rate every 10 tokens
    if len(tokenTimes)%10 == 0 && len(tokenTimes) >= 2 {
        window := tokenTimes[len(tokenTimes)-10:]
        duration := window[len(window)-1].Sub(window[0])
        rate := float64(len(window)-1) / duration.Seconds()
        logging.Logger.Sugar().Infow("⏱️ TIMING_TOKEN_RATE",
            "job_id", j.JobID,
            "tokens_emitted", len(tokenTimes),
            "window_rate_tps", rate,
        )
    }
    return true
})
```

**Why:** Token generation rate varies throughout inference (warmup,
steady-state, cooldown). Windowed measurements detect: - Cache pressure
(rate drops after N tokens) - Thermal throttling (rate drops
gradually) - Scheduler interference (sudden rate drops)

# ## 4. End-to-End Request Latency

``` go
// BEFORE: Only generation time tracked
timer := prometheus.NewTimer(metrics.JobDuration.WithLabelValues(workerName))
defer timer.ObserveDuration()

// AFTER: Break down total latency
type LatencyBreakdown struct {
    RedisDequeue    time.Duration
    ModelLoad       time.Duration
    PromptTokenize  time.Duration
    TTFT            time.Duration
    TokenGeneration time.Duration
    PostProcessing  time.Duration
    RedisPublish    time.Duration
    Total           time.Duration
}

breakdown := &LatencyBreakdown{}
start := time.Now()

// Dequeue
t := time.Now()
job, err := dequeueJob(ctx, rdb)
breakdown.RedisDequeue = time.Since(t)

// ... other phases ...

breakdown.Total = time.Since(start)
logging.Logger.Sugar().Infow("⏱️ TIMING_BREAKDOWN",
    "job_id", j.JobID,
    "redis_dequeue_ms", breakdown.RedisDequeue.Milliseconds(),
    "model_load_ms", breakdown.ModelLoad.Milliseconds(),
    "ttft_ms", breakdown.TTFT.Milliseconds(),
    "token_gen_ms", breakdown.TokenGeneration.Milliseconds(),
    "post_process_ms", breakdown.PostProcessing.Milliseconds(),
    "redis_publish_ms", breakdown.RedisPublish.Milliseconds(),
    "total_ms", breakdown.Total.Milliseconds(),
    "breakdown_pct", map[string]float64{
        "dequeue": float64(breakdown.RedisDequeue) / float64(breakdown.Total) * 100,
        "model": float64(breakdown.ModelLoad) / float64(breakdown.Total) * 100,
        "ttft": float64(breakdown.TTFT) / float64(breakdown.Total) * 100,
        "generation": float64(breakdown.TokenGeneration) / float64(breakdown.Total) * 100,
    },
)
```

**Why:** Percentage breakdown shows which phase dominates latency.
Example analysis: - 70% in TTFT → Optimize prompt batching or prefill
parallelism - 50% in RedisDequeue → Add more workers or optimize queue -
30% in ModelLoad → Improve model caching or use smaller models

# # Implementation Phases

# ## Phase 1: Low Hanging Fruits (This PR) ✅

**Goal:** Add timing logs without changing architecture

**Changes:** 1. Add TTFT logging in
`pkg/simpleworker/simpleworker.go:handleJob()` 2. Add model load timing
in `pkg/llm_service/llama_native.go:NewFromEnv()` 3. Add latency
breakdown to final job status log 4. Add windowed token rate logging
(every 10 tokens)

**Impact:** - Immediate visibility into bottlenecks - No code
restructuring required - \~200 lines of code added

**Example Output:**

    INFO ⏱️ TIMING_MODEL_LOAD duration_ms=2341 model_path=/models/phi-3.5-mini.gguf cache_hit=false
    INFO ⏱️ TIMING_TTFT job_id=abc123 ttft_ms=873 prompt_tokens=128
    INFO ⏱️ TIMING_TOKEN_RATE job_id=abc123 tokens_emitted=20 window_rate_tps=3.42
    INFO ⏱️ TIMING_BREAKDOWN job_id=abc123 ttft_ms=873 token_gen_ms=4521 total_ms=5394

# ## Phase 2: OpenTelemetry Integration (Future)

**Goal:** Add distributed tracing for cross-service analysis

**Changes:** 1. Initialize OpenTelemetry tracer in each service 2. Add
spans for major operations (prompt, generation, postprocess) 3.
Propagate trace context via gRPC metadata 4. Export traces to
Jaeger/Zipkin

**Impact:** - Cross-service latency waterfall views - Automatic
parent-child span relationships - Trace sampling for high-volume
production

**Example Span Structure:**

    orchestrator.handleRequest (15s total)
    ├─ orchestrator.validatePrompt (10ms)
    ├─ orchestrator.selectWorker (50ms)
    └─ worker.generate (14.9s)
       ├─ worker.tokenize (20ms)
       ├─ worker.prefill (800ms)
       └─ worker.decode (14.08s)
          ├─ worker.token[0] (50ms)
          ├─ worker.token[1] (48ms)
          └─ ...

# ## Phase 3: Prometheus Histograms (Future)

**Goal:** Enable percentile-based latency monitoring

**Changes:** 1. Add histogram metrics for each timing phase 2. Configure
buckets for LLM inference patterns (e.g., 100ms, 500ms, 1s, 5s, 10s) 3.
Create Grafana dashboards for p50/p95/p99 latency

**Impact:** - SLA compliance monitoring (e.g., p95 \< 10s) - Anomaly
detection (sudden p99 spike) - Capacity planning (sustained p50
increase)

**Example Metrics:**

``` prometheus
# HELP fluxibri_ttft_seconds Time-to-first-token latency
# TYPE fluxibri_ttft_seconds histogram
fluxibri_ttft_seconds_bucket{role="small",le="0.5"} 42
fluxibri_ttft_seconds_bucket{role="small",le="1.0"} 89
fluxibri_ttft_seconds_bucket{role="small",le="5.0"} 127
fluxibri_ttft_seconds_sum{role="small"} 243.5
fluxibri_ttft_seconds_count{role="small"} 150
```

# # Best Practices Summary

# ## DO ✅

1.  **Use structured logging** with consistent field names (e.g.,
    `duration_ms`, `job_id`)
2.  **Log timing at critical boundaries** (start/end of major phases)
3.  **Include context** (job_id, role, model) for filtering
4.  **Use milliseconds** for timing precision (avoid float seconds)
5.  **Add percentage breakdowns** for quick bottleneck identification
6.  **Log windowed rates** for token generation (detect variance)

# ## DON'T ❌

1.  **Don't log every token** (use sampling or windowing)
2.  **Don't compute metrics synchronously** (use defer or background
    goroutines)
3.  **Don't hardcode thresholds** (use config for "slow" thresholds)
4.  **Don't ignore context cancellation** (log why generation stopped)
5.  **Don't duplicate metrics** (choose logs OR metrics, not both for
    same data)

# # Validation

**After implementing Phase 1, verify:**

``` bash
# 1. Check logs contain timing fields
docker logs compose-worker_micro-1 | grep -E "TIMING_(MODEL_LOAD|TTFT|TOKEN_RATE|BREAKDOWN)"

# 2. Run test query
./fluxibri ask "Count to 10" --no-progress

# 3. Analyze log output
docker logs compose-worker_micro-1 --tail 100 | jq 'select(.msg | contains("TIMING"))'

# 4. Expected output: Should see 4+ timing logs per request
# - MODEL_LOAD (if cold start)
# - TTFT (always)
# - TOKEN_RATE (every 10 tokens)
# - BREAKDOWN (at end)
```

# # References

-   **OpenTelemetry Go Guide**:
    https://opentelemetry.io/docs/languages/go/instrumentation/
-   **Go Context Best Practices**: https://go.dev/blog/context
-   **Distributed Tracing Primer**:
    https://www.datadoghq.com/knowledge-center/distributed-tracing/
-   **Prometheus Histogram Guide**:
    https://prometheus.io/docs/practices/histograms/
-   **llama.cpp Performance Tips**:
    https://github.com/ggerganov/llama.cpp/discussions/4301

# # Next Steps

1.  ✅ Implement Phase 1 (Low Hanging Fruits) in this PR
2.  ⏳ Create Phase 2 tracking issue (OpenTelemetry integration)
3.  ⏳ Create Phase 3 tracking issue (Prometheus histograms)
4.  ⏳ Update `CHANGELOG.md` with timing improvements
5.  ⏳ Add timing metrics to
    `docs/4_explanation/architecture/Performance_Profile.md`
