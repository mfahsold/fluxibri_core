---
title: "Legacy E2E Testing Plan (llm-d Stack)"
summary: Preserves the original llm-d testing flow; see COMPLETE_SETUP_GUIDE.md for the current KubeAI validation steps.
updated: 2025-11-11
---

> **Legacy Notice (2025-11-11):** This plan documents the retired
> llm-d-based workflow. Use
> `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md#43-verify-kubeai-distributed-orchestration`
> plus `tests/integration/streaming_test.go` for the active KubeAI
> validation steps. Keep this file only for archaeology and debugging
> legacy deployments.

# End-to-End Testing: Distributed Inference

# # 🎯 Ziel

**Reale Tests** der llm-d Integration mit **echten Prompts** über: 1. 🖥️
**Terminal CLI** (`./fluxibri ask`) 2. 🌐 **OpenWebUI**
(Browser-Interface) 3. 📊 **Metrics Validation** (Prometheus/Logs)

**Was wir testen**: - ✅ Cascade Routing (micro → small → big bei
Fehlern) - ✅ Tier Selection (Query Complexity Classifier) - ✅
Streaming Performance (SSE Token-by-Token) - ✅ Error Handling
(429/502/503 Fallbacks) - ✅ Metrics Recording (Latency, Throughput,
Cascade Rate)

------------------------------------------------------------------------

# # 📋 Vorbereitung (Pre-Flight Checklist)

# ## 1. Stack Status Prüfen

``` bash
# Check if stack is running
docker compose -f deploy/compose/docker-compose.yml ps

# Should see:
# - orchestrator (healthy)
# - retriever (healthy)
# - redis (healthy)
# - ollama (healthy) - for TinyLlama (micro tier)
# - (optional) vllm containers for small/big tiers
```

# ## 2. llm-d Status Prüfen

``` bash
# Check llm-d is reachable
curl -s http://localhost:8080/v1/models | jq '.data[] | {id, object}'

# Expected output:
# {
# "id": "tinyllama-1.1b",
# "object": "model"
# }
# {
# "id": "mistral-7b",
# "object": "model"
# }
```

# ## 3. Orchestrator Konfiguration Verifizieren

``` bash
# Check environment variables
docker exec compose-orchestrator-1 env | grep -E "LLMD|TIER"

# Expected:
# LLMD_ENABLED=1
# LLMD_GATEWAY_HOST=localhost
# LLMD_GATEWAY_PORT=8080
# LLMD_TIER_MICRO_ENDPOINT=/v1/completions
# LLMD_TIER_SMALL_ENDPOINT=/v1/completions
# LLMD_TIER_BIG_ENDPOINT=/v1/completions
```

# ## 4. Baseline Metrics Snapshot

``` bash
# Capture baseline metrics before testing
curl -s http://localhost:9000/metrics | grep -E "llmd_|cascade_" > /tmp/baseline_metrics.txt

# Or via Prometheus (if running):
# Open http://localhost:9090/graph
# Query: llmd_stream_latency_seconds
```

------------------------------------------------------------------------

# # 🧪 Test Suite 1: Terminal CLI Tests

# ## Test 1.1: Einfacher Prompt (Micro Tier)

**Erwartung**: Sollte auf **TinyLlama 1.1B** (micro tier) routen

``` bash
# Simple query (low complexity)
./fluxibri ask "Was ist 2+2?"

# Expected behavior:
# ✅ Responds within 2-5 seconds
# ✅ Streams tokens in real-time
# ✅ Uses micro tier (tinyllama-1.1b)
# ✅ No cascade to higher tiers
```

**Verify Tier Selection**:

``` bash
# Check logs for tier decision
docker logs compose-orchestrator-1 2>&1 | grep -A5 "tier decision" | tail -20

# Expected log:
# [INFO] Tier decision: MICRO (score=0.15, reasons=[short_query, simple_keywords])
```

------------------------------------------------------------------------

# ## Test 1.2: Mittlerer Prompt (Small Tier)

**Erwartung**: Sollte auf **Mistral 7B** (small tier) routen

``` bash
# Medium complexity query
./fluxibri ask "Erkläre mir die Unterschiede zwischen funktionaler und objektorientierter Programmierung. Gib Beispiele in Python."

# Expected behavior:
# ✅ Responds within 5-10 seconds (ARM64 cold start ~69s first time)
# ✅ Uses small tier (mistral-7b)
# ✅ Higher quality response than micro tier
```

**Verify Tier Selection**:

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -A5 "tier decision" | tail -20

# Expected log:
# [INFO] Tier decision: SMALL (score=0.58, reasons=[medium_length, technical_terms])
```

------------------------------------------------------------------------

# ## Test 1.3: Komplexer Prompt (Big Tier)

**Erwartung**: Sollte auf **größtes Modell** (big tier) routen

``` bash
# Complex query (reasoning, multi-step)
./fluxibri ask "Analysiere die Vor- und Nachteile von Mikroservice-Architekturen im Vergleich zu Monolithen. Berücksichtige dabei Skalierbarkeit, Wartbarkeit, Deployment-Komplexität und Team-Organisation. Gib konkrete Empfehlungen für verschiedene Unternehmensgrößen."

# Expected behavior:
# ✅ Routes to big tier (if available)
# ✅ May take 15-30 seconds for complex reasoning
# ✅ High-quality, structured response
```

**Verify Tier Selection**:

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -A5 "tier decision" | tail -20

# Expected log:
# [INFO] Tier decision: BIG (score=0.89, reasons=[complex_reasoning, multi_step, long_query])
```

------------------------------------------------------------------------

# ## Test 1.4: Cascade Fallback Simulation

**Erwartung**: Micro tier fails → Cascade to small → Cascade to big

**Setup**: Temporarily disable micro tier

``` bash
# Option A: Stop Ollama container
docker compose -f deploy/compose/docker-compose.yml stop ollama

# Option B: Introduce artificial error in llm-d
# (Edit llm-d config to return 503 for micro tier)
```

**Test**:

``` bash
./fluxibri ask "Test cascade fallback"

# Expected behavior:
# ✅ Tries micro tier first → 503/Connection Refused
# ✅ Logs: "Micro tier unavailable, escalating to small"
# ✅ Tries small tier → Success
# ✅ Response comes from small tier (mistral-7b)
```

**Verify Cascade Metrics**:

``` bash
curl -s http://localhost:9000/metrics | grep cascade_escalations_total

# Expected:
# cascade_escalations_total{from_tier="micro",to_tier="small"} 1
```

**Cleanup**:

``` bash
# Restart Ollama
docker compose -f deploy/compose/docker-compose.yml start ollama
```

------------------------------------------------------------------------

# # 🌐 Test Suite 2: OpenWebUI Tests

# ## Setup OpenWebUI (wenn nicht bereits laufend)

``` bash
# Check if OpenWebUI is running
docker compose -f deploy/compose/docker-compose.yml ps open-webui

# If not running, start it
docker compose -f deploy/compose/docker-compose.yml up -d open-webui

# Access: http://localhost:3000
# Login: Create account on first visit
```

# ## Test 2.1: Interactive Chat Session

**Ziel**: Multi-turn conversation mit Tier-Switching

**Steps**: 1. Open http://localhost:3000 2. Start new chat 3. Send
messages in sequence:

**Message 1** (Simple - Micro Tier):

    Hallo! Was kannst du für mich tun?

*Expected: Fast response from micro tier*

**Message 2** (Medium - Small Tier):

    Kannst du mir helfen, einen Python-Decorator zu schreiben, der die Ausführungszeit einer Funktion misst?

*Expected: Tier escalation to small, code example*

**Message 3** (Complex - Big Tier):

    Jetzt erweitere das zu einem vollständigen Performance-Monitoring-System mit folgenden Features:
    - Automatische Profiling-Daten Sammlung
    - Histogram-basierte Latency-Verteilung
    - Integration mit Prometheus
    - Decorator sollte asynchrone Funktionen unterstützen
    - Explain the implementation step by step

*Expected: Tier escalation to big, detailed explanation*

**Verify in Logs**:

``` bash
# Watch tier decisions in real-time
docker logs -f compose-orchestrator-1 2>&1 | grep -E "tier decision|cascade"
```

------------------------------------------------------------------------

# ## Test 2.2: Streaming Visualization

**Ziel**: Sichtbare Token-by-Token Streaming

**Steps**: 1. In OpenWebUI, send a long-form request:

    Schreibe eine detaillierte Schritt-für-Schritt-Anleitung für die Einrichtung eines Kubernetes-Clusters auf Raspberry Pi. Beginne mit den Hardware-Anforderungen und gehe bis zur Deployment-Phase.

2.  **Observe**:
    - ✅ Tokens appear **progressively** (not all at once)
    - ✅ Response starts within 1-3 seconds (TTFT - Time To First
        Token)
    - ✅ Smooth streaming (no long pauses mid-response)

**Measure Streaming Performance**:

``` bash
# Check streaming latency metrics
curl -s http://localhost:9000/metrics | grep llmd_stream_latency_seconds

# Expected (example):
# llmd_stream_latency_seconds_bucket{tier="small",le="1"} 0
# llmd_stream_latency_seconds_bucket{tier="small",le="5"} 12
# llmd_stream_latency_seconds_bucket{tier="small",le="15"} 45
# llmd_stream_latency_seconds_sum{tier="small"} 127.3
# llmd_stream_latency_seconds_count{tier="small"} 45
```

------------------------------------------------------------------------

# ## Test 2.3: Error Recovery in UI

**Ziel**: UI zeigt saubere Fehler statt Crashes

**Setup**: Introduce temporary error

``` bash
# Stop llm-d gateway temporarily
docker compose -f deploy/compose/docker-compose.yml stop ollama
```

**Test**: 1. In OpenWebUI, send message:

    Test error handling

2.  **Expected Behavior**:
    - ✅ UI shows error message (not crash/blank screen)
    - ✅ Error message is user-friendly (e.g., "Service temporarily
        unavailable")
    - ✅ Can retry after service restart

**Cleanup**:

``` bash
docker compose -f deploy/compose/docker-compose.yml start ollama
```

------------------------------------------------------------------------

# # 📊 Test Suite 3: Metrics Validation

# ## Test 3.1: Cascade Metrics

**Ziel**: Verify cascade events are recorded

``` bash
# Query cascade metrics
curl -s http://localhost:9000/metrics | grep -E "cascade_attempts|cascade_escalations|cascade_completions"

# Expected metrics:
# cascade_attempts_total{initial_tier="micro"} 50
# cascade_escalations_total{from_tier="micro",to_tier="small"} 5
# cascade_completions_total{final_tier="small"} 45
```

**Interpretation**: - `cascade_attempts_total`: Total queries that
entered cascade logic - `cascade_escalations_total`: How many times we
had to escalate tiers - `cascade_completions_total`: Successful
completions per tier

**Health Check**: - ✅ **Escalation rate \< 20%** → Tier selection
working well - ⚠️ **Escalation rate 20-50%** → Tier classifier needs
tuning - ❌ **Escalation rate \> 50%** → Major issue, investigate query
complexity scoring

------------------------------------------------------------------------

# ## Test 3.2: Streaming Performance Metrics

**Ziel**: Latency distribution analysis

``` bash
# Query streaming latency histogram
curl -s http://localhost:9000/metrics | grep llmd_stream_latency_seconds_bucket

# Analyze P50, P95, P99 latencies
```

**Manual P95 Calculation**:

``` python
# Copy bucket data to Python
import json

buckets = [
    (1, 5),   # 5 requests completed in <1s
    (5, 45),  # 45 requests in <5s
    (15, 90), # 90 requests in <15s
    (30, 95), # 95 requests in <30s
]

total_requests = 95
p95_index = int(0.95 * total_requests)  # 90

# P95 = 15s (90th request fell in <15s bucket)
```

**Health Targets**: - ✅ **P50 \< 5s** → Good user experience - ✅ **P95
\< 15s** → Acceptable for most queries - ⚠️ **P95 \> 15s but \< 69s** →
Warm requests OK, cold starts need work - ❌ **P95 \> 69s** → ARM64 cold
start issue or timeout problem

------------------------------------------------------------------------

# ## Test 3.3: Throughput Metrics

**Ziel**: Tokens per second validation

``` bash
# Query token throughput
curl -s http://localhost:9000/metrics | grep llmd_stream_tokens_total

# Example output:
# llmd_stream_tokens_total{tier="micro"} 15420
# llmd_stream_tokens_total{tier="small"} 8930
# llmd_stream_tokens_total{tier="big"} 1250
```

**Calculate Average Tokens/Request**:

``` bash
# Get total requests
REQUESTS=$(curl -s http://localhost:9000/metrics | grep 'cascade_attempts_total{initial_tier="micro"}' | awk '{print $2}')

# Get total tokens (micro tier)
TOKENS=$(curl -s http://localhost:9000/metrics | grep 'llmd_stream_tokens_total{tier="micro"}' | awk '{print $2}')

# Average
echo "Average tokens/request: $(($TOKENS / $REQUESTS))"
```

**Health Targets**: - ✅ **50-200 tokens/request** → Typical chat
responses - ⚠️ **200-500 tokens/request** → Long-form content (expected
for big tier) - ❌ **\> 1000 tokens/request** → Potential infinite loop
or runaway generation

------------------------------------------------------------------------

# # 🐛 Troubleshooting Guide

# ## Problem 1: "Connection refused" to llm-d

**Symptom**:

    Error: dial tcp 127.0.0.1:8080: connect: connection refused

**Diagnosis**:

``` bash
# Check llm-d gateway is running
curl -s http://localhost:8080/v1/models

# Check Ollama backend
docker logs compose-ollama-1 --tail 50
```

**Fix**:

``` bash
# Restart Ollama
docker compose -f deploy/compose/docker-compose.yml restart ollama

# Or rebuild if image issue
docker compose -f deploy/compose/docker-compose.yml build ollama
docker compose -f deploy/compose/docker-compose.yml up -d ollama
```

------------------------------------------------------------------------

# ## Problem 2: Cascade Always Escalates (Tier Selection Issue)

**Symptom**: Even simple queries go to big tier

**Diagnosis**:

``` bash
# Check query complexity classifier logs
docker logs compose-orchestrator-1 2>&1 | grep "query complexity" | tail -20

# Look for classifier scores
# Expected: Simple queries get score <0.3
```

**Fix**:

``` bash
# Review classifier logic
cat pkg/orchestrator/query_complexity.go

# Adjust thresholds if needed (in .env.local):
echo "TIER_COMPLEXITY_THRESHOLD_SIMPLE=0.3" >> .env.local
echo "TIER_COMPLEXITY_THRESHOLD_MEDIUM=0.6" >> .env.local

# Rebuild orchestrator
./scripts/quickstart.sh --build-only
docker compose -f deploy/compose/docker-compose.yml restart orchestrator
```

------------------------------------------------------------------------

# ## Problem 3: Streaming Stalls Mid-Response

**Symptom**: Response starts, then hangs for 30+ seconds

**Diagnosis**:

``` bash
# Check for timeout issues
docker logs compose-orchestrator-1 2>&1 | grep -E "timeout|deadline exceeded"

# Check llm-d backend health
curl -s http://localhost:8080/health
```

**Fix**:

``` bash
# Increase streaming timeout (in .env.local)
echo "LLMD_STREAM_TIMEOUT=120s" >> .env.local

# Restart orchestrator
docker compose -f deploy/compose/docker-compose.yml restart orchestrator
```

------------------------------------------------------------------------

# ## Problem 4: No Metrics Visible

**Symptom**: `curl http://localhost:9000/metrics` returns 404

**Diagnosis**:

``` bash
# Check metrics endpoint is exposed
docker exec compose-orchestrator-1 netstat -tlnp | grep 9000

# Check metrics are being recorded
docker logs compose-orchestrator-1 2>&1 | grep -i metric
```

**Fix**:

``` bash
# Verify METRICS_ENABLED in .env
grep METRICS_ENABLED .env .env.local

# Should be:
# METRICS_ENABLED=1

# Restart orchestrator
docker compose -f deploy/compose/docker-compose.yml restart orchestrator
```

------------------------------------------------------------------------

# # 📝 Test Results Template

**Kopiere dieses Template** und fülle es während des Testens aus:

``` markdown
# E2E Test Results - [DATE]

# # Environment
- Fluxibri Version: [git rev-parse --short HEAD]
- llm-d Backend: Ollama / vLLM / SGLang
- Models Available: TinyLlama 1.1B (micro), Mistral 7B (small), [big tier if available]

# # Test Suite 1: CLI Tests
- [ ] Test 1.1: Simple prompt (micro tier) - PASS/FAIL
  - Response time: [X seconds]
  - Tier used: [micro/small/big]
  - Notes: [observations]

- [ ] Test 1.2: Medium prompt (small tier) - PASS/FAIL
  - Response time: [X seconds]
  - Tier used: [micro/small/big]
  - Notes: [observations]

- [ ] Test 1.3: Complex prompt (big tier) - PASS/FAIL
  - Response time: [X seconds]
  - Tier used: [micro/small/big]
  - Notes: [observations]

- [ ] Test 1.4: Cascade fallback - PASS/FAIL
  - Escalations observed: [X]
  - Final tier: [micro/small/big]
  - Notes: [observations]

# # Test Suite 2: OpenWebUI Tests
- [ ] Test 2.1: Multi-turn conversation - PASS/FAIL
  - Tier switches observed: [X]
  - User experience: [Good/OK/Poor]
  - Notes: [observations]

- [ ] Test 2.2: Streaming visualization - PASS/FAIL
  - TTFT (Time To First Token): [X seconds]
  - Streaming smooth: [Yes/No]
  - Notes: [observations]

- [ ] Test 2.3: Error recovery - PASS/FAIL
  - Error message shown: [Yes/No]
  - Recovery possible: [Yes/No]
  - Notes: [observations]

# # Test Suite 3: Metrics Validation
- [ ] Test 3.1: Cascade metrics - PASS/FAIL
  - Escalation rate: [X%]
  - Health status: [Good/Warning/Critical]
  - Notes: [observations]

- [ ] Test 3.2: Streaming performance - PASS/FAIL
  - P50 latency: [X seconds]
  - P95 latency: [X seconds]
  - Health status: [Good/Warning/Critical]
  - Notes: [observations]

- [ ] Test 3.3: Throughput metrics - PASS/FAIL
  - Avg tokens/request: [X]
  - Health status: [Good/Warning/Critical]
  - Notes: [observations]

# # Issues Found
1. [Issue description]
   - Severity: [Low/Medium/High/Critical]
   - Reproduction steps: [steps]
   - Workaround: [if known]

2. [Issue description]
   ...

# # Recommendations
- [What worked well]
- [What needs improvement]
- [Next steps]
```

------------------------------------------------------------------------

# # 🚀 Nächste Schritte nach E2E Tests

**Wenn Tests PASS**: 1. ✅ Document baseline metrics (für Performance
Regression Tests) 2. ✅ Create Performance SLA document (P95 \< 15s,
Escalation \< 20%) 3. ✅ Move to Phase 3 Task #2 (ProgressTracker
timeouts)

**Wenn Tests FAIL**: 1. 🐛 Triage failures (Critical vs Nice-to-Have) 2.
🔧 Fix critical issues first 3. 📋 Document known issues for later 4. 🔄
Re-test after fixes

**Wenn Tests teilweise PASS**: 1. 📊 Analyze which scenarios work vs
fail 2. 🎯 Prioritize fixes based on user impact 3. 🚀 Ship working
features, iterate on rest

------------------------------------------------------------------------

**Bereit für die Tests?** 🎯

1.  Stack starten: `./fluxibri up`
2.  Dieses Guide öffnen:
    `docs/how-to/testing/E2E_DISTRIBUTED_INFERENCE_TESTING.md`
3.  Test für Test durchgehen
4.  Ergebnisse dokumentieren

**Viel Erfolg!** 🚀
