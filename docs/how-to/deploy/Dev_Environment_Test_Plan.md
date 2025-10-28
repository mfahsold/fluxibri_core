# Dev Environment Test Plan

**Objective**: Validate complete Fluxibri development environment with
all components: - ✅ Fluxibri Orchestrator (query routing, cascade
logic) - ✅ LocalAI backend (CPU/GPU inference) - ✅ Ollama backend
(lightweight models) - ✅ vLLM backend (GPU-accelerated, optional) - ✅
Open Web UI (ChatGPT-like interface) - ✅ Redis (state backbone, job
queue) - ✅ Retriever (Warp-Core vector search) - ✅ API Server
(OpenAI-compatible endpoints)

------------------------------------------------------------------------

# # Phase 1: Stack Startup Validation (5-10 minutes)

# ## 1.1 Check All Services Running

``` bash
# Verify all containers started
docker compose ps

# Expected output (all "Up" status):
# NAME                        STATUS
# fluxibri-redis-1            Up 2 minutes (healthy)
# fluxibri-localai-1          Up 2 minutes (healthy)
# fluxibri-ollama-1           Up 2 minutes (healthy)
# fluxibri-orchestrator-1     Up 1 minute (healthy)
# fluxibri-api_server-1       Up 1 minute (healthy)
# fluxibri-retriever-1        Up 1 minute (healthy)
# fluxibri-open-webui-1       Up 30 seconds (healthy)
# fluxibri-vllm-1             Up 2 minutes (healthy) [OPTIONAL - if GPU]
```

# ## 1.2 Check Service Logs for Errors

``` bash
# Check orchestrator started correctly
docker logs fluxibri-orchestrator-1 --tail=20 | grep -i "error\|fatal\|panic"
# Should show NO errors

# Check API server
docker logs fluxibri-api_server-1 --tail=20 | grep -i "listening"
# Should show: "API server listening on port 8100"

# Check Open Web UI
docker logs fluxibri-open-webui-1 --tail=20
# Should show: "Server started, listening on 0.0.0.0:3000"
```

# ## 1.3 Verify Service Connectivity

``` bash
# Test Redis
redis-cli -p 6379 ping
# Expected: PONG

# Test API Server
curl -s http://localhost:8100/health | jq
# Expected: {"status": "ok", "version": "bc04585a"}

# Test LocalAI
curl -s http://localhost:8080/v1/models | jq '.data[].id'
# Expected: List of models (mistral-7b, etc.)

# Test Ollama
curl -s http://localhost:11434/api/tags | jq '.models[].name'
# Expected: qwen2.5:0.5b

# Test vLLM (if enabled)
curl -s http://localhost:8000/v1/models | jq '.data[].id'
# Expected: meta-llama/Llama-3.1-8B-Instruct
```

------------------------------------------------------------------------

# # Phase 2: Open Web UI Testing (10-15 minutes)

# ## 2.1 Access Web Interface

``` bash
# Open browser
xdg-open http://localhost:3000  # Linux
# open http://localhost:3000    # macOS
# start http://localhost:3000   # Windows

# Login credentials (default):
# Username: admin
# Password: admin
```

# ## 2.2 Configure Fluxibri Connection

1.  **Settings** → **Connections** → **OpenAI Compatible**
2.  **Base URL**: `http://api_server:8100/v1` (for container) or
    `http://localhost:8100/v1` (if external)
3.  **API Key**: `local` (or leave empty)
4.  **Save Connection**

# ## 2.3 Test Simple Query

**Query**: "Hello, how are you?"

**Expected Behavior**: - Response within 5-30 seconds (first request
loads model) - Streaming response (tokens appear one by one) - No errors
in browser console - Orchestrator selects backend based on complexity

**Check orchestrator logs**:

``` bash
docker logs fluxibri-orchestrator-1 -f | grep -i "complexity\|backend\|route"
# Should show: "Query complexity: 0.25 (simple) → ollama"
```

# ## 2.4 Test Complex Query (Cascade)

**Query**: "Explain the difference between supervised learning,
unsupervised learning, and reinforcement learning in machine learning.
Provide examples for each."

**Expected Behavior**: - Higher complexity score (0.6-0.8) - May trigger
cascade: micro → small → big - Response uses context from Warp-Core (if
available) - Longer response time (30-90 seconds)

**Check logs**:

``` bash
docker logs fluxibri-orchestrator-1 -f | grep -i "cascade\|fallback"
# May show: "Cascade: micro → small (confidence boost)"
```

# ## 2.5 Test Streaming vs Non-Streaming

**Streaming Test** (default in Open Web UI): - Watch tokens appear in
real-time - Check browser Network tab for Server-Sent Events (SSE) -
Should see `text/event-stream` content type

**Non-Streaming Test** (via API):

``` bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mistral-7b",
    "messages": [{"role": "user", "content": "Count to 5"}],
    "stream": false
  }' | jq '.choices[0].message.content'
```

------------------------------------------------------------------------

# # Phase 3: API Direct Testing (10-15 minutes)

# ## 3.1 Test OpenAI-Compatible Endpoints

**List Models**:

``` bash
curl -s http://localhost:8100/v1/models | jq '.data[] | {id, object}'
# Expected: mistral-7b, qwen2.5, etc.
```

**Chat Completion**:

``` bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2.5:0.5b",
    "messages": [
      {"role": "system", "content": "You are a helpful assistant."},
      {"role": "user", "content": "What is 2+2?"}
    ],
    "max_tokens": 50
  }' | jq '.choices[0].message.content'

# Expected: "4" or "2+2 equals 4"
```

**Streaming Chat**:

``` bash
curl -N -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2.5:0.5b",
    "messages": [{"role": "user", "content": "Count from 1 to 10"}],
    "stream": true
  }'

# Expected: data: {"choices":[{"delta":{"content":"1"}}]}
# data: {"choices":[{"delta":{"content":","}}]}
# ... (streaming tokens)
# data: [DONE]
```

# ## 3.2 Test Error Handling (RFC 7807)

**Invalid JSON**:

``` bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{ invalid json' | jq

# Expected RFC 7807 Problem Details:
# {
# "type": "validation-error",
# "title": "Invalid request body",
# "status": 400,
# "detail": "invalid character...",
# "instance": "/v1/chat/completions"
# }
```

**Missing Required Fields**:

``` bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"test"}' | jq

# Expected: Error about missing "messages" field
```

------------------------------------------------------------------------

# # Phase 4: Backend Routing Validation (15-20 minutes)

# ## 4.1 Test Worker Tier Mappings

**Configuration** (from `.env.local`):

``` bash
WORKER_PICO_BACKEND=ollama
WORKER_MICRO_BACKEND=ollama
WORKER_SMALL_BACKEND=localai
WORKER_BIG_BACKEND=vllm  # or localai if no GPU
```

**Test Queries** (check orchestrator logs for backend selection):

``` bash
# Simple query → Ollama (micro tier)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen2.5:0.5b","messages":[{"role":"user","content":"Hi"}],"stream":false}' \
  | jq '.usage'

# Check logs
docker logs fluxibri-orchestrator-1 --tail=10 | grep -i "backend\|ollama"
# Expected: "Backend: ollama (qwen2.5:0.5b)"

# Complex query → LocalAI (small/big tier)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model":"mistral-7b",
    "messages":[{
      "role":"user",
      "content":"Explain quantum entanglement in detail with examples"
    }],
    "stream":false
  }' | jq '.usage'

# Check logs
docker logs fluxibri-orchestrator-1 --tail=10 | grep -i "backend\|localai"
# Expected: "Backend: localai (mistral-7b)" or "Cascade: micro→small"
```

# ## 4.2 Verify Cascade Behavior

**Trigger Cascade** (complex query that exceeds micro tier confidence):

``` bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model":"auto",
    "messages":[{
      "role":"user",
      "content":"Write a detailed technical architecture document for a distributed microservices system handling 1M requests/second"
    }],
    "stream":false
  }' | jq '.usage'

# Watch logs in real-time
docker logs fluxibri-orchestrator-1 -f | grep -i "cascade\|fallback\|confidence"

# Expected patterns:
# "Query complexity: 0.82 (complex)"
# "Cascade enabled, trying micro tier first"
# "Micro response confidence: 0.45 (below threshold 0.6)"
# "Cascading to small tier"
# "Small response confidence: 0.88 (accepted)"
```

------------------------------------------------------------------------

# # Phase 5: vLLM Backend Testing (Optional - GPU Required)

# ## 5.1 Verify vLLM Service Running

``` bash
# Check vLLM container
docker logs fluxibri-vllm-1 --tail=30

# Should show:
# "Initializing vLLM engine..."
# "Loaded model: meta-llama/Llama-3.1-8B-Instruct"
# "Serving on http://0.0.0.0:8000"
```

# ## 5.2 Test vLLM Directly

``` bash
# Test health
curl -s http://localhost:8000/v1/models | jq

# Chat completion
curl -X POST http://localhost:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "meta-llama/Llama-3.1-8B-Instruct",
    "messages": [{"role": "user", "content": "What is vLLM?"}],
    "max_tokens": 100
  }' | jq '.choices[0].message.content'
```

# ## 5.3 Test vLLM via Orchestrator

``` bash
# Force vLLM backend
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Backend-Preference: vllm" \
  -d '{
    "model": "meta-llama/Llama-3.1-8B-Instruct",
    "messages": [{"role": "user", "content": "Explain GPU acceleration"}],
    "stream": false
  }' | jq '.usage'

# Check orchestrator selected vLLM
docker logs fluxibri-orchestrator-1 --tail=10 | grep -i "vllm"
# Expected: "Backend: vllm (Llama-3.1-8B-Instruct)"
```

# ## 5.4 Benchmark vLLM vs LocalAI

``` bash
# LocalAI baseline (CPU)
time curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Backend-Preference: localai" \
  -d '{"model":"mistral-7b","messages":[{"role":"user","content":"Count to 100"}],"stream":false}' \
  -o /dev/null -s

# vLLM GPU-accelerated
time curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Backend-Preference: vllm" \
  -d '{"model":"meta-llama/Llama-3.1-8B-Instruct","messages":[{"role":"user","content":"Count to 100"}],"stream":false}' \
  -o /dev/null -s

# Expected: vLLM 3-10× faster than LocalAI CPU
```

------------------------------------------------------------------------

# # Phase 6: Integration Validation (10-15 minutes)

# ## 6.1 Test Redis Job Queue

``` bash
# List active jobs
redis-cli -p 6379 KEYS "fluxibri:jobs:*"

# Watch job queue in real-time
redis-cli -p 6379
> MONITOR
# (Shows all Redis commands - useful for debugging)
```

# ## 6.2 Test Service Registry

``` bash
# List registered nodes
redis-cli -p 6379 KEYS "fluxibri:nodes:*"

# Get node details
redis-cli -p 6379 HGETALL "fluxibri:nodes:orchestrator"
# Expected: host, port, status, last_heartbeat
```

# ## 6.3 Test Warp-Core Retrieval

``` bash
# Check if Warp-Core index exists
ls -lh context_builder/*.warp.gob

# Test retrieval (requires context_builder populated)
# (This is tested automatically when using Open Web UI with context)
```

------------------------------------------------------------------------

# # Phase 7: Performance Baseline (Optional)

# ## 7.1 First Request (Model Loading)

``` bash
# Restart LocalAI to clear cache
docker restart fluxibri-localai-1

# Time first request (includes model loading)
time curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"mistral-7b","messages":[{"role":"user","content":"Hi"}],"stream":false}' \
  -o /dev/null -s

# Expected: 30-60 seconds (model loading)
```

# ## 7.2 Cached Request

``` bash
# Second request (model already loaded)
time curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"mistral-7b","messages":[{"role":"user","content":"Hi"}],"stream":false}' \
  -o /dev/null -s

# Expected: <5 seconds
```

------------------------------------------------------------------------

# # Success Criteria

✅ **All services running** (docker compose ps shows "Up" + "healthy")
✅ **Open Web UI accessible** (http://localhost:3000) ✅ **API
responds** (http://localhost:8100/health returns OK) ✅ **Backend
routing works** (orchestrator selects correct backend based on
complexity) ✅ **Streaming works** (SSE in browser, tokens appear in
real-time) ✅ **Error handling works** (RFC 7807 Problem Details for
invalid requests) ✅ **Cascade logic works** (complex queries trigger
micro→small→big fallback) ✅ **vLLM integration works** (if GPU
available, faster than LocalAI)

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: Services don't start

``` bash
# Check logs
docker logs fluxibri-orchestrator-1 --tail=50

# Common causes:
# - Port conflict (change port in .env.local)
# - Out of memory (reduce GPU layers, use CPU backend)
# - Model download failed (check HF_TOKEN)
```

# ## Issue: Open Web UI can't connect to Fluxibri

``` bash
# Check API server logs
docker logs fluxibri-api_server-1 --tail=50

# Verify network connectivity
docker exec fluxibri-open-webui-1 curl -s http://api_server:8100/health

# If fails, restart Open Web UI
docker restart fluxibri-open-webui-1
```

# ## Issue: vLLM fails to start

``` bash
# Check GPU available
nvidia-smi

# Check vLLM logs
docker logs fluxibri-vllm-1 --tail=100

# Common causes:
# - CUDA out of memory (reduce VLLM_GPU_MEMORY_UTILIZATION)
# - Model download failed (check HF_TOKEN, network)
# - GPU driver version mismatch (update NVIDIA drivers)
```

------------------------------------------------------------------------

# # Next Steps After Testing

1.  **Document findings** - Note any performance issues, errors
2.  **Run integration tests** - `make test` for automated validation
3.  **Benchmark performance** - Compare LocalAI vs Ollama vs vLLM
4.  **Production deployment** - Move to Kubernetes with llm-d Helm
    charts

------------------------------------------------------------------------

# # Related Documentation

-   **Complete Setup Guide**:
    `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md`
-   **Kubernetes Architecture**:
    `docs/technical/architecture/Kubernetes_Architecture.md`
-   **vLLM Adapter**: `pkg/backend/vllm/README.md`
-   **AGENTS.md**: `AGENTS.md` → Backend configuration patterns
