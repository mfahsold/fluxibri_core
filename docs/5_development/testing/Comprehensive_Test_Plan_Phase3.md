# Comprehensive Test Plan - Phase 3 Metrics & Quality Validation

# # Overview

This document provides a complete testing strategy for validating the
Phase 3 metrics infrastructure, retrieval quality improvements, and web
research component. The plan covers automated tests, benchmarks,
integration tests, and manual/scripted validation.

**Test Execution Order**: 1. **Automated Unit Tests** (fast, no external
dependencies) 2. **Automated Benchmarks** (performance regression
detection) 3. **Integration Tests** (stack-level validation) 4.
**Manual/Scripted Prompts** (end-to-end user experience)

------------------------------------------------------------------------

# # 1. Automated Unit Tests

# ## 1.1 Quick Tests (No CGO, \~2-5 minutes)

**Purpose**: Fast feedback loop for library code without llama.cpp
dependencies.

**Command**:

``` bash
make test-quick
```

**Packages Covered**: - `./pkg/config` - Configuration management (Viper
integration) - `./pkg/orchestrator` - Core orchestration logic,
metrics - `./pkg/metrics` - Prometheus metrics foundation -
`./pkg/session` - Session management, sharded store -
`./pkg/discovery` - Service discovery - `./pkg/webresearch` - Web
research types and interfaces - `./tests` - Integration test helpers

**Expected Output**:

    ok      github.com/mfahsold/fluxibri_core/pkg/config          0.523s
    ok      github.com/mfahsold/fluxibri_core/pkg/orchestrator    2.145s
    ok      github.com/mfahsold/fluxibri_core/pkg/metrics         0.687s
    ...

**Pass Criteria**: - All tests pass (exit code 0) - No data races
detected - Execution time \<5 minutes - Coverage ≥70% for core packages

------------------------------------------------------------------------

# ## 1.2 CGO Tests (With llama.cpp, \~5-10 minutes)

**Purpose**: Validate CGO-gated code paths (llama.cpp integration).

**Command**:

``` bash
make test-quick-cgo
# OR manually:
CGO_ENABLED=1 go test -tags llama ./pkg/simpleworker ./cmd/worker_small ./cmd/worker_micro
```

**Packages Covered**: - `./pkg/simpleworker` - Worker implementation
with llama.cpp - `./cmd/worker_small` - Small tier worker -
`./cmd/worker_micro` - Micro tier worker

**Expected Output**:

    ok      github.com/mfahsold/fluxibri_core/pkg/simpleworker    3.456s
    ok      github.com/mfahsold/fluxibri_core/cmd/worker_small    2.123s
    ok      github.com/mfahsold/fluxibri_core/cmd/worker_micro    1.987s

**Pass Criteria**: - All CGO tests pass - llama.cpp model loading
succeeds (if model available) - No memory leaks detected

------------------------------------------------------------------------

# ## 1.3 Latent Reasoner Tests (Integration tag)

**Purpose**: Validate latent reasoning quality improvements.

**Command**:

``` bash
go test ./tests/latentreasoner -tags=integration,latentreasoner -v
```

**Test Cases**: - Latent steering vector application - Quality
improvement validation - Cascade tier selection

**Expected Output**:

    === RUN   TestLatentReasoningQuality
    --- PASS: TestLatentReasoningQuality (1.23s)
    === RUN   TestLatentSteeringVector
    --- PASS: TestLatentSteeringVector (0.45s)
    PASS
    ok      github.com/mfahsold/fluxibri_core/tests/latentreasoner  1.680s

**Pass Criteria**: - Latent reasoning improves answer quality
(measurable metric) - Steering vector loads successfully - No
performance regression (latency \<200ms overhead)

------------------------------------------------------------------------

# # 2. Automated Benchmarks

# ## 2.1 Metrics Benchmarks (Performance Targets)

**Purpose**: Validate metrics overhead stays \<0.1% of request latency.

**Command**:

``` bash
go test -bench=. -benchmem ./pkg/metrics/
```

**Key Benchmarks**:

  ----------------------------------------------------------------------------------------------
  Benchmark                                    Target          Current           Status
  -------------------------------------------- --------------- ----------------- ---------------
  `BenchmarkEndToEndInstrumentation`           \>2M ops/sec    2.4M ops/sec      ✅ Pass

  `BenchmarkHighCardinalityProtection`         Cardinality     1.3%              ✅ Pass
                                               \<2%                              

  `BenchmarkProductionLoadSimulation`          \<1µs latency   905ns             ✅ Pass

  `BenchmarkCardinalityExplosionProtection`    \>20M ops/sec   30.5M ops/sec     ✅ Pass

  `BenchmarkMultiNodeConcurrentLoad`           \>4M ops/sec    4.7M ops/sec      ✅ Pass

  `BenchmarkRetrievalQualityMetricsOverhead`   \<1µs latency   873ns             ✅ Pass

  `BenchmarkMetricsGather`                     \>4K            4.8K scrapes/sec  ✅ Pass
                                               scrapes/sec                       
  ----------------------------------------------------------------------------------------------

**Expected Output**:

    BenchmarkEndToEndInstrumentation-8              2422614               497 ns/op
    BenchmarkHighCardinalityProtection-8            2186544               547 ns/op
    ...
    PASS
    ok      github.com/mfahsold/fluxibri_core/pkg/metrics   12.345s

**Pass Criteria**: - All benchmarks meet target performance - No
regression vs baseline (±5% tolerance) - Memory allocations stable (\<10
allocs/op)

------------------------------------------------------------------------

# ## 2.2 Warp-Core Benchmarks (Retrieval Performance)

**Purpose**: Validate Warp-Core query performance and recall quality.

**Command**:

``` bash
go test -bench=BenchmarkWarp -benchmem ./tests/
```

**Key Benchmarks**: - `BenchmarkWarpInsert` - Insertion throughput
(target: \>1K docs/sec) - `BenchmarkWarpQuery` - Query latency (target:
\<10ms p95) - `BenchmarkWarpSIFT1M` - SIFT1M dataset recall (target:
Recall@10 ≥85%)

**Expected Output**:

    BenchmarkWarpInsert-8           1234    897456 ns/op    1115 docs/sec
    BenchmarkWarpQuery-8           15678      7654 ns/op    <10ms p95
    BenchmarkWarpSIFT1M_Optimized-8   100  12345678 ns/op  Recall@10: 87.3%

**Pass Criteria**: - Insertion: \>1K docs/sec - Query latency: \<10ms
p95 - Recall@10: ≥85% (BEIR/MS MARCO datasets)

------------------------------------------------------------------------

# ## 2.3 Latent Reasoner Benchmarks

**Purpose**: Validate latent reasoning performance overhead.

**Command**:

``` bash
go test -bench=BenchmarkONNXRuntime -benchmem ./pkg/latent/
```

**Key Benchmarks**: - `BenchmarkONNXRuntime` - ONNX inference latency
(target: \<100ms) - `BenchmarkPerceiverLite` - Perceiver model
throughput - `BenchmarkONNXRuntimeParallel` - Concurrent inference

**Expected Output**:

    BenchmarkONNXRuntime-8                 100    89456 ns/op    <100ms
    BenchmarkPerceiverLite-8               50    145678 ns/op   ~150ms
    BenchmarkONNXRuntimeParallel-8        200    67890 ns/op    <70ms

**Pass Criteria**: - ONNX inference: \<100ms per request - Parallel
throughput: \>10 req/sec - No memory leaks (stable allocations)

------------------------------------------------------------------------

# # 3. Integration Tests

# ## 3.1 Stack Integration Test (End-to-End)

**Purpose**: Validate full stack startup, health checks, and basic
inference.

**Command**:

``` bash
./scripts/tests/run_integration.sh
```

**Test Flow**: 1. **Stack Startup**: - Start Redis (Docker or
miniredis) - Start Orchestrator (gRPC port 9000) - Start Retriever (gRPC
port 9001) - Start Workers (micro, small tiers) - Start API Server (HTTP
port 8100)

2.  **Health Checks**:
    - Redis PING → PONG
    - Orchestrator gRPC health → SERVING
    - Retriever gRPC health → SERVING
    - Workers registered in Redis (`fluxibri:nodes:*`)
    - API Server HTTP /health → 200 OK
3.  **Inference Tests**:
    - Simple query: `"What is 2+2?"` → Expected: "4"
    - Math query (Self-RAG skip): `"Calculate 7*8"` → Expected: "56"
    - Retrieval query: `"What is latent reasoning?"` → Expected:
        Warp-Core docs used
    - Web research query: `"Latest AI news 2025"` → Expected: Web
        snippets included
4.  **Metrics Validation**:
    - Prometheus `/metrics` endpoint accessible
    - `orchestrator_query_type_total{type="math"}` incremented
    - `retrieval_docs_returned{source="warp_core"}` recorded
    - `reranking_duration_seconds{provider="overlap"}` observed

**Expected Output**:

    ✅ Redis health check passed
    ✅ Orchestrator gRPC health check passed
    ✅ Retriever gRPC health check passed
    ✅ Worker micro registered in Redis
    ✅ API Server HTTP health check passed
    ✅ Simple query test passed (2+2=4)
    ✅ Math query test passed (Self-RAG skip)
    ✅ Retrieval query test passed (Warp-Core docs used)
    ✅ Web research query test passed (snippets found)
    ✅ Metrics endpoint validation passed
    All integration tests passed! ✅

**Pass Criteria**: - All health checks pass - All inference tests pass
with expected answers - Metrics recorded correctly - No error logs
(except expected warnings) - Total execution time \<2 minutes

------------------------------------------------------------------------

# ## 3.2 Multi-Backend Integration Test

**Purpose**: Validate backend selector and multi-backend inference.

**Command**:

``` bash
./scripts/tests/run_multibackend_integration.sh
```

**Test Cases**: - llama.cpp backend (baseline, CPU/Vulkan/OpenCL) -
Backend selection based on query complexity - Fallback on backend
failure

**Expected Output**:

    ✅ llama.cpp backend initialized (Vulkan enabled)
    ✅ Backend selection: complexity=0.3 → micro tier (llama.cpp)
    ✅ Backend selection: complexity=0.8 → small tier (llama.cpp)
    ✅ Fallback test: backend failure → retry with micro tier
    All multi-backend tests passed! ✅

**Pass Criteria**: - All backends initialize successfully - Query
routing matches complexity - Fallback works on failures

------------------------------------------------------------------------

# ## 3.3 Chaos Testing (Redis Bounce)

**Purpose**: Validate Redis failover and session persistence.

**Command**:

``` bash
./scripts/tests/chaos_redis_bounce.sh
```

**Test Flow**: 1. Start stack with Redis 2. Send query → Store session
3. Stop Redis (simulate crash) 4. Start Redis (simulate recovery) 5.
Resume session → Expect continuation

**Expected Output**:

    ✅ Session created: session_123
    ✅ Redis stopped (simulating crash)
    ⚠️  Redis connection lost (expected)
    ✅ Redis restarted
    ✅ Session resumed: session_123
    ✅ Chaos test passed - session persistence works

**Pass Criteria**: - Session resumes after Redis restart - No data loss
(session history intact) - Graceful degradation during outage

------------------------------------------------------------------------

# # 4. Manual/Scripted Prompting

# ## 4.1 Basic Inference (No Streaming)

**Purpose**: Validate basic query-answer flow.

**Commands**:

``` bash
# 1. Simple math (Self-RAG skip expected)
./fluxibri ask "What is 15 + 27?"

# Expected output:
# 15 + 27 = 42

# 2. Factual query (Warp-Core retrieval expected)
./fluxibri ask "What is latent reasoning?"

# Expected output:
# Latent reasoning is a technique that compresses token sequences into dense vectors...
# Sources: [warp_core:doc_latent_001]

# 3. Web research query (Web snippets expected)
./fluxibri ask "What are the latest AI developments in October 2025?"

# Expected output:
# Recent AI developments include...
# Sources: [web:snippet_001: https://example.com/ai-news], [web:snippet_002: https://...]
```

**Validation Checks**: - ✅ Answer relevance (correct factual
information) - ✅ Source attribution (Warp-Core or web URLs displayed) -
✅ Latency (\<10s for simple queries, \<30s for web research) - ✅ No
errors in output

------------------------------------------------------------------------

# ## 4.2 Streaming Output

**Purpose**: Validate streaming token delivery and user experience.

**Commands**:

``` bash
# 1. Streaming via CLI (ask command with --stream flag)
./fluxibri ask --stream "Write a haiku about AI"

# Expected output (tokens arrive incrementally):
# Silent
# code
# flows
# 
# Patterns
# emerge
# from
# data
# 
# Wisdom
# blooms
# in
# bits

# 2. Streaming via API Server
./fluxibri api chat --stream "Explain quantum computing in simple terms"

# Expected output (SSE stream):
# data: {"content": "Quantum", "role": "assistant"}
# data: {"content": " computing", "role": "assistant"}
# data: {"content": " uses", "role": "assistant"}
# ...

# 3. Non-streaming (for comparison)
./fluxibri ask --no-progress "What is 7 * 8?"

# Expected output (single response):
# 7 * 8 = 56
```

**Validation Checks**: - ✅ Tokens arrive incrementally (not batched) -
✅ First token latency \<2s (TTFT) - ✅ Streaming throughput \>10
tokens/sec - ✅ No truncation or corruption - ✅ Graceful fallback on
non-TTY environments

------------------------------------------------------------------------

# ## 4.3 Web Research Inspection

**Purpose**: Validate web research component outcomes and transparency.

**Test Queries**:

``` bash
# 1. Web research with URL inspection
./fluxibri ask "What is the latest news on climate change?"

# Expected logs (structured logging):
# INFO  [PROMPT_WEBRESEARCH] webresearch augmentation successful
# query="What is the latest news on climate change?"
# provider="searxng"
# snippet_count=5
# source_urls=["https://example.com/climate-1", "https://example.com/climate-2", ...]
# source_titles=["Climate Report 2025", "UN Climate Summit", ...]
# snippet_scores=[0.92, 0.87, 0.81, 0.76, 0.71]
# snippet_lengths=[456, 389, 512, 423, 301]
# generated_at="2025-10-16T15:23:45Z"

# Expected answer sources:
# Sources: [web:snippet_001: https://example.com/climate-1], [web:snippet_002: https://example.com/climate-2]

# 2. Inspect Prometheus metrics
curl http://localhost:9090/metrics | grep retrieval_

# Expected metrics:
# retrieval_docs_returned{source="web_research",reranked="false"} 5
# retrieval_source_distribution{source="web_research"} 5
```

**Validation Checks**: - ✅ Web research health check passes
(SearxNG/Brave available) - ✅ Snippets retrieved (≥3 per query) - ✅
Source URLs displayed in answer - ✅ Snippet scores logged (quality
transparency) - ✅ Metrics recorded (retrieval_docs_returned,
retrieval_source_distribution) - ✅ No PII leakage in logs - ✅ No
errors on provider failure (graceful fallback)

**Advanced Inspection**:

``` bash
# 1. Check logs for detailed web research metadata
docker logs compose-orchestrator-1 | grep "webresearch augmentation successful"

# 2. Check Prometheus for web research metrics
curl -s http://localhost:9090/metrics | grep -E "retrieval_(docs_returned|source_distribution|empty_results)" | grep web_research

# 3. Test web research fallback (kill SearxNG, expect graceful degradation)
docker stop searxng
./fluxibri ask "What is the latest AI news?"
# Expected: Uses only Warp-Core docs, no web research (graceful degradation)
```

------------------------------------------------------------------------

# ## 4.4 Retrieval Quality Validation

**Purpose**: Validate retrieval precision, recall, and diversity.

**Test Queries**:

``` bash
# 1. High-precision query (expect exact match)
./fluxibri ask "What is the chemical formula for water?"

# Expected:
# H2O (or H₂O)
# Sources: [warp_core:chemistry_001] (high relevance score)

# 2. High-recall query (expect multiple relevant sources)
./fluxibri ask "Explain machine learning algorithms"

# Expected:
# Machine learning algorithms include supervised learning (classification, regression),
# unsupervised learning (clustering, dimensionality reduction), and reinforcement learning...
# Sources: [warp_core:ml_001], [warp_core:ml_002], [web:snippet_001: https://ml-tutorial.com]
# (≥3 diverse sources)

# 3. Multi-hop reasoning (expect latent reasoning + retrieval)
./fluxibri ask "If AI models improve 10% each year, what will be the improvement after 5 years?"

# Expected:
# Assuming 10% improvement per year compounds multiplicatively...
# After 5 years: (1.10)^5 = 1.61 or ~61% improvement
# (uses latent reasoning, may retrieve compound growth examples)
```

**Validation Checks**: - ✅ Precision@10 ≥70% (relevant docs in top
10) - ✅ Recall@10 ≥60% (finds most relevant docs) - ✅ Source diversity
(≥2 sources for multi-aspect queries) - ✅ Reranking improves top-1 in
20-30% of cases (check metrics)

------------------------------------------------------------------------

# # 5. Metrics Validation

# ## 5.1 Prometheus Endpoint Inspection

**Purpose**: Validate all metrics are exposed and recorded correctly.

**Commands**:

``` bash
# 1. Check orchestrator metrics endpoint
curl http://localhost:9090/metrics | grep orchestrator_

# Expected metrics (sample):
# orchestrator_query_type_total{type="math"} 12
# orchestrator_query_type_total{type="factual"} 8
# orchestrator_query_type_total{type="reasoning"} 5
# orchestrator_cascade_tier_used_total{tier="micro"} 10
# orchestrator_cascade_tier_used_total{tier="small"} 5

# 2. Check retrieval quality metrics
curl http://localhost:9090/metrics | grep retrieval_

# Expected metrics:
# retrieval_docs_returned{source="warp_core",reranked="false"} 42
# retrieval_docs_returned{source="web_research",reranked="false"} 18
# retrieval_empty_results_total{source="warp_core"} 0
# retrieval_source_distribution{source="warp_core"} 42
# retrieval_source_distribution{source="web_research"} 18

# 3. Check reranking metrics
curl http://localhost:9090/metrics | grep reranking_

# Expected metrics:
# reranking_duration_seconds_sum{provider="overlap"} 1.234
# reranking_duration_seconds_count{provider="overlap"} 25
# reranking_top1_changed_total 8
# reranking_position_delta_total{direction="improved"} 42
# reranking_position_delta_total{direction="degraded"} 15
# reranking_position_delta_total{direction="unchanged"} 23
```

**Validation Checks**: - ✅ All metrics increment correctly - ✅
Cardinality \<10K total time series (protection works) - ✅ No metric
name collisions - ✅ Labels consistent (no typos) - ✅ Histograms have
reasonable buckets

------------------------------------------------------------------------

# ## 5.2 Metrics Cardinality Validation

**Purpose**: Ensure cardinality explosion protection works.

**Commands**:

``` bash
# 1. Count total time series
curl -s http://localhost:9090/metrics | grep -c "^[a-z]"

# Expected: <10,000 time series (target: <5% of Prometheus default limit)

# 2. Check cardinality per metric
curl -s http://localhost:9090/metrics | awk '/^orchestrator_/ {print $1}' | sort | uniq -c | sort -rn | head

# Expected (sample):
# 25 orchestrator_query_type_total{type="math"}
# 18 orchestrator_query_type_total{type="factual"}
# 12 orchestrator_query_type_total{type="reasoning"}
# 10 orchestrator_cascade_tier_used_total{tier="micro"}
# 5 orchestrator_cascade_tier_used_total{tier="small"}
```

**Validation Checks**: - ✅ Total time series \<10K (well below 200K
Prometheus limit) - ✅ No unbounded cardinality (e.g., session_id as
label) - ✅ High-cardinality protection triggers (truncate to top 100)

------------------------------------------------------------------------

# # 6. Pre-Deployment Checklist

Before deploying Phase 3 changes, validate:

-   [ ] **All automated tests pass** (`make test`, `make test-quick`)
-   [ ] **All benchmarks meet targets** (metrics \<1µs, Warp-Core
    Recall@10 ≥85%)
-   [ ] **Integration tests pass** (stack startup, health checks,
    inference)
-   [ ] **Manual prompts validated** (basic, streaming, web research)
-   [ ] **Metrics exposed correctly** (Prometheus /metrics, cardinality
    \<10K)
-   [ ] **Web research inspection works** (logs show snippet details,
    URLs)
-   [ ] **Streaming output works** (tokens arrive incrementally, TTFT
    \<2s)
-   [ ] **No regressions** (performance, functionality, user experience)
-   [ ] **Documentation updated** (CHANGELOG.md, Architecture docs)
-   [ ] **Pre-commit hooks pass** (`make precommit`)

------------------------------------------------------------------------

# # 7. Known Issues & Workarounds

# ## 7.1 Web Research Provider Availability

**Issue**: SearxNG/Brave APIs may be unavailable in CI/CD environments.

**Workaround**: - Mock web research provider in tests
(`pkg/webresearch/mock.go`) - Set `WEB_RESEARCH_ENABLED=0` to disable
web research - Use cached responses for reproducible tests

# ## 7.2 Streaming in Non-TTY Environments

**Issue**: Streaming detection fails in CI/CD (no TTY).

**Workaround**: - Use `--stream` flag explicitly to force streaming -
Use `--no-progress` flag to disable streaming - Check `TERM` environment
variable

# ## 7.3 Redis Connection Flakiness

**Issue**: Redis connection may timeout in slow CI environments.

**Workaround**: - Increase `REDIS_DIAL_TIMEOUT` to 30s - Use `miniredis`
for fast in-memory tests - Add retry logic with exponential backoff

------------------------------------------------------------------------

# # 8. Test Execution Timeline

**Full test suite** (estimated times):

  ----------------------------------------------------------------------------------------------
  Phase             Duration              Command                                Notes
  ----------------- --------------------- -------------------------------------- ---------------
  **Quick tests**   2-5 min               `make test-quick`                      No CGO, core
                                                                                 packages

  **CGO tests**     5-10 min              `make test-quick-cgo`                  llama.cpp
                                                                                 integration

  **Benchmarks**    10-15 min             `go test -bench=.`                     Metrics, Warp,
                                                                                 Latent

  **Integration**   2-5 min               `./scripts/tests/run_integration.sh`   Full stack

  **Manual          5-10 min              (see section 4)                        User validation
  prompts**                                                                      

  **Total**         **24-45 min**         `make precommit && make test`          Full validation
  ----------------------------------------------------------------------------------------------

**Fast feedback loop** (for iterative development): 1. `make test-quick`
(\~2-5 min) 2. Manual prompt test (\~1 min) 3. Pre-commit hooks
(`make precommit`) (\~1 min) 4. **Total: \~4-7 minutes**

------------------------------------------------------------------------

# # 9. Success Criteria Summary

**Metrics Infrastructure**: - ✅ Overhead \<0.1% of request latency
(target: \<1µs) - ✅ Cardinality \<10K time series (5% of Prometheus
limit) - ✅ All 11 retrieval quality metrics exposed - ✅ No regression
in existing metrics

**Retrieval Quality**: - ✅ Precision@10 ≥70% (MS MARCO baseline) - ✅
Recall@10 ≥60% (BEIR baseline) - ✅ Source diversity ≥1.5 sources/query
average - ✅ Reranking improves top-1 in 20-30% of cases

**Web Research**: - ✅ Snippets retrieved (≥3 per query) - ✅ Source
URLs displayed in answers - ✅ Snippet scores logged (transparency) - ✅
Graceful fallback on provider failure

**Streaming Output**: - ✅ Tokens arrive incrementally (not batched) -
✅ First token latency (TTFT) \<2s - ✅ Throughput \>10 tokens/sec - ✅
Works in TTY and non-TTY environments

**Integration**: - ✅ Stack startup \<2 minutes - ✅ All health checks
pass - ✅ Inference tests pass (math, factual, web research) - ✅ No
error logs (except expected warnings)

------------------------------------------------------------------------

# # 10. References

**Architecture Documentation**: -
`docs/4_explanation/architecture/Retrieval_System_Architecture.md` -
Retrieval pipeline, Warp-Core, SPOFs -
`docs/7_archive/analysis/Retrieval_Quality_Analysis.md` - Quality
mechanisms, gaps, targets -
`docs/3_reference/benchmarks/Production_Benchmark_Results.md` - Benchmark
results, analysis

**Implementation Files**: - `pkg/metrics/prometheus.go` - Metrics
foundation (220 lines) - `pkg/orchestrator/retrieval_metrics.go` -
Retrieval quality metrics (280 lines, 11 metrics) -
`pkg/orchestrator/server.go` - Orchestration logic, web research
instrumentation - `pkg/webresearch/types.go` - Web research types and
interfaces

**Test Files**: - `pkg/metrics/integration_bench_test.go` - 7
production-scale benchmarks - `tests/latentreasoner/quality_test.go` -
Latent reasoning quality validation -
`scripts/tests/run_integration.sh` - Full stack integration test

**Research Papers**: - Self-RAG (arXiv:2310.11511) - Adaptive retrieval,
skip decision - Dense Passage Retrieval (arXiv:2004.04906) -
Precision@10 \>70% target - Cross-Encoder Reranking (arXiv:1911.04683) -
+10-15% quality improvement - BanaServe (arXiv:2510.13223) - Cache-aware
metrics, 29-69% latency reduction
