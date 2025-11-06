---
title: "Cascade Execution Validation Steps (2025-10-22)"
summary: Step-by-step validation plan for cascade execution fixes verified on October 22, 2025.
updated: 2025-10-30
---

# # Cascade Execution Final Validation Plan

This document provides the exact steps to validate that cascade
execution works correctly with the corrected model configuration.

------------------------------------------------------------------------

# # Phase 1: Pre-Validation Checks

# ## Check 1.1: Backend Model Availability

``` bash
# Check Ollama models
curl -s http://localhost:11434/api/tags | jq '.models[].name'
# Expected output: qwen2.5:0.5b

# Check ollama models
curl -s http://localhost:8080/v1/models | jq '.data[].id'
# Expected output: qwen3-0.6b
```

# ## Check 1.2: Current Orchestrator Status

``` bash
# Find orchestrator container
ORCH_ID=$(docker ps | grep orchestrator | grep -v test | awk '{print $1}')

# Check if container is running
docker ps | grep $ORCH_ID
# Expected: Container should be running

# Get container startup time
docker inspect $ORCH_ID | grep StartedAt
# Note this for comparison after restart
```

# ## Check 1.3: Redis Status

``` bash
# Check Redis connectivity
redis-cli ping
# Expected: PONG

# Check job queues
redis-cli KEYS "fluxibri:jobs:*" | head -5
# Expected: Some keys may exist from previous operations
```

------------------------------------------------------------------------

# # Phase 2: Configuration Verification

# ## Check 2.1: .env File Contents

``` bash
# Verify .env has correct model names
grep "ollama_MODEL\|OLLAMA_MODEL" /home/codeai/fluxibri_core/.env
# Expected:
# ollama_MODEL=qwen3-0.6b
# OLLAMA_MODEL=qwen2.5:0.5b
```

# ## Check 2.2: Docker Compose Configuration

``` bash
# Verify docker-compose has model env vars
grep -A 5 "x-container-env" /home/codeai/fluxibri_core/deploy/compose/docker-compose.yml | grep -E "MODEL|URL"
# Expected: Should show ollama_MODEL and OLLAMA_MODEL
```

------------------------------------------------------------------------

# # Phase 3: Orchestrator Restart

# ## Step 3.1: Stop Current Orchestrator

``` bash
# Find the running orchestrator
ORCH_CONTAINER=$(docker ps | grep "orchestrator" | grep -v test | awk '{print $1}')

# Stop it
docker stop $ORCH_CONTAINER

# Verify it stopped
docker ps | grep orchestrator || echo "✅ Orchestrator stopped"
```

# ## Step 3.2: Start New Orchestrator with New Config

``` bash
cd /home/codeai/fluxibri_core

# Export environment variables needed by docker-compose
export REGISTRY=localhost:5000
export TAG=bc04585a

# Restart orchestrator service
docker compose -f deploy/compose/docker-compose.yml up -d orchestrator

# Wait for startup
sleep 5

# Verify it started
docker ps | grep orchestrator | grep -v test
# Expected: Running container listed
```

# ## Step 3.3: Verify Initialization Logs

``` bash
# Get new container ID
ORCH_NEW=$(docker ps | grep "orchestrator" | grep -v test | awk '{print $1}')

# Wait for full initialization
sleep 10

# Check initialization logs
docker logs $ORCH_NEW | grep -E "initialized|Registered|model=" | head -20
# Expected:
# ✅ ollama client initialized: ... model=qwen3-0.6b
# ✅ Ollama client initialized: ... model=qwen2.5:0.5b
# ✅ Registered ollama as virtual worker
# ✅ Registered Ollama as virtual worker (x2)
```

------------------------------------------------------------------------

# # Phase 4: Cascade Execution Test

# ## Test 4.1: Simple Query Test

``` bash
# Send a test query through the API
curl -X POST http://localhost:8100/api/query \
  -H "Content-Type: application/json" \
  -d '{
    "query": "test",
    "context": ""
  }' | jq .

# Expected output:
# {
# "response": "...",
# "confidence": 0.X,
# "tier": "micro" or "small" or "big",
# "cascaded": true/false
# }
```

# ## Test 4.2: Check Orchestrator Logs for Cascade Execution

``` bash
# Get orchestrator container
ORCH=$(docker ps | grep "orchestrator" | grep -v test | awk '{print $1}')

# View recent logs (last 30 lines)
docker logs $ORCH | tail -30 | grep -E "WORKER_SELECT|HTTP_BACKEND|cascade|confidence"

# Expected logs:
# 🔍 [WORKER_SELECT] Worker selected: selected_node="http-ollama-micro"
# 📡 [HTTP_BACKEND_ROUTE] Routing to HTTP backend
# 🚀 [HTTP_BACKEND_EXECUTE] Calling Ollama
# ✅ [INFERENCE_SUCCESS] Inference succeeded, confidence=0.X
```

# ## Test 4.3: Long-form Query Test

``` bash
# Test with more complex query
./fluxibri ask "What is cascade execution in machine learning systems?"

# Expected:
# 1. Query shows as being processed
# 2. Response appears from one of the backends
# 3. Logs show tier selection and routing
# 4. No errors in orchestrator logs
```

# ## Test 4.4: Multiple Sequential Queries

``` bash
# Run multiple queries to test consistency
for i in {1..3}; do
  echo "Query $i:"
  ./fluxibri ask "Query number $i"
  sleep 2
done

# Expected:
# All queries succeed
# Some may use different tiers (due to confidence scoring)
# All logs show clean HTTP backend routing
```

------------------------------------------------------------------------

# # Phase 5: Log Analysis

# ## Analysis 5.1: Success Indicators

In orchestrator logs, look for these success patterns:

``` text
✅ POSITIVE INDICATORS:
- "ollama client initialized: ... model=qwen3-0.6b"
- "Ollama client initialized: ... model=qwen2.5:0.5b"
- "🔍 [WORKER_SELECT] Worker selected"
- "📡 [HTTP_BACKEND_ROUTE] Routing to HTTP backend"
- "✅ [INFERENCE_SUCCESS]"
- "confidence=" with a value like 0.85
```

# ## Analysis 5.2: Error Indicators

These would indicate problems:

``` text
❌ ERROR INDICATORS (should NOT see these):
- "model 'gpt-3.5-turbo' not found"
- "model 'qwen2.5:0.5b' not found"
- "[HTTP_INFERENCE_FAILED]"
- "unexpected status 404"
- "could not load model"
- "connection refused"
```

# ## Analysis 5.3: Extract Cascade Metrics

``` bash
# Count successful inference attempts
ORCH=$(docker ps | grep "orchestrator" | grep -v test | awk '{print $1}')
docker logs $ORCH | grep "INFERENCE_SUCCESS" | wc -l

# Count escalations
docker logs $ORCH | grep -E "WORKER_SELECT.*attempt.*2" | wc -l

# Average confidence scores
docker logs $ORCH | grep "confidence=" | grep -oP 'confidence=\K[0-9.]+' | awk '{sum+=$1; count++} END {print "Average: " sum/count}'
```

------------------------------------------------------------------------

# # Phase 6: Performance Validation

# ## Test 6.1: Query Latency

``` bash
# Measure time for single query
time ./fluxibri ask "Quick test"

# Expected: Response time under 30 seconds (depends on model size)
# Typical: 5-15 seconds for small models
```

# ## Test 6.2: Tier Distribution

``` bash
# Check which tier was used for recent queries
ORCH=$(docker ps | grep "orchestrator" | grep -v test | awk '{print $1}')

echo "Micro tier (Ollama) uses:"
docker logs $ORCH | grep -c 'tier.*micro'

echo "Small tier (Ollama) uses:"
docker logs $ORCH | grep -c 'tier.*small'

echo "Big tier (ollama) uses:"
docker logs $ORCH | grep -c 'tier.*big'

# Expected distribution should be roughly:
# micro: 40-60% (most queries should work at smallest tier)
# small: 20-40% (escalations from micro)
# big: 10-20% (final escalations)
```

# ## Test 6.3: Error Rate

``` bash
# Calculate error rate
ORCH=$(docker ps | grep "orchestrator" | grep -v test | awk '{print $1}')

SUCCESS=$(docker logs $ORCH | grep "INFERENCE_SUCCESS" | wc -l)
FAILED=$(docker logs $ORCH | grep "INFERENCE_FAILED" | wc -l)

if [ $((SUCCESS + FAILED)) -gt 0 ]; then
  ERROR_RATE=$(echo "scale=2; $FAILED * 100 / ($SUCCESS + $FAILED)" | bc)
  echo "Error rate: $ERROR_RATE%"
  echo "Success: $SUCCESS"
  echo "Failed: $FAILED"
else
  echo "No inference data yet"
fi

# Expected: Error rate < 5% (with correctly configured models)
```

------------------------------------------------------------------------

# # Phase 7: Validation Checklist

Complete all checks to confirm cascade execution is working:

# ## Infrastructure Checks

-   [ ] Ollama running on port 11434
-   [ ] ollama running on port 8080
-   [ ] Redis running on port 6379
-   [ ] API Server running on port 8100
-   [ ] Orchestrator running on port 9000

# ## Configuration Checks

-   [ ] `.env` has `ollama_MODEL=qwen3-0.6b`
-   [ ] `.env` has `OLLAMA_MODEL=qwen2.5:0.5b`
-   [ ] `docker-compose.yml` has model env vars
-   [ ] Orchestrator container has correct env vars

# ## Backend Connectivity Checks

-   [ ] `curl http://localhost:11434/api/tags` returns qwen2.5:0.5b
-   [ ] `curl http://localhost:8080/v1/models` returns qwen3-0.6b
-   [ ] `redis-cli ping` returns PONG

# ## Orchestrator Initialization Checks

-   [ ] Orchestrator logs show "ollama client initialized"
-   [ ] Orchestrator logs show "Ollama client initialized"
-   [ ] Orchestrator logs show all 3 virtual workers registered
-   [ ] Orchestrator logs show no errors during startup

# ## Cascade Execution Checks

-   [ ] Query test returns a response
-   [ ] Orchestrator logs show `[WORKER_SELECT]`
-   [ ] Orchestrator logs show `[HTTP_BACKEND_ROUTE]`
-   [ ] Orchestrator logs show inference succeeded
-   [ ] Response includes confidence score

# ## Query Test Checks

-   [ ] `./fluxibri ask` command returns results
-   [ ] No "model not found" errors in logs
-   [ ] Response latency is reasonable (\< 30 seconds)
-   [ ] Multiple queries work consistently

# ## Error Rate Checks

-   [ ] Success rate \> 95%
-   [ ] No repeated 404 or 500 errors
-   [ ] Logs show clean cascade flow

------------------------------------------------------------------------

# # Expected Timeline

  Phase                      Duration   What to Check
  -------------------------- ---------- -----------------------------------
  1\. Pre-checks             2 min      Backends accessible
  2\. Config verify          1 min      Files have correct values
  3\. Orchestrator restart   3 min      Container running with new config
  4\. Cascade tests          5 min      Basic query works
  5\. Log analysis           2 min      Logs show correct flow
  6\. Performance            3 min      Latency acceptable
  7\. Validation             1 min      Checklist completion

**Total Expected Time**: \~17 minutes

------------------------------------------------------------------------

# # Troubleshooting Guide

If any check fails, use this guide:

# ## Problem: "model not found" errors persist

**Solution**: 1. Verify `.env` has correct model names 2. Check
`docker-compose.yml` has model env vars 3. Ensure orchestrator was
actually restarted (check logs timestamp) 4. Force restart:
`docker rm $(docker ps -aq) && docker compose up -d`

# ## Problem: Orchestrator fails to initialize

**Solution**: 1. Check logs: `docker logs <container-id>` 2. Verify
Redis is running: `redis-cli ping` 3. Check port conflicts:
`netstat -tuln | grep 9000` 4. Restart Redis: `docker restart redis`

# ## Problem: Queries timeout

**Solution**: 1. Check model load times:
`curl http://localhost:11434/api/show/qwen2.5:0.5b` 2. Check backend
responsiveness: `curl http://localhost:8080/v1/models` 3. Increase
timeout in config if needed 4. Check Docker logs for resource
constraints

# ## Problem: High error rate

**Solution**: 1. Check logs for "cascade execution failed" 2. Verify
model names match actual loaded models 3. Check backend resource usage:
`docker stats` 4. Increase memory limits if needed

------------------------------------------------------------------------

# # Success Criteria

Cascade execution validation is **COMPLETE** when:

1.  ✅ All 7 infrastructure components running
2.  ✅ Orchestrator initializes with correct model names
3.  ✅ Query test returns response within 30 seconds
4.  ✅ Orchestrator logs show tier selection and HTTP routing
5.  ✅ No "model not found" errors in logs
6.  ✅ Success rate \> 95% over 5+ queries
7.  ✅ Confidence scores included in responses

Once all criteria met, cascade execution is **PRODUCTION-READY**.

------------------------------------------------------------------------

# # Next Steps

After validation completes:

1.  **Document Results**: Update this file with actual test results
2.  **Commit Changes**: Git commit the `.env` and `docker-compose.yml`
    changes
3.  **Create Issue**: If any problems found, create GitHub issue with
    logs
4.  **Update README**: Add cascade execution to setup documentation
5.  **Run Integration Tests**: Execute full test suite

------------------------------------------------------------------------

**Validation Plan Generated**: 2025-10-22 **Expected Completion**:
Within 30 minutes of restart **Success Outcome**: Cascade execution
fully validated and production-ready
