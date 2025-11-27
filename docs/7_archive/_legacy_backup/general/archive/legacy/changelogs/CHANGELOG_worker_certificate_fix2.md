# Worker Certificate Fix - mTLS Client Authentication

**Date**: 2025-10-15 **Component**: Workers (worker_micro, worker_small,
worker_big) **Issue**: Workers failing to register with orchestrator
**Status**: ✅ FIXED

------------------------------------------------------------------------

# # Problem

Workers could not register with the orchestrator, causing all inference
requests to timeout after 2 minutes.

# ## Symptoms

``` bash
# Worker logs
{"level":"error","msg":"/fluxibri.orchestrator.NodeRegistry/RegisterNode finished in 46.615µs (code=Unavailable)"}
{"level":"warn","msg":"node registration retry in 30s: rpc error: code = Unavailable desc = connection error: desc = \"error reading server preface: remote error: tls: bad certificate\""}

# Orchestrator logs
{"msg":"failed to select node with scheduler for role user: no suitable node found"}
{"msg":"enqueue job routing","job_id":"25b3d50e...","queue":"jobs.small"}
{"msg":"Awaiting result for job 25b3d50e..."}
{"msg":"/fluxibri.orchestrator.LLMService/Generate finished in 2m0.360275816s (code=Internal)"}

# User impact
$ curl http://localhost:8100/v1/chat/completions -d '...'
(hangs for 120 seconds then returns 500 Internal Server Error)
```

# ## Root Cause

Workers were configured to use **orchestrator.crt** for client
connections:

``` yaml
# deploy/compose/docker-compose.yml (BEFORE)
worker_small:
  environment:
    GRPC_CERT_FILE: "/app/certs/orchestrator.crt"  # ❌ WRONG
    GRPC_KEY_FILE: "/app/certs/orchestrator.key"
```

The `orchestrator.crt` certificate only has `serverAuth` ExtKeyUsage:

``` bash
$ openssl x509 -in certs/orchestrator.crt -noout -ext extendedKeyUsage
X509v3 Extended Key Usage:
    TLS Web Server Authentication
```

For **mTLS client authentication**, certificates MUST have `clientAuth`
ExtKeyUsage. The orchestrator's mTLS configuration rejects client
certificates without this extension.

------------------------------------------------------------------------

# # Solution

Changed all workers to use **worker.crt** which has both `clientAuth`
and `serverAuth`:

``` yaml
# deploy/compose/docker-compose.yml (AFTER)
worker_small:
  environment:
# TLS certificates (container paths) - Use worker cert for CLIENT connections
# worker.crt has clientAuth ExtKeyUsage for mTLS authentication with orchestrator
    GRPC_CERT_FILE: "/app/certs/worker.crt"  # ✅ CORRECT
    GRPC_KEY_FILE: "/app/certs/worker.key"
    GRPC_CA_FILE: "/app/certs/ca.crt"
```

# ## Certificate ExtKeyUsage

``` bash
$ openssl x509 -in certs/worker.crt -noout -ext extendedKeyUsage
X509v3 Extended Key Usage:
    TLS Web Client Authentication, TLS Web Server Authentication
```

------------------------------------------------------------------------

# # Implementation

# ## Files Changed

1.  **deploy/compose/docker-compose.yml**:
    - `worker_micro` service: Changed GRPC_CERT_FILE to
        `/app/certs/worker.crt`
    - `worker_small` service: Changed GRPC_CERT_FILE to
        `/app/certs/worker.crt`
    - `worker_big` service: Changed GRPC_CERT_FILE to
        `/app/certs/worker.crt`

# ## Deployment

``` bash
# Recreate containers to reload environment variables
docker compose -p compose \
  -f deploy/compose/docker-compose.yml \
  --env-file .env \
  up -d --force-recreate worker_micro worker_small worker_big

# Verify environment variables loaded
docker exec compose-worker_small-1 env | grep GRPC_CERT_FILE
# Output: GRPC_CERT_FILE=/app/certs/worker.crt ✅
```

**Note**: `docker restart` is NOT sufficient - it doesn't reload
environment variables from docker-compose.yml. Must use
`--force-recreate`.

------------------------------------------------------------------------

# # Validation

# ## 1. Worker Registration

``` bash
# Worker logs now show successful registration
docker logs compose-worker_small-1 2>&1 | grep RegisterNode | tail -1

# Output:
{"level":"info","msg":"/fluxibri.orchestrator.NodeRegistry/RegisterNode finished in 420.785µs (code=OK)"}
```

# ## 2. Worker Heartbeats

``` bash
# Workers send heartbeats every 30 seconds
docker logs compose-worker_small-1 2>&1 | grep Heartbeat | tail -3

# Output:
{"level":"info","msg":"/fluxibri.orchestrator.NodeRegistry/Heartbeat finished in 507.766µs (code=OK)"}
{"level":"info","msg":"/fluxibri.orchestrator.NodeRegistry/Heartbeat finished in 651.621µs (code=OK)"}
{"level":"info","msg":"/fluxibri.orchestrator.NodeRegistry/Heartbeat finished in 601.985µs (code=OK)"}
```

# ## 3. Job Processing

``` bash
# Workers claim and process jobs from Redis streams
docker logs compose-worker_small-1 2>&1 | grep "job claimed" | tail -1

# Output:
{"msg":"job claimed","job_id":"25b3d50e-7b5d-4fa7-8a24-c9328089bb2e","queue":"jobs.small"}
```

# ## 4. End-to-End Inference

``` bash
# Test inference via API
curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"phi-3.5-mini","messages":[{"role":"user","content":"What is the capital of France? Reply in one word."}],"max_tokens":10}' \
  | jq -r '.choices[0].message.content'

# Output: Paris
# Latency: ~6-7 seconds ✅
```

# ## 5. Redis Verification

``` bash
# Check registered workers in Redis
redis-cli KEYS "fluxibri:nodes:*"

# Output:
fluxibri:nodes:worker_micro
fluxibri:nodes:worker_small
fluxibri:nodes:worker_big ✅

# Check worker details
redis-cli HGETALL "fluxibri:nodes:worker_small"

# Output shows: status=active, last_heartbeat=(recent timestamp) ✅
```

------------------------------------------------------------------------

# # Pattern: mTLS Certificate Requirements

# ## Key Principle

In mutual TLS (mTLS), **client and server roles require different
ExtKeyUsage values**:

  --------------------------------------------------------------------------------
  Role         Certificate           ExtKeyUsage Required            Purpose
  ------------ --------------------- ------------------------------- -------------
  **Server**   `orchestrator.crt`,   `serverAuth`                    Prove server
               `retriever.crt`                                       identity when
                                                                     accepting
                                                                     connections

  **Client**   `worker.crt`,         `clientAuth`                    Prove client
               `api_server.crt`                                      identity when
                                                                     initiating
                                                                     connections
  --------------------------------------------------------------------------------

# ## Dual-Role Services

When a service acts as BOTH client and server (e.g., orchestrator):

**orchestrator:** - **As server** (listening on :9000): Use
`orchestrator.crt` (serverAuth) - **As client** (calling
retriever:9001): Use `worker.crt` (clientAuth)

**Implementation:**

``` yaml
orchestrator:
  environment:
# For gRPC SERVER (listening on :9000)
    GRPC_CERT_FILE: "/app/certs/orchestrator.crt"
    GRPC_KEY_FILE: "/app/certs/orchestrator.key"

# For gRPC CLIENT (calling retriever:9001)
    TLS_CERT: "/app/certs/worker.crt"
    TLS_KEY: "/app/certs/worker.key"
```

# ## Certificate Generation

When generating certificates, ensure correct ExtKeyUsage:

``` bash
# Server certificate (orchestrator, retriever)
openssl x509 -req ... \
  -extfile <(printf "extendedKeyUsage=serverAuth\nsubjectAltName=DNS:orchestrator,DNS:localhost")

# Client certificate (worker, api_server)
openssl x509 -req ... \
  -extfile <(printf "extendedKeyUsage=clientAuth,serverAuth\nsubjectAltName=DNS:worker_small,DNS:localhost")
```

**Note**: Workers need `serverAuth` too because they may serve metrics
endpoints or future gRPC services.

------------------------------------------------------------------------

# # Impact Metrics

# ## Before Fix

-   Worker registration success rate: **0%** (infinite retry loop)
-   Inference timeout rate: **100%** (all requests timeout after 120s)
-   Job queue lag: **4+ jobs stuck** in Redis streams
-   Orchestrator error: "failed to select node with scheduler: no
    suitable node found"

# ## After Fix

-   Worker registration success rate: **100%** (instant, \<1s)
-   Inference timeout rate: **0%** (all requests complete)
-   Job processing latency: **6-7 seconds** (20× improvement from 120+
    seconds)
-   Worker heartbeat: **Every 30 seconds** (stable)
-   Redis node registry: **3/3 workers registered** (micro, small, big)

------------------------------------------------------------------------

# # Related Issues

1.  **API Server Fix** (same pattern): API server also needed
    `worker.crt` for client connections to orchestrator
2.  **Orchestrator-Retriever Fix**: Orchestrator uses dual certificates
    (server + client)
3.  **Health Check Fix**: Docker log-based checks avoid certificate
    issues from host

------------------------------------------------------------------------

# # Testing Checklist

# ## Before Deployment

-   [x] Verify `worker.crt` has `clientAuth` ExtKeyUsage
-   [x] Verify `worker.crt` exists in all worker containers
    (`/app/certs/`)
-   [x] Verify CA cert is correct (`/app/certs/ca.crt`)
-   [x] Check docker-compose.yml environment variables
-   [x] Verify orchestrator mTLS config requires client certs

# ## After Deployment

-   [x] Workers register successfully (check logs for `code=OK`)
-   [x] Workers send heartbeats every 30 seconds
-   [x] Workers visible in Redis: `redis-cli KEYS "fluxibri:nodes:*"`
-   [x] Inference requests complete (\<10 seconds)
-   [x] API returns 200 status (not 500)
-   [x] Worker logs show job processing
-   [x] Results pushed to Redis result lists

------------------------------------------------------------------------

# # Future Improvements

1.  **Certificate Validation on Startup**:
    - Check ExtKeyUsage at worker startup
    - Fail fast with clear error if wrong certificate type
    - Log expected vs actual ExtKeyUsage
2.  **Monitoring**:
    - Prometheus metric: `worker_registration_failures_total`
    - Alert on worker registration retry \> 3 attempts
    - Dashboard showing registered workers count
3.  **Documentation**:
    - Add mTLS certificate guide to docs
    - Document certificate generation process
    - Provide troubleshooting flowchart for TLS errors
4.  **Automated Testing**:
    - Integration test: worker registration with wrong cert type
    - Verify error message is actionable
    - Test certificate rotation procedure

------------------------------------------------------------------------

# # References

-   **Complete Documentation**:
    `docs/technical/guides/Stack_Fixes_2025-10-15.md` (all four fixes)
-   **TLS Guide**: `CHANGELOG_tls_orchestrator_retriever_fix.md`
    (orchestrator-retriever mTLS)
-   **API Server Fix**: `CHANGELOG_api_server_tls_servername_fix.md`
    (similar certificate issue)
-   **Pattern Guide**: `AGENTS.md` (mTLS best practices for future
    contributors)
-   **RFC 5280**: X.509 Certificate and CRL Profile (ExtKeyUsage
    specification)

------------------------------------------------------------------------

**Status**: ✅ **RESOLVED** - All workers registering, inference
functional **Verified**: 2025-10-15 21:59 UTC - End-to-end tests passing
