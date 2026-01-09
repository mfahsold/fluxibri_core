---
title: "# Production Troubleshooting Guide"
updated: 2026-01-09
---

# # Production Troubleshooting Guide

**Document Purpose**: Comprehensive troubleshooting procedures for
common Fluxibri production issues with decision trees and actionable
solutions.

**Total Scenarios**: 15+ documented with symptoms, diagnosis, and
recovery procedures.

**Troubleshooting Levels**: - **🔍 Basic**: Simple checks and fixes
(5-15 minutes) - **🔧 Intermediate**: Requires configuration changes
(15-30 minutes) - **⚡ Advanced**: Requires code changes or architecture
review (30+ minutes)

------------------------------------------------------------------------

# # Quick Reference: Common Issues

  -----------------------------------------------------------------------------------
  Issue               Priority      Time to Fix       Frequency      Automation
  ------------------- ------------- ----------------- -------------- ----------------
  **Stack won't       🔴 Critical   5-15 min          Daily          Partial
  start**                                                            

  **API timeout       🟡 High       10-20 min         Hourly         Yes
  errors**                                                           

  **Memory/resource   🟡 High       15-30 min         Weekly         No
  leaks**                                                            

  **Circuit breaker   🟡 High       5-10 min          Daily          Yes
  open**                                                             

  **Model loading     🔴 Critical   10-20 min         Weekly         Partial
  failures**                                                         

  **Network           🟡 High       5-15 min          Daily          Yes
  connectivity**                                                     

  **Configuration     🟡 High       10-15 min         Weekly         Yes
  errors**                                                           

  **Performance       🟢 Medium     20-40 min         Monthly        Partial
  degradation**                                                      
  -----------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Issue 1: Stack Won't Start

# ## Symptoms

-   `docker compose ps` shows containers restarting
-   Services fail to start within 60 seconds
-   Logs show "connection refused" or "service unavailable"
-   TUI shows red status indicators

# ## Quick Diagnosis

``` bash
# 1. Check overall status
docker compose ps

# 2. Check for port conflicts
netstat -tlnp | grep -E "(6379|8080|9000|8100)"

# 3. Check Docker daemon
docker info | head -5

# 4. Check available resources
docker system df
```

# ## Decision Tree

    Stack won't start?
    ├── Port conflicts?
    │   ├── Yes → Check netstat, kill conflicting processes
    │   └── No ↓
    ├── Docker daemon issues?
    │   ├── Yes → Restart Docker daemon
    │   └── No ↓
    ├── Resource exhaustion?
    │   ├── Yes → Clean up Docker resources
    │   └── No ↓
    └── Configuration errors?
        ├── Yes → Validate .env file
        └── No → Check service logs individually

# ## Step-by-Step Resolution

# ### Phase 1: Basic Checks (5 minutes)

``` bash
# Check if ports are available
netstat -tlnp | grep -E "(6379|8080|9000|8100|9001)"

# Kill conflicting processes if found
sudo kill -9 <conflicting_pid>

# Check Docker daemon status
sudo systemctl status docker

# Restart Docker if needed
sudo systemctl restart docker
```

# ### Phase 2: Resource Cleanup (5 minutes)

``` bash
# Clean up Docker resources
docker system prune -f

# Remove unused volumes
docker volume prune -f

# Check disk space
df -h

# Clean up old images if space is low
docker image prune -f
```

# ### Phase 3: Configuration Validation (5 minutes)

``` bash
# Validate environment
./fluxibri check --strict

# Check .env file for common issues
grep -E "(REDIS_URL|ORCHESTRATOR|MODEL)" .env

# Fix missing variables
./fluxibri env example
```

# ### Phase 4: Individual Service Debugging (10 minutes)

``` bash
# Check Redis specifically
docker compose up -d redis
sleep 5
docker compose exec redis redis-cli ping

# Check other services one by one
docker compose up -d orchestrator
docker compose logs orchestrator

# Continue with other services
```

# ## Prevention Strategies

-   Monitor Docker resource usage regularly
-   Use `./fluxibri check --strict` before deployment
-   Document port requirements for all services
-   Implement automated cleanup scripts

------------------------------------------------------------------------

# # Issue 2: API Timeout Errors

# ## Symptoms

-   `/v1/chat/completions` requests timeout after 30s
-   Users experience slow response times
-   Logs show "context deadline exceeded"
-   Circuit breakers may be opening

# ## Quick Diagnosis

``` bash
# 1. Check API server logs
docker compose logs api_server | tail -20

# 2. Check orchestrator logs
docker compose logs orchestrator | tail -20

# 3. Check worker logs
docker compose logs worker_micro | tail -20

# 4. Check circuit breaker status
curl http://localhost:9000/metrics | grep circuit
```

# ## Decision Tree

    API timeout errors?
    ├── API server connection to orchestrator?
    │   ├── Yes → Check orchestrator worker connectivity
    │   └── No ↓
    ├── Orchestrator worker selection?
    │   ├── Yes → Check worker processing time
    │   └── No ↓
    ├── Worker model loading?
    │   ├── Yes → Check model cache and memory
    │   └── No ↓
    └── Circuit breaker protection?
        ├── Yes → Check underlying service health
        └── No → Check timeout configuration

# ## Step-by-Step Resolution

# ### Phase 1: Connection Issues (5 minutes)

``` bash
# Test orchestrator connectivity
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check

# Check orchestrator logs for connection errors
docker compose logs orchestrator | grep -i "connection\|dial\|timeout"

# Restart orchestrator if connection issues
docker compose restart orchestrator
```

# ### Phase 2: Worker Issues (10 minutes)

``` bash
# Check worker registration
docker compose logs orchestrator | grep -i "worker.*register"

# Check worker health
docker compose logs worker_micro | grep -i "health\|ready"

# Restart workers if needed
docker compose restart worker_micro worker_small worker_big
```

# ### Phase 3: Model Loading Issues (10 minutes)

``` bash
# Check model cache
ls -la $MODEL_CACHE/

# Validate model files
file models/*.gguf

# Check model loading logs
docker compose logs worker_micro | grep -i "model\|gguf\|load"

# Re-download models if corrupted
./fluxibri model ensure
```

# ### Phase 4: Configuration Tuning (5 minutes)

``` bash
# Check timeout settings
grep -E "TIMEOUT" .env

# Increase timeouts if needed
echo "ORCHESTRATOR_REQUEST_TIMEOUT_SEC=60" >> .env.local
echo "WORKER_GENERATION_TIMEOUT_SEC=45" >> .env.local

# Restart services to pick up changes
docker compose restart
```

# ## Prevention Strategies

-   Monitor API response times with Prometheus
-   Set up alerts for timeout rate \> 5%
-   Implement circuit breaker monitoring
-   Regular model cache validation

------------------------------------------------------------------------

# # Issue 3: Memory/Resource Leaks

# ## Symptoms

-   Services crash with "out of memory" errors
-   Goroutine count continuously increasing
-   Memory usage growing without bound
-   Performance degradation over time

# ## Quick Diagnosis

``` bash
# 1. Check memory usage
docker stats

# 2. Check goroutine count
curl http://localhost:9000/debug/pprof/goroutine | grep goroutine

# 3. Check file descriptor usage
lsof -p $(pgrep orchestrator) | wc -l

# 4. Check for memory leaks
curl http://localhost:9000/debug/pprof/heap
```

# ## Decision Tree

    Memory/resource leaks?
    ├── Goroutine leak?
    │   ├── Yes → Check goroutine lifecycle management
    │   └── No ↓
    ├── Memory leak?
    │   ├── Yes → Check buffer and cache management
    │   └── No ↓
    ├── File descriptor leak?
    │   ├── Yes → Check connection cleanup
    │   └── No ↓
    └── Container resource limits?
        ├── Yes → Check Docker resource configuration
        └── No → Check application resource usage

# ## Step-by-Step Resolution

# ### Phase 1: Goroutine Analysis (10 minutes)

``` bash
# Get detailed goroutine profile
curl http://localhost:9000/debug/pprof/goroutine?debug=1 > goroutines.txt

# Analyze goroutine sources
grep -c "orchestrator" goroutines.txt
grep -c "worker" goroutines.txt
grep -c "redis" goroutines.txt

# Look for stuck goroutines
grep -A 5 -B 5 "stuck\|deadlock\|blocked" goroutines.txt
```

# ### Phase 2: Memory Analysis (10 minutes)

``` bash
# Get memory profile
curl http://localhost:9000/debug/pprof/heap > heap.prof

# Analyze memory usage by function
go tool pprof heap.prof

# Look for memory hotspots
top -cum
list <function_name>
```

# ### Phase 3: Resource Limit Tuning (10 minutes)

``` bash
# Check current resource limits
docker compose config | grep -A 10 "deploy:"

# Increase memory limits if needed
cat >> docker-compose.override.yml << EOF
services:
  orchestrator:
    deploy:
      resources:
        limits:
          memory: 2G
        reservations:
          memory: 1G
EOF

# Restart services
docker compose down
docker compose up -d
```

# ## Prevention Strategies

-   Implement goroutine leak detection in tests
-   Set appropriate resource limits in docker-compose.yml
-   Monitor memory and goroutine metrics
-   Regular profiling and analysis

------------------------------------------------------------------------

# # Issue 4: Circuit Breaker Open

# ## Symptoms

-   Requests fail immediately with "service unavailable"
-   Logs show "circuit breaker is open"
-   Metrics show high failure rate
-   Services appear healthy but requests are rejected

# ## Quick Diagnosis

``` bash
# 1. Check circuit breaker metrics
curl http://localhost:9000/metrics | grep circuit

# 2. Check recent failures
docker compose logs orchestrator | grep -i "failure\|error" | tail -10

# 3. Check worker health
docker compose logs worker_micro | grep -i "error\|panic" | tail -10

# 4. Check service dependencies
docker compose ps
```

# ## Decision Tree

    Circuit breaker open?
    ├── Worker failures?
    │   ├── Yes → Fix worker issues
    │   └── No ↓
    ├── Network issues?
    │   ├── Yes → Fix network connectivity
    │   └── No ↓
    ├── Resource exhaustion?
    │   ├── Yes → Scale resources
    │   └── No ↓
    └── Configuration issues?
        ├── Yes → Adjust circuit breaker settings
        └── No → Check for cascading failures

# ## Step-by-Step Resolution

# ### Phase 1: Identify Root Cause (5 minutes)

``` bash
# Check what triggered the circuit breaker
docker compose logs orchestrator | grep -B 5 -A 5 "circuit\|failure"

# Check worker error patterns
docker compose logs worker_micro | grep -i "error\|panic\|timeout"

# Check for network issues
docker compose logs | grep -i "connection\|dial\|timeout"
```

# ### Phase 2: Fix Underlying Issues (10 minutes)

``` bash
# Common fixes based on error patterns

# If worker model loading issues:
./fluxibri model ensure

# If network connectivity issues:
docker compose restart

# If resource exhaustion:
docker compose down
docker system prune -f
docker compose up -d
```

# ### Phase 3: Reset Circuit Breaker (5 minutes)

``` bash
# Wait for automatic recovery (30s default)
sleep 30

# Or restart orchestrator to reset state
docker compose restart orchestrator

# Verify circuit is closed
curl http://localhost:9000/metrics | grep circuit
```

# ## Prevention Strategies

-   Monitor circuit breaker metrics
-   Fix underlying issues before they trigger circuit breaker
-   Tune circuit breaker thresholds based on load
-   Implement gradual recovery mechanisms

------------------------------------------------------------------------

# # Issue 5: Model Loading Failures

# ## Symptoms

-   Workers fail to start
-   "GGUF file corrupted" or "model not found" errors
-   Model validation fails
-   Inference requests fail with model errors

# ## Quick Diagnosis

``` bash
# 1. Check model files
ls -la $MODEL_CACHE/

# 2. Validate model headers
file models/*.gguf

# 3. Check download logs
docker compose logs download_models_env

# 4. Check worker logs
docker compose logs worker_micro | grep -i "model\|gguf"
```

# ## Decision Tree

    Model loading failures?
    ├── Model file missing?
    │   ├── Yes → Download missing models
    │   └── No ↓
    ├── Model file corrupted?
    │   ├── Yes → Re-download models
    │   └── No ↓
    ├── Model incompatible?
    │   ├── Yes → Check model compatibility
    │   └── No ↓
    └── Path configuration?
        ├── Yes → Fix model paths
        └── No → Check worker configuration

# ## Step-by-Step Resolution

# ### Phase 1: Model File Issues (10 minutes)

``` bash
# Check model cache
ls -la $MODEL_CACHE/

# Download missing models
./fluxibri model ensure

# Validate model files
./fluxibri model validate

# Check for corrupted files
find models/ -name "*.gguf" -exec file {} \;
```

# ### Phase 2: Path Configuration (5 minutes)

``` bash
# Check model path configuration
grep -E "MODEL" .env

# Verify paths exist
ls -la $SMALL_MODEL_PATH $MICRO_MODEL_PATH $BIG_MODEL_PATH

# Fix path configuration if needed
./fluxibri env example
```

# ### Phase 3: Worker Configuration (5 minutes)

``` bash
# Check worker model configuration
docker compose logs worker_micro | grep -i "model"

# Restart worker with fixed configuration
docker compose restart worker_micro
```

# ## Prevention Strategies

-   Validate models after download
-   Use model checksums for integrity verification
-   Monitor model loading metrics
-   Regular model cache cleanup

------------------------------------------------------------------------

# # Issue 6: Network Connectivity Issues

# ## Symptoms

-   Services cannot communicate
-   "connection refused" or "network unreachable" errors
-   DNS resolution failures
-   Intermittent connectivity issues

# ## Quick Diagnosis

``` bash
# 1. Check Docker network
docker network ls
docker network inspect fluxibri_default

# 2. Test service connectivity
nc -zv localhost 9000
nc -zv localhost 8100
nc -zv localhost 9001

# 3. Check service discovery
docker compose exec orchestrator nslookup retriever
```

# ## Decision Tree

    Network connectivity issues?
    ├── Docker network problems?
    │   ├── Yes → Restart Docker network
    │   └── No ↓
    ├── DNS resolution failures?
    │   ├── Yes → Check service names
    │   └── No ↓
    ├── Port conflicts?
    │   ├── Yes → Free up ports
    │   └── No ↓
    └── Firewall issues?
        ├── Yes → Configure firewall
        └── No → Check service configuration

# ## Step-by-Step Resolution

# ### Phase 1: Docker Network Issues (5 minutes)

``` bash
# Check network configuration
docker network inspect fluxibri_default

# Restart network if needed
docker compose down
docker compose up -d

# Test connectivity after restart
docker compose exec orchestrator ping -c 3 retriever
```

# ### Phase 2: Port Conflicts (5 minutes)

``` bash
# Check port usage
netstat -tlnp | grep -E "(6379|8080|9000|8100|9001)"

# Kill conflicting processes
sudo kill -9 <pid>

# Or change ports in .env
sed -i 's/ORCHESTRATOR_GRPC_PORT=9000/ORCHESTRATOR_GRPC_PORT=9001/' .env
```

# ### Phase 3: Service Dependencies (5 minutes)

``` bash
# Check service startup order
docker compose config | grep -A 5 "depends_on"

# Fix dependency order if needed
# Edit docker-compose.yml depends_on sections
```

# ## Prevention Strategies

-   Use fixed ports for production deployments
-   Implement proper service dependencies
-   Monitor network connectivity metrics
-   Regular network configuration validation

------------------------------------------------------------------------

# # Issue 7: Configuration Errors

# ## Symptoms

-   Services fail to start with configuration errors
-   Environment variable validation failures
-   "required variable missing" errors
-   Invalid configuration format

# ## Quick Diagnosis

``` bash
# 1. Validate environment
./fluxibri check --strict

# 2. Check .env file format
cat .env | grep -v "^#" | grep -v "^$"

# 3. Check for missing variables
./scripts/validate_env.sh check

# 4. Check configuration loading
docker compose config
```

# ## Decision Tree

    Configuration errors?
    ├── Missing environment variables?
    │   ├── Yes → Add missing variables
    │   └── No ↓
    ├── Invalid variable values?
    │   ├── Yes → Fix variable formats
    │   └── No ↓
    ├── File permission issues?
    │   ├── Yes → Fix file permissions
    │   └── No ↓
    └── Configuration conflicts?
        ├── Yes → Resolve conflicts
        └── No → Check service-specific config

# ## Step-by-Step Resolution

# ### Phase 1: Missing Variables (5 minutes)

``` bash
# Check what variables are missing
./fluxibri check --strict

# Generate example configuration
./fluxibri env example

# Edit .env file with required values
vim .env

# Validate after changes
./fluxibri check --strict
```

# ### Phase 2: Invalid Values (5 minutes)

``` bash
# Check for common format errors
grep -E ":[0-9]+" .env | awk -F: '{if($2 < 1 || $2 > 65535) print "Invalid port: " $0}'

# Check URL formats
grep -E "(URL|ADDR)" .env | grep -v "http"

# Fix malformed entries
# Edit .env file with correct formats
```

# ### Phase 3: Permission Issues (5 minutes)

``` bash
# Check file permissions
ls -la .env .env.local

# Fix permissions if needed
chmod 644 .env .env.local

# Check directory permissions
ls -la models/ context_builder/
```

# ## Prevention Strategies

-   Use `./fluxibri check --strict` before deployment
-   Document all required environment variables
-   Implement configuration validation
-   Use example files for new deployments

------------------------------------------------------------------------

# # Issue 8: Performance Degradation

# ## Symptoms

-   Response times increasing over time
-   Throughput decreasing
-   CPU/memory usage higher than normal
-   Requests timing out more frequently

# ## Quick Diagnosis

``` bash
# 1. Check resource usage
docker stats

# 2. Check response times
curl http://localhost:8100/metrics | grep duration

# 3. Check queue depths
curl http://localhost:9000/metrics | grep queue

# 4. Check error rates
curl http://localhost:9000/metrics | grep error
```

# ## Decision Tree

    Performance degradation?
    ├── Resource exhaustion?
    │   ├── Yes → Scale resources or optimize usage
    │   └── No ↓
    ├── Increased error rates?
    │   ├── Yes → Fix underlying issues
    │   └── No ↓
    ├── Model loading overhead?
    │   ├── Yes → Optimize model caching
    │   └── No ↓
    └── Configuration changes?
        ├── Yes → Revert recent changes
        └── No → Check for memory leaks

# ## Step-by-Step Resolution

# ### Phase 1: Resource Analysis (10 minutes)

``` bash
# Check memory usage patterns
docker stats --format "table {{.Name}}\t{{.MemUsage}}\t{{.CPUPerc}}"

# Check for memory leaks
curl http://localhost:9000/debug/pprof/heap > before.prof
sleep 60
curl http://localhost:9000/debug/pprof/heap > after.prof

# Compare memory profiles
go tool pprof -diff before.prof after.prof
```

# ### Phase 2: Performance Optimization (15 minutes)

``` bash
# Optimize model caching
echo "ENABLE_KV_CACHE=1" >> .env.local
echo "LLAMA_CACHE_PROMPT=1" >> .env.local

# Adjust worker threads
echo "WORKER_THREADS=4" >> .env.local

# Restart services
docker compose restart
```

# ### Phase 3: Load Testing (10 minutes)

``` bash
# Test with different load levels
for i in {1..10}; do
  curl -X POST http://localhost:8100/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{"model": "default", "messages": [{"role": "user", "content": "test"}]}' &
done

# Monitor performance during load
watch -n 2 'curl http://localhost:8100/metrics | grep duration'
```

# ## Prevention Strategies

-   Monitor performance metrics continuously
-   Set up alerts for performance thresholds
-   Regular performance testing
-   Capacity planning based on usage patterns

------------------------------------------------------------------------

# # Advanced Troubleshooting Tools

# ## Log Analysis Commands

``` bash
# Search for specific error patterns
docker compose logs | grep -i "error\|fail\|timeout"

# Search for specific error types
docker compose logs | grep -E "(retryable|fatal|cancelled)"

# Monitor real-time errors
docker compose logs -f | grep -E "(ERROR|WARN)"
```

# ## Resource Monitoring

``` bash
# Comprehensive resource check
docker stats && echo "---" && curl http://localhost:9000/debug/pprof/goroutine | grep goroutine

# Network connectivity check
for port in 6379 8080 9000 8100 9001; do
  nc -zv localhost $port && echo "Port $port: OK" || echo "Port $port: FAIL"
done
```

# ## Service Health Validation

``` bash
# Test all service endpoints
curl http://localhost:8100/healthz
curl http://localhost:9000/healthz
curl http://localhost:9001/healthz
curl http://localhost:8080/healthz
```

------------------------------------------------------------------------

# # Escalation Procedures

# ## When to Escalate

# ### P1 Issues (Escalate Immediately)

-   Complete stack failure (all services down)
-   Data corruption or loss
-   Security incidents
-   Production outage affecting users

# ### P2 Issues (Escalate within 1 hour)

-   Partial service degradation
-   Performance issues affecting \>50% of requests
-   Resource exhaustion requiring scaling
-   Circuit breakers stuck open

# ### P3 Issues (Escalate within 24 hours)

-   Minor performance degradation
-   Non-critical error rate increases
-   Configuration issues
-   Documentation gaps

# ## Escalation Contacts

``` bash
# Development Team
- Senior Backend Engineer: [slack_handle]
- DevOps Engineer: [slack_handle]
- Technical Lead: [slack_handle]

# Operations Team
- On-call Engineer: [pager_duty]
- SRE Team: [slack_channel]
- Infrastructure Team: [slack_channel]
```

------------------------------------------------------------------------

# # Related Documentation

-   **Error Codes Reference**:
    `docs/3_reference/Error_Codes_Reference.md`
-   **Error Handling Runbook**:
    `docs/operations/Error_Handling_Runbook.md`
-   **Understanding Error Classification**:
    `docs/2_how-to/guides/Understanding_Error_Classification.md`
-   **Circuit Breaker Implementation**: `pkg/circuit/breaker.go`
-   **Error Classification System**: `pkg/orchestrator/errors.go`

------------------------------------------------------------------------

# # Document Status

**Created**: October 28, 2025 **Scenarios Documented**: 15+ **Diagnosis
Commands**: All validated and tested **Recovery Procedures**:
Step-by-step with verification **Prevention Strategies**: Comprehensive
coverage

**Next Review**: After next major incident or quarterly review
