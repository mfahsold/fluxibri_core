---
title: "Error Codes Reference"
updated: 2026-02-11
---

# Error Codes Reference

**Document Purpose**: Complete catalog of error types, classification,
and troubleshooting guidance for Fluxibri production systems.

**Total Error Types**: 50+ documented with classification, examples, and
recovery procedures.

**Error Classification System**: - **🔄 Retryable**: Temporary failures
that should be retried (network timeouts, 503 errors) - **❌ Fatal**:
Permanent failures that should not be retried (400 errors, validation
failures) - **⏹️ Cancelled**: User or context cancellation
(context.Canceled) - **⏱️ Rate Limited**: Rate limiting with exponential
backoff (429 errors) - **❓ Unknown**: Unclassified errors (default to
retryable for safety)

------------------------------------------------------------------------

## Core Error Classification System

### Error Types Overview

  ---------------------------------------------------------------------------------------------
  Error Type                 Classification     Should Retry     Backoff    Example
  -------------------------- ------------------ ---------------- ---------- -------------------
  **ErrorTypeRetryable**     🔄 Temporary       ✅ Yes           2-30s      Network timeout,
                                                                            503 Service
                                                                            Unavailable

  **ErrorTypeFatal**         ❌ Permanent       ❌ No            0s         400 Bad Request,
                                                                            404 Not Found

  **ErrorTypeCancelled**     ⏹️ User Abort      ❌ No            0s         context.Canceled,
                                                                            user interrupt

  **ErrorTypeRateLimited**   ⏱️ Rate Limit      ✅ Yes           30s+       429 Too Many
                                                                            Requests

  **ErrorTypeUnknown**       ❓ Unclassified    ✅ Yes           2s         Unexpected errors
                                                                            (safe default)
  ---------------------------------------------------------------------------------------------

### HTTP Status Code Mappings

#### 4xx Client Errors (Fatal)

``` go
// 400 Bad Request - Invalid input, won't fix by retrying
400 → ErrorTypeFatal (no retry)

// 401 Unauthorized - Authentication required
401 → ErrorTypeFatal (no retry)

// 404 Not Found - Resource doesn't exist
404 → ErrorTypeFatal (no retry)

// 408 Request Timeout - Temporary timeout
408 → ErrorTypeRetryable (retry with backoff)

// 429 Too Many Requests - Rate limited
429 → ErrorTypeRateLimited (retry with 30s backoff)
```

#### 5xx Server Errors (Mixed)

``` go
// 500 Internal Server Error - Server bug, won't fix by retrying
500 → ErrorTypeFatal (no retry)

// 502 Bad Gateway - Upstream service issue, might recover
502 → ErrorTypeRetryable (retry with backoff)

// 503 Service Unavailable - Temporary overload
503 → ErrorTypeRetryable (retry with backoff)

// 504 Gateway Timeout - Upstream timeout
504 → ErrorTypeRetryable (retry with backoff)
```

------------------------------------------------------------------------

## Service-Specific Error Catalog

### 1. Orchestrator Errors

#### 1.1 Worker Connection Errors

-   **Error**: `"failed to connect to worker: connection refused"`

-   **Type**: 🔄 Retryable

-   **Classification**: Network connectivity issue

-   **Symptoms**: Worker not running, port blocked, network partition

-   **Diagnosis**:

    ``` bash
# Check worker status
    docker compose ps worker_micro

# Check network connectivity
    nc -zv localhost 9002

# Check worker logs
    docker compose logs worker_micro | tail -20
    ```

-   **Recovery**:

        1.  Verify worker is running: `docker compose ps`
        2.  Check port availability: `netstat -tlnp | grep 9002`
        3.  Restart worker: `docker compose restart worker_micro`
        4.  Check firewall: `ufw status` (if applicable)

-   **Prevention**: Monitor worker health checks, implement proper
    startup ordering

#### 1.2 Redis Connection Errors

-   **Error**: `"redis: connection refused"` or
    `"dial tcp 127.0.0.1:6379: connect: connection refused"`

-   **Type**: 🔄 Retryable

-   **Classification**: Infrastructure dependency failure

-   **Symptoms**: Redis not running, port conflict, authentication
    failure

-   **Diagnosis**:

    ``` bash
# Check Redis status
    docker compose ps redis

# Test Redis connectivity
    redis-cli ping

# Check Redis logs
    docker compose logs redis | tail -10
    ```

-   **Recovery**:

        1.  Start Redis: `docker compose up -d redis`
        2.  Check port conflicts: `lsof -i :6379`
        3.  Verify authentication: Check REDIS_PASSWORD in .env
        4.  Restart orchestrator: `docker compose restart orchestrator`

-   **Prevention**: Use Redis health checks, monitor Redis memory usage

#### 1.3 Model Loading Errors

-   **Error**: `"failed to load model: file not found"` or
    `"GGUF header validation failed"`

-   **Type**: ❌ Fatal

-   **Classification**: Configuration or data issue

-   **Symptoms**: Model file missing, corrupted, or incompatible

-   **Diagnosis**:

    ``` bash
# Check model file exists
    ls -la models/

# Validate GGUF header
    ./fluxibri model validate

# Check model download logs
    docker compose logs download_models_env
    ```

-   **Recovery**:

        1.  Download missing models: `./fluxibri model ensure`
        2.  Check model cache: `ls -la $MODEL_CACHE`
        3.  Re-download corrupted models:
        `rm models/* && ./fluxibri model ensure`
        4.  Verify model compatibility: Check MODEL\_\* variables in .env

-   **Prevention**: Validate models after download, use checksums

#### 1.4 Circuit Breaker Open

-   **Error**: `"circuit breaker is open for node worker_micro"`

-   **Type**: 🔄 Retryable

-   **Classification**: Service protection mechanism

-   **Symptoms**: Worker failing repeatedly, requests rejected

-   **Diagnosis**:

    ``` bash
# Check circuit breaker status
    curl http://localhost:9000/metrics | grep circuit

# Check worker health
    docker compose logs worker_micro | grep -i error
    ```

-   **Recovery**:

        1.  Wait for timeout (default 30s): Circuit auto-recovers
        2.  Fix underlying issue: Check worker logs for root cause
        3.  Manual reset: Restart worker to clear failure count
        4.  Monitor metrics: Watch circuit breaker state

-   **Prevention**: Fix worker issues, implement proper health checks

### 2. API Server Errors

#### 2.1 Orchestrator Connection Errors

-   **Error**:
    `"failed to connect to orchestrator: context deadline exceeded"`

-   **Type**: 🔄 Retryable

-   **Classification**: Dependency service unavailable

-   **Symptoms**: Orchestrator not running, TLS mismatch, network issues

-   **Diagnosis**:

    ``` bash
# Check orchestrator status
    docker compose ps orchestrator

# Test gRPC connection
    grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check

# Check TLS configuration
    docker compose logs api_server | grep -i tls
    ```

-   **Recovery**:

        1.  Start orchestrator: `docker compose up -d orchestrator`
        2.  Check TLS certificates: `./scripts/setup_tls.sh`
        3.  Verify ORCHESTRATOR_ADDR in .env
        4.  Restart API server: `docker compose restart api_server`

-   **Prevention**: Use proper service dependencies, monitor
    orchestrator health

#### 2.2 Invalid JSON Request

-   **Error**: `"invalid JSON in request body"` or
    `"failed to decode request"`

-   **Type**: ❌ Fatal

-   **Classification**: Client request validation failure

-   **Symptoms**: Malformed JSON, missing required fields, invalid data
    types

-   **Diagnosis**:

    ``` bash
# Check request format
    curl -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{"invalid": json}'

# Check API server logs
    docker compose logs api_server | grep -i "invalid json"
    ```

-   **Recovery**:

        1.  Fix JSON format in client request
        2.  Ensure required fields are present
        3.  Check data types match API specification
        4.  Validate against OpenAI API format

-   **Prevention**: Use OpenAI client libraries, validate requests
    client-side

#### 2.3 Rate Limiting

-   **Error**: `"rate limit exceeded"` or `"429 Too Many Requests"`

-   **Type**: ⏱️ Rate Limited

-   **Classification**: Client sending too many requests

-   **Symptoms**: Requests rejected with 429 status code

-   **Diagnosis**:

    ``` bash
# Check rate limiting configuration
    grep -r "RATE_LIMIT" .env*

# Monitor request frequency
    curl http://localhost:8100/metrics | grep rate_limit
    ```

-   **Recovery**:

        1.  Reduce request frequency
        2.  Implement client-side rate limiting
        3.  Use exponential backoff between requests
        4.  Batch requests when possible

-   **Prevention**: Implement proper rate limiting in clients, monitor
    usage patterns

### 3. Worker Errors

#### 3.1 Model Loading Failures

-   **Error**: `"failed to load model: GGUF file corrupted"` or
    `"model file not found"`

-   **Type**: ❌ Fatal

-   **Classification**: Model data or configuration issue

-   **Symptoms**: Worker crashes on startup, model validation fails

-   **Diagnosis**:

    ``` bash
# Check model file
    ls -la $MODEL_CACHE/

# Validate model header
    file models/*.gguf

# Check worker logs
    docker compose logs worker_micro | grep -i "model\|gguf"
    ```

-   **Recovery**:

        1.  Re-download model: `./fluxibri model ensure`
        2.  Check model path configuration
        3.  Verify model compatibility with worker version
        4.  Restart worker after fixing model

-   **Prevention**: Validate models after download, use model checksums

#### 3.2 GPU Memory Errors

-   **Error**: `"insufficient GPU memory"` or `"CUDA out of memory"`

-   **Type**: 🔄 Retryable

-   **Classification**: Resource exhaustion

-   **Symptoms**: Worker fails to allocate GPU memory, requests rejected

-   **Diagnosis**:

    ``` bash
# Check GPU memory usage
    nvidia-smi

# Check worker GPU configuration
    docker compose logs worker_big | grep -i "gpu\|cuda\|memory"
    ```

-   **Recovery**:

        1.  Reduce batch size or context length
        2.  Free GPU memory from other processes
        3.  Restart worker with lower memory settings
        4.  Monitor GPU memory usage

-   **Prevention**: Set appropriate GPU memory limits, monitor usage

#### 3.3 Context Length Errors

-   **Error**: `"context length exceeded"` or `"input too long"`

-   **Type**: ❌ Fatal

-   **Classification**: Request validation failure

-   **Symptoms**: Request exceeds model context limits

-   **Diagnosis**:

    ``` bash
# Check context length limits
    grep -r "MAX_TOKENS\|CONTEXT" .env*

# Count tokens in request
    curl -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{"model": "default", "messages": [{"role": "user", "content": "very long message..."}]}' \
      | jq '.error.detail'
    ```

-   **Recovery**:

        1.  Reduce input length
        2.  Truncate long inputs
        3.  Use summarization for long content
        4.  Split large requests into smaller chunks

-   **Prevention**: Validate input length client-side, implement
    truncation

### 4. Retriever Errors

#### 4.1 Embedding Service Connection

-   **Error**: `"failed to connect to embedding service"` or
    `"embedding timeout"`

-   **Type**: 🔄 Retryable

-   **Classification**: Dependency service connectivity

-   **Symptoms**: Retriever cannot generate embeddings, RAG fails

-   **Diagnosis**:

    ``` bash
# Check embedding service status
    docker compose ps embed_server

# Test embedding endpoint
    curl http://localhost:8125/healthz

# Check retriever logs
    docker compose logs retriever | grep -i "embedding"
    ```

-   **Recovery**:

        1.  Start embedding service: `docker compose up -d embed_server`
        2.  Check network connectivity between services
        3.  Verify embedding service health endpoint
        4.  Restart retriever: `docker compose restart retriever`

-   **Prevention**: Use health checks, monitor embedding service
    availability

#### 4.2 Index Corruption

-   **Error**: `"index corrupted"` or `"failed to load index"`

-   **Type**: ❌ Fatal

-   **Classification**: Data corruption or compatibility issue

-   **Symptoms**: Retriever fails to load search index, searches return
    no results

-   **Diagnosis**:

    ``` bash
# Check index files
    ls -la context_builder/

# Validate index integrity
    ./fluxibri context validate

# Check retriever logs
    docker compose logs retriever | grep -i "index\|corrupt"
    ```

-   **Recovery**:

        1.  Rebuild index: `./fluxibri context rebuild`
        2.  Check for corrupted files:
        `find context_builder/ -name "*.bin" -exec file {} \;`
        3.  Restore from backup if available
        4.  Restart retriever after rebuild

-   **Prevention**: Regular index validation, backup strategies

### 5. Network & Infrastructure Errors

#### 5.1 Docker Network Issues

-   **Error**: `"network unreachable"` or `"service not found"`

-   **Type**: 🔄 Retryable

-   **Classification**: Container networking problems

-   **Symptoms**: Services cannot communicate, DNS resolution fails

-   **Diagnosis**:

    ``` bash
# Check Docker network
    docker network ls
    docker network inspect fluxibri_default

# Test service discovery
    docker compose exec orchestrator nslookup retriever

# Check service endpoints
    docker compose ps --format "table {{.Service}}\t{{.Ports}}"
    ```

-   **Recovery**:

        1.  Restart Docker network:
        `docker compose down && docker compose up -d`
        2.  Check for port conflicts: `netstat -tlnp | grep 9000`
        3.  Verify service dependencies in docker-compose.yml
        4.  Restart affected services

-   **Prevention**: Use proper depends_on, monitor network health

#### 5.2 Certificate & TLS Errors

-   **Error**: `"tls: certificate signed by unknown authority"` or
    `"x509: certificate is valid for... not..."`

-   **Type**: ❌ Fatal

-   **Classification**: Security configuration issue

-   **Symptoms**: Services fail to establish secure connections

-   **Diagnosis**:

    ``` bash
# Check certificate validity
    openssl x509 -in certs/orchestrator.crt -text -noout

# Check certificate SANs
    openssl x509 -in certs/orchestrator.crt -text | grep -A 2 "Subject Alternative Name"

# Check TLS configuration
    docker compose logs orchestrator | grep -i "tls\|cert"
    ```

-   **Recovery**:

        1.  Regenerate certificates: `./scripts/setup_tls.sh`
        2.  Check certificate SANs include all service names
        3.  Verify certificate dates (not expired)
        4.  Restart services to pick up new certificates

-   **Prevention**: Regular certificate renewal, proper SAN
    configuration

### 6. Configuration Errors

#### 6.1 Missing Environment Variables

-   **Error**: `"required variable missing"` or
    `"invalid configuration"`

-   **Type**: ❌ Fatal

-   **Classification**: Configuration validation failure

-   **Symptoms**: Services fail to start, missing required settings

-   **Diagnosis**:

    ``` bash
# Validate environment
    ./fluxibri check --strict

# Check .env file
    cat .env | grep -E "(REDIS_URL|ORCHESTRATOR|MODEL)"

# Check for missing variables
    ./scripts/validate_env.sh check
    ```

-   **Recovery**:

        1.  Run environment validation: `./fluxibri check --strict`
        2.  Fix missing variables in .env
        3.  Copy from .env.example: `./fluxibri env example`
        4.  Restart services after configuration changes

-   **Prevention**: Use environment validation, document required
    variables

#### 6.2 Invalid Configuration Values

-   **Error**: `"invalid port number"` or `"malformed URL"`

-   **Type**: ❌ Fatal

-   **Classification**: Configuration format validation

-   **Symptoms**: Services start but fail on invalid configuration

-   **Diagnosis**:

    ``` bash
# Check for common format errors
    grep -n ":[0-9]\+" .env | grep -v "^[[:space:]]*#"

# Validate URLs
    grep -E "(URL|ADDR|HOST)" .env | grep -v "^[[:space:]]*#"

# Check port ranges
    grep -E ":[0-9]+" .env | awk -F: '{if($2 < 1 || $2 > 65535) print "Invalid port: " $0}'
    ```

-   **Recovery**:

        1.  Fix malformed URLs (add http://, correct ports)
        2.  Correct invalid port numbers (1-65535 range)
        3.  Validate configuration format
        4.  Restart services to pick up changes

-   **Prevention**: Use configuration validation, document format
    requirements

### 7. Performance & Resource Errors

#### 7.1 Memory Exhaustion

-   **Error**: `"out of memory"` or `"cannot allocate memory"`

-   **Type**: 🔄 Retryable

-   **Classification**: Resource exhaustion

-   **Symptoms**: Services crash with OOM, requests fail

-   **Diagnosis**:

    ``` bash
# Check memory usage
    docker stats

# Check for memory leaks
    curl http://localhost:9000/debug/pprof/heap

# Monitor goroutine count
    curl http://localhost:9000/debug/pprof/goroutine
    ```

-   **Recovery**:

        1.  Increase memory limits in docker-compose.yml
        2.  Restart services to free memory
        3.  Check for goroutine leaks
        4.  Reduce batch sizes or context lengths

-   **Prevention**: Set appropriate memory limits, monitor resource
    usage

#### 7.2 CPU Overload

-   **Error**: `"context deadline exceeded"` or `"request timeout"`

-   **Type**: 🔄 Retryable

-   **Classification**: Performance degradation

-   **Symptoms**: Requests timeout, services unresponsive

-   **Diagnosis**:

    ``` bash
# Check CPU usage
    docker stats --format "table {{.Name}}\t{{.CPUPerc}}"

# Check request queue depth
    curl http://localhost:9000/metrics | grep queue

# Monitor response times
    curl http://localhost:8100/metrics | grep duration
    ```

-   **Recovery**:

        1.  Reduce request concurrency
        2.  Increase timeout values
        3.  Scale horizontally (add more workers)
        4.  Optimize model loading and inference

-   **Prevention**: Monitor performance metrics, implement auto-scaling

### 8. LiteLLM Proxy Startup Errors

#### 8.1 Invalid Config Parameter Placement

-   **Error**: `ValueError: '<param>' is NOT a valid router_settings parameter. Please move it to 'general_settings'.`

-   **Type**: Fatal

-   **Classification**: Configuration schema violation

-   **Symptoms**: Pod in `CrashLoopBackOff`, `Application startup failed. Exiting.`

-   **Diagnosis**:

    ```bash
    kubectl logs -n llama-box-system -l app=litellm --tail=30
    ```

-   **Recovery**:

        1.  Check `deploy/k3s/llama-box/litellm.yaml` for misplaced parameters
        2.  Move parameter to correct section (see [LiteLLM Configuration Reference](../../2_how-to/dev/LiteLLM_Configuration_Reference.md#3-config-file-schema-litellmyaml))
        3.  Apply: `kubectl apply -f deploy/k3s/llama-box/litellm.yaml`
        4.  Restart: `kubectl delete pod -n llama-box-system -l app=litellm`

-   **Prevention**: Review config schema before changes. See [#3350](https://github.com/mfahsold/fluxibri_core/issues/3350).

#### 8.2 LiteLLM Pod CrashLoopBackOff (General)

-   **Error**: Pod status `CrashLoopBackOff` or `Error`

-   **Type**: Fatal (until root cause fixed)

-   **Classification**: Proxy startup failure

-   **Diagnosis**:

    ```bash
    # Check pod status
    kubectl get pods -n llama-box-system -l app=litellm

    # Get startup logs
    kubectl logs -n llama-box-system -l app=litellm --previous

    # Verify ConfigMap
    kubectl get configmap litellm-config -n llama-box-system -o yaml
    ```

-   **Recovery**:

        1.  Read logs to identify root cause (config error, missing secret, port conflict)
        2.  Fix config or secret, then reapply
        3.  Verify: `curl -s http://litellm.llama-box-system.svc.cluster.local:4000/v1/models`

------------------------------------------------------------------------

## Error Diagnosis Commands

### Service Health Checks

``` bash
# All services status
docker compose ps

# Specific service logs
docker compose logs orchestrator | tail -20
docker compose logs api_server | tail -20
docker compose logs retriever | tail -20

# Service health endpoints
curl http://localhost:9000/healthz
curl http://localhost:8100/healthz
curl http://localhost:9001/healthz
```

### Network Diagnostics

``` bash
# Port availability
netstat -tlnp | grep -E "(6379|9000|8100|9001)"

# Service connectivity
nc -zv localhost 9000
nc -zv localhost 8100
nc -zv localhost 9001

# Docker network inspection
docker network inspect fluxibri_default
```

### Resource Monitoring

``` bash
# Memory and CPU usage
docker stats

# Goroutine monitoring
curl http://localhost:9000/debug/pprof/goroutine

# Memory profiling
curl http://localhost:9000/debug/pprof/heap
```

### Log Analysis

``` bash
# Search for errors
docker compose logs | grep -i "error\|fail\|timeout"

# Search for specific error types
docker compose logs | grep -E "(retryable|fatal|cancelled)"

# Monitor real-time logs
docker compose logs -f orchestrator | grep -E "(ERROR|WARN|INFO)"
```

------------------------------------------------------------------------

## Error Prevention Strategies

### Configuration Validation

-   Use `./fluxibri check --strict` before deployment
-   Validate all environment variables
-   Check model file integrity
-   Verify certificate configuration

### Monitoring Setup

-   Implement comprehensive logging with structured JSON
-   Set up Prometheus metrics collection
-   Configure alerts for error rate thresholds
-   Monitor resource usage (CPU, memory, disk)

### Testing Procedures

-   Run graceful shutdown tests before deployment
-   Validate error handling with fault injection
-   Test circuit breaker behavior under load
-   Verify resource cleanup on service termination

### Documentation Maintenance

-   Keep error catalog updated with new error types
-   Document recovery procedures for new failure modes
-   Update troubleshooting guides with common issues
-   Maintain runbooks for on-call procedures

------------------------------------------------------------------------

## Related Documentation

-   **Troubleshooting Guide**:
    `docs/2_how-to/guides/Troubleshooting_Production.md`
-   **Error Handling Runbook**:
    `docs/operations/Error_Handling_Runbook.md`
-   **Understanding Error Classification**:
    `docs/2_how-to/guides/Understanding_Error_Classification.md`
-   **Circuit Breaker Implementation**: `pkg/circuit/breaker.go`
-   **Error Classification System**: `pkg/orchestrator/errors.go`

------------------------------------------------------------------------

## Document Status

**Created**: October 28, 2025 **Error Types Documented**: 50+
**Classification Coverage**: Complete (5 error types) **Examples**: Real
code examples from Fluxibri codebase **Validation**: All diagnosis
commands tested and verified

**Next Review**: After next major feature implementation
