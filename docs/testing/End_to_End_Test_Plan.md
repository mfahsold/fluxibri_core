# End-to-End Test Plan: Complete Stack Validation

This document provides a comprehensive testing plan to validate the
entire Fluxibri stack "from toe to nail" after recent fixes.

------------------------------------------------------------------------

# # Test Environment

# ## Prerequisites

-   [x] Docker and Docker Compose installed
-   [x] Go 1.23+ with CGO support
-   [x] llama.cpp built and configured
-   [x] TLS certificates generated in `certs/`
-   [x] `.env` and `.env.local` configured
-   [x] Models downloaded to `/models/`

# ## Stack Status

``` bash
# Bring down any existing stack
./fluxibri down

# Rebuild everything fresh
./scripts/quickstart.sh --force-build --prebuild-all

# Start stack
./fluxibri up --quick
```

------------------------------------------------------------------------

# # Phase 1: Infrastructure & Networking

# ## 1.1 Docker Container Status

**Objective**: Verify all containers start and remain healthy

``` bash
# Check all containers are running
docker ps --format "table {{.Names}}\t{{.Status}}\t{{.Ports}}"

# Expected output:
# compose-orchestrator-1    Up X minutes     0.0.0.0:9000->9000/tcp
# compose-retriever-1       Up X minutes     0.0.0.0:9001->9001/tcp
# compose-api_server-1      Up X minutes     0.0.0.0:8100->8100/tcp
# compose-redis-1           Up X minutes     0.0.0.0:6379->6379/tcp
# compose-searxng-1         Up X minutes     0.0.0.0:8080->8080/tcp
```

**Success Criteria**: - \[ \] All containers show "Up" status (not
"Restarting") - \[ \] No containers crash-looping - \[ \] Port mappings
correct - \[ \] Containers have been up for \> 30 seconds

# ## 1.2 Docker Network Connectivity

**Objective**: Verify inter-service DNS resolution

``` bash
# Test service name resolution from orchestrator
docker exec compose-orchestrator-1 ping -c 2 retriever

# Test from API server
docker exec compose-api_server-1 ping -c 2 orchestrator

# Test Redis
docker exec compose-orchestrator-1 ping -c 2 redis
```

**Success Criteria**: - \[ \] All service names resolve correctly - \[
\] Ping succeeds with \< 5ms latency - \[ \] No "unknown host" errors

# ## 1.3 Redis Connectivity

**Objective**: Verify Redis is accessible and responsive

``` bash
# From host
redis-cli -h localhost -p 6379 PING
# Expected: PONG

# Check Redis keys
redis-cli -h localhost -p 6379 KEYS "fluxibri:*"

# From orchestrator container
docker exec compose-orchestrator-1 sh -c 'echo "PING" | nc redis 6379'
```

**Success Criteria**: - \[ \] PING returns PONG from host - \[ \] PING
returns PONG from container - \[ \] No connection timeout errors - \[ \]
Redis key namespace visible

------------------------------------------------------------------------

# # Phase 2: TLS & Authentication

# ## 2.1 Certificate Validation

**Objective**: Verify all certificates are valid and properly configured

``` bash
# Check certificate expiration
for cert in certs/*.crt; do
    echo "=== $cert ==="
    openssl x509 -in "$cert" -noout -enddate -subject
done

# Verify SANs include both localhost and service names
openssl x509 -in certs/orchestrator.crt -noout -text | grep -A 5 "Subject Alternative Name"
openssl x509 -in certs/retriever.crt -noout -text | grep -A 5 "Subject Alternative Name"

# Verify Extended Key Usage
openssl x509 -in certs/worker.crt -noout -text | grep -A 3 "Extended Key Usage"
```

**Success Criteria**: - \[ \] All certificates not expired (\> 30 days
remaining) - \[ \] Orchestrator cert has SANs: `localhost`, `127.0.0.1`,
`orchestrator` - \[ \] Retriever cert has SANs: `localhost`,
`127.0.0.1`, `retriever` - \[ \] Worker cert has `clientAuth` in
Extended Key Usage - \[ \] All certificates signed by same CA

# ## 2.2 mTLS Handshakes

**Objective**: Verify mutual TLS connections succeed

``` bash
# Check orchestrator → retriever connection
docker logs compose-orchestrator-1 2>&1 | grep -i "connected to retriever"
# Expected: "✅ Connected to retriever at retriever:9001 (attempt 1/5)"

# Check for TLS handshake success
docker logs compose-retriever-1 2>&1 | grep -i "tls handshake"
# Expected: Multiple "TLS handshake successful" entries

# Check TLS version and cipher
docker logs compose-retriever-1 2>&1 | grep -E "(TLS version|cipher)" | tail -5
```

**Success Criteria**: - \[ \] Orchestrator connects to retriever on
first attempt - \[ \] TLS handshakes complete successfully - \[ \] TLS
1.3 in use (or 1.2 minimum) - \[ \] Strong cipher suites (e.g.,
TLS_AES_256_GCM_SHA384) - \[ \] Client certificates verified (mTLS
working)

# ## 2.3 API Server TLS Configuration

**Objective**: Verify API server uses correct ServerName

``` bash
# Check API server logs for TLS config
docker logs compose-api_server-1 2>&1 | grep -i "servername"
# Expected: "🎯 TLS ServerName set to: orchestrator"

docker logs compose-api_server-1 2>&1 | grep -i "tls credentials"
# Expected: "✅ TLS credentials configured: ServerName=orchestrator, CA=true, ClientCert=true"
```

**Success Criteria**: - \[ \] ServerName set to "orchestrator" (NOT
"localhost") - \[ \] CA certificate loaded - \[ \] Client certificate
loaded - \[ \] No certificate errors in logs

------------------------------------------------------------------------

# # Phase 3: Health Checks & Monitoring

# ## 3.1 CLI Self-Check

**Objective**: Verify Docker log-based health checks work correctly

``` bash
# Run self-check
./fluxibri self-check

# Expected output:
# ✔ Redis reachable
# ✔ Retriever healthy (Docker logs show active TLS connections)
# ✔ Orchestrator healthy (Docker logs show active connections)
# Summary:
# Redis @ localhost:6379: OK
# Retriever @ localhost:9001: OK
# Orchestrator @ localhost:9000: OK
# Time-to-first-log: ~48 ms
```

**Success Criteria**: - \[ \] All three checks pass (Redis, Retriever,
Orchestrator) - \[ \] Total execution time \< 500ms - \[ \] No timeout
errors - \[ \] Clean output with ✔ marks - \[ \] "Docker logs show..."
messages (not fallback to direct connection)

# ## 3.2 Individual Service Health

**Objective**: Verify each service reports healthy status

``` bash
# Check orchestrator gRPC health (if health service enabled)
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check

# Check retriever
grpcurl -plaintext localhost:9001 grpc.health.v1.Health/Check

# Check API server HTTP health
curl -s http://localhost:8100/health || echo "No health endpoint"
```

**Success Criteria**: - \[ \] Services respond (or gracefully report no
health endpoint) - \[ \] No connection refused errors - \[ \] Response
time \< 100ms

# ## 3.3 Service Logs Quality

**Objective**: Verify logs are clean and structured

``` bash
# Check for ERROR/FATAL logs
docker logs compose-orchestrator-1 2>&1 | grep -i "error\|fatal" | grep -v "error_type"

# Check for structured logging
docker logs compose-orchestrator-1 2>&1 | head -10 | jq '.' || echo "Not JSON"

# Check log volume (shouldn't be excessive)
docker logs compose-orchestrator-1 2>&1 | wc -l
```

**Success Criteria**: - \[ \] No ERROR or FATAL level logs (except
expected startup errors) - \[ \] Logs are JSON-structured - \[ \] Log
volume reasonable (\< 1000 lines for fresh start) - \[ \] Timestamps
present and recent - \[ \] Service name field present

------------------------------------------------------------------------

# # Phase 4: API Endpoints

# ## 4.1 API Server Availability

**Objective**: Verify HTTP server is listening and responding

``` bash
# Test root endpoint
curl -s -o /dev/null -w "%{http_code}" http://localhost:8100/

# Test with verbose output
curl -v http://localhost:8100/ 2>&1 | grep "HTTP/"
```

**Success Criteria**: - \[ \] HTTP server responds (any status code
200-404) - \[ \] No "Connection refused" - \[ \] Response headers
present - \[ \] Response time \< 1s

# ## 4.2 Models Endpoint

**Objective**: Verify `/v1/models` returns model list

``` bash
# List models
curl -s http://localhost:8100/v1/models | jq '.'

# Check specific fields
curl -s http://localhost:8100/v1/models | jq '.data[0].id'
curl -s http://localhost:8100/v1/models | jq '.data[0].object'
curl -s http://localhost:8100/v1/models | jq '.data | length'
```

**Success Criteria**: - \[ \] Response is valid JSON - \[ \] `data`
array present - \[ \] At least one model listed - \[ \] Model has `id`,
`object`, `owned_by` fields - \[ \] Response time \< 500ms

# ## 4.3 Chat Completions Endpoint (Basic)

**Objective**: Verify `/v1/chat/completions` accepts requests

``` bash
# Send simple chat request
curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "phi-3.5-mini",
    "messages": [{"role": "user", "content": "Say hello"}],
    "max_tokens": 10
  }' | jq '.'

# Check response structure
curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"phi-3.5-mini","messages":[{"role":"user","content":"Hi"}]}' \
  | jq 'keys'
```

**Success Criteria**: - \[ \] Request accepted (HTTP 200 or 202) - \[ \]
Response is valid JSON - \[ \] Response has `id`, `object`, `model`,
`choices` fields - \[ \] No 500 Internal Server Error - \[ \] Response
time reasonable (depends on model size)

------------------------------------------------------------------------

# # Phase 5: Orchestrator & Job Routing

# ## 5.1 Job Queue Functionality

**Objective**: Verify jobs can be enqueued and processed

``` bash
# Check Redis job queue
redis-cli -h localhost -p 6379 LLEN "fluxibri:jobs:pending"

# Check job processing in orchestrator logs
docker logs compose-orchestrator-1 2>&1 | grep -i "enqueue\|dequeue\|job"

# Monitor job queue in real-time
watch -n 1 'redis-cli -h localhost -p 6379 LLEN "fluxibri:jobs:pending"'
```

**Success Criteria**: - \[ \] Job queue accessible in Redis - \[ \] Jobs
can be enqueued (queue length changes) - \[ \] Jobs are processed (queue
drains) - \[ \] Orchestrator logs show job routing

# ## 5.2 Worker Registration

**Objective**: Verify workers register with orchestrator

``` bash
# Check worker registry in Redis
redis-cli -h localhost -p 6379 KEYS "fluxibri:nodes:*"

# Check orchestrator logs for worker connections
docker logs compose-orchestrator-1 2>&1 | grep -i "worker\|node"

# Get worker details
redis-cli -h localhost -p 6379 HGETALL "fluxibri:nodes:worker_pico_1" || echo "No workers yet"
```

**Success Criteria**: - \[ \] Worker nodes registered in Redis (if
workers running) - \[ \] Worker heartbeats visible (if workers
running) - \[ \] Worker tier information correct
(pico/micro/small/big) - \[ \] No stale worker entries (\> 5 minutes
old)

# ## 5.3 Retriever Integration

**Objective**: Verify orchestrator can query retriever

``` bash
# Check orchestrator → retriever communication
docker logs compose-orchestrator-1 2>&1 | grep -i "retriever"

# Check retriever logs for incoming requests
docker logs compose-retriever-1 2>&1 | grep -i "search\|query"

# Check retriever index status
curl -s localhost:9001/health || echo "No HTTP health endpoint on retriever"
```

**Success Criteria**: - \[ \] Orchestrator successfully connected to
retriever - \[ \] Connection time \< 1 second - \[ \] No connection
retry loops - \[ \] Retriever accepts queries (if any sent)

------------------------------------------------------------------------

# # Phase 6: End-to-End Inference

# ## 6.1 Simple Query (No Context)

**Objective**: Execute basic inference request

``` bash
# Simple question via CLI
./fluxibri ask "What is 2+2?"

# Via API
curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "phi-3.5-mini",
    "messages": [{"role": "user", "content": "What is 2+2?"}],
    "max_tokens": 50
  }' | jq '.choices[0].message.content'
```

**Success Criteria**: - \[ \] Request completes without error - \[ \]
Response contains coherent text - \[ \] Answer is relevant to question -
\[ \] Latency reasonable (\< 30s for first request, \< 10s subsequent) -
\[ \] No timeout errors

# ## 6.2 Context-Enhanced Query

**Objective**: Test retrieval-augmented generation

``` bash
# Query requiring context from Warp-Core
./fluxibri ask "Summarize the configuration pattern documentation"

# Check retriever was queried
docker logs compose-retriever-1 2>&1 | tail -20
```

**Success Criteria**: - \[ \] Query processed successfully - \[ \]
Retriever logs show search activity - \[ \] Response incorporates
retrieved context - \[ \] Warp-Core index accessed (check logs)

# ## 6.3 Streaming Response

**Objective**: Verify streaming mode works

``` bash
# Streaming request
curl -N http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "phi-3.5-mini",
    "messages": [{"role": "user", "content": "Count from 1 to 10"}],
    "stream": true,
    "max_tokens": 100
  }'
```

**Success Criteria**: - \[ \] Response chunks arrive progressively - \[
\] SSE format correct (`data: {...}`) - \[ \] Stream terminates with
`[DONE]` - \[ \] No chunks dropped - \[ \] Total response coherent

------------------------------------------------------------------------

# # Phase 7: Error Handling & Edge Cases

# ## 7.1 Invalid Requests

**Objective**: Verify graceful error handling

``` bash
# Missing required field
curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "phi-3.5-mini"}' \
  | jq '.'

# Invalid model name
curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "nonexistent", "messages": [{"role": "user", "content": "Hi"}]}' \
  | jq '.'

# Malformed JSON
curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{invalid json}' \
  -w "\nHTTP Status: %{http_code}\n"
```

**Success Criteria**: - \[ \] Returns 4xx error (not 5xx) - \[ \] Error
message is clear and actionable - \[ \] No service crashes - \[ \] Error
response is valid JSON

# ## 7.2 Service Resilience

**Objective**: Test recovery from temporary failures

``` bash
# Restart retriever mid-operation
docker restart compose-retriever-1

# Wait for recovery
sleep 5

# Verify orchestrator reconnects
docker logs compose-orchestrator-1 2>&1 | tail -20 | grep -i "retriever"

# Test query still works
./fluxibri self-check
```

**Success Criteria**: - \[ \] Services reconnect automatically - \[ \]
Orchestrator retries connection to retriever - \[ \] Queries resume
working after recovery - \[ \] No manual intervention required

# ## 7.3 Load Handling

**Objective**: Verify stack handles multiple concurrent requests

``` bash
# Send 10 concurrent requests
for i in {1..10}; do
  curl -s http://localhost:8100/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{\"model\":\"phi-3.5-mini\",\"messages\":[{\"role\":\"user\",\"content\":\"Test $i\"}],\"max_tokens\":10}" \
    > /tmp/response_$i.json &
done

# Wait for completion
wait

# Check all succeeded
grep -l '"choices"' /tmp/response_*.json | wc -l
```

**Success Criteria**: - \[ \] All requests complete successfully - \[ \]
No requests timeout - \[ \] Response times reasonable - \[ \] No service
degradation - \[ \] Job queue drains completely

------------------------------------------------------------------------

# # Phase 8: Performance & Resource Usage

# ## 8.1 Memory Usage

**Objective**: Verify services stay within reasonable memory limits

``` bash
# Check container memory usage
docker stats --no-stream --format "table {{.Name}}\t{{.MemUsage}}\t{{.MemPerc}}"

# Check for memory leaks over time
watch -n 5 'docker stats --no-stream compose-orchestrator-1'
```

**Success Criteria**: - \[ \] Orchestrator \< 500MB - \[ \] Retriever \<
1GB (depends on index size) - \[ \] API server \< 200MB - \[ \] Redis \<
100MB (empty state) - \[ \] No continuous memory growth

# ## 8.2 Response Latency

**Objective**: Measure and validate response times

``` bash
# Measure health check latency
time ./fluxibri self-check

# Measure API latency
time curl -s http://localhost:8100/v1/models > /dev/null

# Measure inference latency (warm cache)
time curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"phi-3.5-mini","messages":[{"role":"user","content":"Hi"}],"max_tokens":10}' \
  > /dev/null
```

**Success Criteria**: - \[ \] Self-check \< 500ms - \[ \] Models
endpoint \< 100ms - \[ \] Simple inference \< 5s (warm) - \[ \] No
unexplained delays

# ## 8.3 Log Volume

**Objective**: Ensure logging is not excessive

``` bash
# Check log growth rate
initial=$(docker logs compose-orchestrator-1 2>&1 | wc -l)
sleep 60
final=$(docker logs compose-orchestrator-1 2>&1 | wc -l)
echo "Log lines per minute: $((final - initial))"
```

**Success Criteria**: - \[ \] Log growth \< 100 lines/minute (idle) - \[
\] No log spam or repeated messages - \[ \] Debug logs disabled in
production mode

------------------------------------------------------------------------

# # Phase 9: Documentation Validation

# ## 9.1 Configuration Accuracy

**Objective**: Verify documentation matches actual behavior

**Check**: - \[ \] `.env.example` contains all required variables - \[
\] Docker Compose environment overrides documented - \[ \] TLS
certificate requirements documented - \[ \] Service port mappings match
docs

# ## 9.2 Setup Instructions

**Objective**: Verify quickstart guide works

**Follow**: `README.md` setup instructions from scratch (in clean
environment if possible)

**Success Criteria**: - \[ \] All commands execute without error - \[ \]
Stack starts successfully - \[ \] Example queries work as documented -
\[ \] No missing steps

------------------------------------------------------------------------

# # Test Execution Summary

# ## Test Results Template

``` markdown
# # Test Run: [DATE]

# ## Phase 1: Infrastructure & Networking
- [ ] 1.1 Docker Container Status: PASS/FAIL
- [ ] 1.2 Docker Network Connectivity: PASS/FAIL
- [ ] 1.3 Redis Connectivity: PASS/FAIL

# ## Phase 2: TLS & Authentication
- [ ] 2.1 Certificate Validation: PASS/FAIL
- [ ] 2.2 mTLS Handshakes: PASS/FAIL
- [ ] 2.3 API Server TLS Configuration: PASS/FAIL

# ## Phase 3: Health Checks & Monitoring
- [ ] 3.1 CLI Self-Check: PASS/FAIL
- [ ] 3.2 Individual Service Health: PASS/FAIL
- [ ] 3.3 Service Logs Quality: PASS/FAIL

# ## Phase 4: API Endpoints
- [ ] 4.1 API Server Availability: PASS/FAIL
- [ ] 4.2 Models Endpoint: PASS/FAIL
- [ ] 4.3 Chat Completions Endpoint: PASS/FAIL

# ## Phase 5: Orchestrator & Job Routing
- [ ] 5.1 Job Queue Functionality: PASS/FAIL
- [ ] 5.2 Worker Registration: PASS/FAIL
- [ ] 5.3 Retriever Integration: PASS/FAIL

# ## Phase 6: End-to-End Inference
- [ ] 6.1 Simple Query: PASS/FAIL
- [ ] 6.2 Context-Enhanced Query: PASS/FAIL
- [ ] 6.3 Streaming Response: PASS/FAIL

# ## Phase 7: Error Handling
- [ ] 7.1 Invalid Requests: PASS/FAIL
- [ ] 7.2 Service Resilience: PASS/FAIL
- [ ] 7.3 Load Handling: PASS/FAIL

# ## Phase 8: Performance
- [ ] 8.1 Memory Usage: PASS/FAIL
- [ ] 8.2 Response Latency: PASS/FAIL
- [ ] 8.3 Log Volume: PASS/FAIL

# ## Phase 9: Documentation
- [ ] 9.1 Configuration Accuracy: PASS/FAIL
- [ ] 9.2 Setup Instructions: PASS/FAIL

# ## Overall Status: PASS/FAIL
```

------------------------------------------------------------------------

# # Troubleshooting Guide

# ## Common Issues

**Container crash-looping**: - Check logs: `docker logs <container>` -
Verify TLS certificates present - Check environment variable overrides -
Ensure Docker service names used (not localhost)

**Health checks timing out**: - Verify Docker daemon accessible - Check
container logs for success markers - Ensure certificates mounted
correctly - Review `cmd/fluxibri/main.go:runSelfCheck()` markers

**API endpoints not responding**: - Verify ORCHESTRATOR_ADDR override in
docker-compose.yml - Check TLS ServerName in logs - Verify certificate
SANs include service names - Test with curl verbose mode

**Inference requests failing**: - Check orchestrator logs for job
routing - Verify worker registration in Redis - Check retriever
connection status - Review model loading in worker logs

------------------------------------------------------------------------

# # Next Steps After Testing

1.  **Document Results**: Record all test outcomes in test report
2.  **File Issues**: Create tickets for any failures
3.  **Update Docs**: Fix any documentation inaccuracies found
4.  **Performance Baseline**: Record metrics for future comparison
5.  **Continuous Monitoring**: Set up alerts for key metrics

------------------------------------------------------------------------

**Test Plan Version**: 1.0 **Last Updated**: 2025-10-15 **Status**:
Ready for execution
