# # Error Handling Runbook

**Document Purpose**: On-call incident response procedures for Fluxibri
production systems with clear escalation paths and resolution steps.

**Target Audience**: On-call engineers, SRE team, operations staff.

**Severity Levels**: - **🔴 P1**: Critical - Immediate escalation
required - **🟡 P2**: High - Resolve within 1 hour - **🟢 P3**: Medium -
Resolve within 24 hours - **🔵 P4**: Low - Resolve within 1 week

------------------------------------------------------------------------

# # Quick Reference: Incident Response

  Incident Type                 Severity   Response Time   Escalation
  ----------------------------- ---------- --------------- ------------
  **Complete stack failure**    🔴 P1      \< 5 min        Immediate
  **API unavailable**           🔴 P1      \< 10 min       15 min
  **High error rate (\>50%)**   🟡 P2      \< 15 min       30 min
  **Performance degradation**   🟡 P2      \< 30 min       1 hour
  **Single service failure**    🟢 P3      \< 1 hour       4 hours
  **Configuration issues**      🟢 P3      \< 2 hours      24 hours

------------------------------------------------------------------------

# # P1 Incidents: Critical Issues

# ## 1.1 Complete Stack Failure

**All services down, no API responses**

# ### Immediate Actions (0-5 minutes)

``` bash
# 1. Verify incident scope
docker compose ps

# 2. Check system resources
df -h && free -h

# 3. Check Docker daemon
sudo systemctl status docker

# 4. Quick restart attempt
docker compose restart
```

# ### Assessment (5-10 minutes)

``` bash
# Check logs for common patterns
docker compose logs | grep -i "error\|panic\|fail"

# Check resource usage
docker stats

# Check network connectivity
docker network inspect fluxibri_default
```

# ### Resolution (10-30 minutes)

``` bash
# If Docker issues:
sudo systemctl restart docker
sleep 10
docker compose up -d

# If resource exhaustion:
docker system prune -f
docker compose up -d

# If configuration corruption:
./fluxibri check --strict
# Fix any issues found, then restart
```

# ### Escalation Criteria

-   **Immediate**: If not resolved within 15 minutes
-   **Escalate to**: Senior Backend Engineer + DevOps Lead
-   **Communication**: Alert all stakeholders

# ## 1.2 API Server Unavailable

**API returns 5xx errors or timeouts**

# ### Immediate Actions (0-5 minutes)

``` bash
# 1. Check API server status
curl -f http://localhost:8100/healthz || echo "API unhealthy"

# 2. Check API server logs
docker compose logs api_server | tail -10

# 3. Check orchestrator connectivity
docker compose logs api_server | grep -i "orchestrator\|connection"
```

# ### Assessment (5-10 minutes)

``` bash
# Test orchestrator health
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check

# Check API server metrics
curl http://localhost:8100/metrics 2>/dev/null | grep -E "(error|fail)"

# Check recent requests
docker compose logs api_server | grep -i "POST\|error" | tail -5
```

# ### Resolution (10-30 minutes)

``` bash
# If orchestrator connection issue:
docker compose restart orchestrator
sleep 5
docker compose restart api_server

# If API server overload:
# Check worker availability
docker compose logs orchestrator | grep -i "worker"

# Restart workers if needed
docker compose restart worker_micro worker_small worker_big
```

# ### Escalation Criteria

-   **15 minutes**: If API not responding
-   **Escalate to**: Backend Engineer on-call
-   **Communication**: Notify service owners

------------------------------------------------------------------------

# # P2 Incidents: High Priority Issues

# ## 2.1 High Error Rate (\>50%)

**API returning frequent 5xx errors**

# ### Immediate Actions (0-5 minutes)

``` bash
# 1. Check error metrics
curl http://localhost:8100/metrics | grep error

# 2. Check recent logs
docker compose logs --tail=50 | grep -i "error\|fail"

# 3. Check circuit breaker status
curl http://localhost:9000/metrics | grep circuit
```

# ### Assessment (5-15 minutes)

``` bash
# Identify error patterns
docker compose logs | grep -o '"error":[^,]*' | sort | uniq -c

# Check worker health
docker compose logs worker_micro | grep -i "error\|panic" | tail -10

# Check resource usage
docker stats | grep -v "CONTAINER ID"
```

# ### Resolution (15-45 minutes)

``` bash
# If circuit breaker open:
# Wait for automatic recovery (30s) or restart affected service
docker compose restart worker_micro

# If worker issues:
# Check model loading
docker compose logs worker_micro | grep -i "model\|gguf"

# Restart with fresh models if needed
./fluxibri model ensure
docker compose restart worker_micro

# If resource issues:
# Check memory/CPU usage
docker stats
# Restart services if resources exhausted
```

# ### Escalation Criteria

-   **30 minutes**: If error rate still \>25%
-   **Escalate to**: Senior Engineer + Team Lead
-   **Communication**: Update incident channel

# ## 2.2 Performance Degradation

**Response times \>30s or throughput \<50%**

# ### Immediate Actions (0-10 minutes)

``` bash
# 1. Check current performance
curl http://localhost:8100/metrics | grep duration

# 2. Check resource usage
docker stats

# 3. Check queue depths
curl http://localhost:9000/metrics | grep queue
```

# ### Assessment (10-20 minutes)

``` bash
# Identify bottlenecks
# Check worker processing
docker compose logs worker_micro | grep -i "generate\|token"

# Check model loading times
docker compose logs worker_micro | grep -i "load\|cache"

# Check memory usage patterns
curl http://localhost:9000/debug/pprof/heap | head -20
```

# ### Resolution (20-50 minutes)

``` bash
# If model loading slow:
# Enable model caching
echo "ENABLE_KV_CACHE=1" >> .env.local
docker compose restart worker_micro

# If resource constrained:
# Increase memory limits
docker compose down
# Edit docker-compose.yml memory limits
docker compose up -d

# If queue backlog:
# Scale workers horizontally
docker compose up -d --scale worker_micro=2
```

# ### Escalation Criteria

-   **1 hour**: If performance not restored
-   **Escalate to**: Performance Engineer + Team Lead
-   **Communication**: Performance impact assessment

------------------------------------------------------------------------

# # P3 Incidents: Standard Issues

# ## 3.1 Single Service Failure

**One service down, others healthy**

# ### Immediate Actions (0-10 minutes)

``` bash
# 1. Identify failed service
docker compose ps | grep -v "Up"

# 2. Check service logs
docker compose logs <failed_service> | tail -20

# 3. Check dependencies
docker compose logs <failed_service> | grep -i "connection\|redis\|orchestrator"
```

# ### Assessment (10-30 minutes)

``` bash
# Service-specific diagnostics
case $SERVICE in
  "worker_micro")
    docker compose logs worker_micro | grep -i "model\|gguf"
    ;;
  "retriever")
    docker compose logs retriever | grep -i "embedding\|index"
    ;;
  "orchestrator")
    docker compose logs orchestrator | grep -i "worker\|redis"
    ;;
esac
```

# ### Resolution (30-60 minutes)

``` bash
# Restart failed service
docker compose restart <failed_service>

# Check logs after restart
sleep 10
docker compose logs <failed_service> | tail -10

# If still failing, check dependencies
# Restart dependent services
```

# ### Escalation Criteria

-   **4 hours**: If service not restored
-   **Escalate to**: Service owner + Team Lead
-   **Communication**: Service impact analysis

# ## 3.2 Configuration Issues

**Environment or configuration problems**

# ### Immediate Actions (0-5 minutes)

``` bash
# 1. Validate configuration
./fluxibri check --strict

# 2. Check .env file
cat .env | grep -v "^#" | head -10

# 3. Check for missing variables
./scripts/validate_env.sh check
```

# ### Assessment (5-15 minutes)

``` bash
# Identify configuration issues
./fluxibri check --strict --verbose

# Check environment variable loading
docker compose config | grep -A 5 "environment:"

# Check for conflicts
grep -r "REDIS_URL\|ORCHESTRATOR" .env*
```

# ### Resolution (15-45 minutes)

``` bash
# Fix identified issues
./fluxibri env example

# Edit .env file with correct values
vim .env

# Validate after changes
./fluxibri check --strict

# Restart services to pick up changes
docker compose restart
```

# ### Escalation Criteria

-   **24 hours**: If configuration not resolved
-   **Escalate to**: Configuration owner + Team Lead
-   **Communication**: Configuration impact assessment

------------------------------------------------------------------------

# # P4 Incidents: Low Priority Issues

# ## 4.1 Documentation Gaps

**Missing or incorrect documentation**

# ### Immediate Actions (0-15 minutes)

``` bash
# 1. Identify documentation gap
# Document the issue found

# 2. Check if workaround exists
grep -r "workaround\|temporary" docs/

# 3. Create temporary documentation
# Add comment in code or issue in docs
```

# ### Assessment (15-30 minutes)

``` bash
# Determine documentation scope
# Check if issue affects multiple areas
# Identify related documentation
```

# ### Resolution (30-60 minutes)

``` bash
# Update relevant documentation
# Add missing information
# Update cross-references
# Validate links work
```

# ### Escalation Criteria

-   **1 week**: If documentation not updated
-   **Escalate to**: Technical Writer + Team Lead
-   **Communication**: Documentation improvement plan

# ## 4.2 Minor Performance Issues

**Slight degradation, not user-impacting**

# ### Immediate Actions (0-30 minutes)

``` bash
# 1. Monitor current performance
curl http://localhost:8100/metrics | grep duration

# 2. Check resource usage trends
docker stats

# 3. Document baseline metrics
# Record current performance levels
```

# ### Assessment (30-60 minutes)

``` bash
# Identify root cause
# Check for gradual degradation
# Compare with historical metrics
```

# ### Resolution (1-4 hours)

``` bash
# Implement optimization
# Update configuration
# Monitor improvement
```

# ### Escalation Criteria

-   **1 week**: If performance not improved
-   **Escalate to**: Performance Engineer
-   **Communication**: Performance optimization plan

------------------------------------------------------------------------

# # Incident Response Workflow

# ## 1. Detection & Initial Assessment (0-5 minutes)

# ### Automated Detection

``` bash
# Monitor critical metrics
curl http://localhost:8100/metrics | grep -E "(error|duration|queue)"

# Check service health
for endpoint in 8100 9000 9001; do
  curl -f http://localhost:$endpoint/healthz && echo "OK" || echo "FAIL"
done
```

# ### Manual Detection

-   User reports
-   Monitoring alerts
-   Log monitoring
-   Health check failures

# ## 2. Incident Classification (5-10 minutes)

# ### Ask These Questions:

1.  **Scope**: How many services affected?
2.  **Impact**: How many users affected?
3.  **Duration**: How long has this been happening?
4.  **Pattern**: Is this recurring or new?

# ### Classification Matrix:

    Single Service Down → P3
    Multiple Services Down → P2
    All Services Down → P1
    API Unavailable → P1
    High Error Rate → P2
    Performance Issues → P2/P3

# ## 3. Initial Response (10-30 minutes)

# ### For P1/P2 Incidents:

``` bash
# 1. Acknowledge incident
echo "Incident acknowledged - investigating"

# 2. Check common causes
./scripts/diagnose_common_issues.sh

# 3. Attempt quick fixes
# Based on diagnosis results

# 4. Monitor progress
watch -n 10 'docker compose ps && curl http://localhost:8100/metrics | grep error'
```

# ### For P3/P4 Incidents:

``` bash
# 1. Document issue
# Create incident record

# 2. Investigate root cause
# Follow troubleshooting guide

# 3. Implement fix
# Update configuration or code

# 4. Verify resolution
# Test fix thoroughly
```

# ## 4. Resolution & Verification (30-60 minutes)

# ### Verification Steps:

``` bash
# 1. Confirm services healthy
docker compose ps | grep -v "CONTAINER ID"

# 2. Test API functionality
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "default", "messages": [{"role": "user", "content": "test"}]}'

# 3. Check metrics
curl http://localhost:8100/metrics | grep -E "(error|duration)"

# 4. Monitor logs
docker compose logs --tail=10 | grep -v "INFO"
```

# ## 5. Post-Incident Activities (60+ minutes)

# ### Documentation:

``` bash
# 1. Update incident log
# Document what happened, why, how fixed

# 2. Update troubleshooting guide
# Add new scenarios discovered

# 3. Update runbook
# Improve procedures based on learnings
```

# ### Prevention:

``` bash
# 1. Implement monitoring improvements
# Add alerts for early detection

# 2. Configuration hardening
# Fix configuration issues found

# 3. Documentation updates
# Update guides with new knowledge
```

------------------------------------------------------------------------

# # Communication Templates

# ## Initial Incident Report

    🚨 INCIDENT: [Brief description]

    Severity: [P1/P2/P3/P4]
    Time: [timestamp]
    Affected: [services/users/features]

    Current Status: Investigating
    ETA: [time estimate]

    Initial Assessment:
    - [What we know]
    - [What we're checking]
    - [Immediate actions taken]

# ## Status Updates

    📊 STATUS UPDATE: [Incident description]

    Progress:
    ✅ [Completed actions]
    🔄 [In progress actions]
    ⏳ [Pending actions]

    Current Impact: [user/business impact]
    Next Steps: [immediate next actions]

# ## Resolution Report

    ✅ RESOLVED: [Incident description]

    Root Cause: [what caused the issue]
    Resolution: [how it was fixed]
    Duration: [total time to resolve]

    Prevention:
    - [steps to prevent recurrence]
    - [monitoring improvements]
    - [documentation updates]

    Impact: [user/business impact assessment]

------------------------------------------------------------------------

# # Escalation Contacts

# ## P1/P2 Escalation (Immediate)

``` bash
# Primary On-call
- Name: [Senior Engineer]
- Slack: @username
- Phone: [phone number]
- PagerDuty: [link]

# Secondary Escalation
- Name: [Team Lead]
- Slack: @teamlead
- Phone: [phone number]

# Emergency Contacts
- DevOps Lead: [contact]
- Infrastructure: [contact]
- Security: [contact]
```

# ## P3/P4 Escalation (Business Hours)

``` bash
# Service Owners
- API Server: [team/contact]
- Orchestrator: [team/contact]
- Workers: [team/contact]
- Infrastructure: [team/contact]

# Documentation
- Technical Writers: [team/contact]
- Product Managers: [team/contact]
```

------------------------------------------------------------------------

# # Monitoring & Alerting

# ## Critical Metrics to Monitor

``` bash
# Error rates
curl http://localhost:8100/metrics | grep error_total

# Response times
curl http://localhost:8100/metrics | grep duration

# Circuit breaker status
curl http://localhost:9000/metrics | grep circuit

# Resource usage
docker stats --format "table {{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}"
```

# ## Alert Thresholds

``` bash
# P1 Alerts (Immediate)
- Error rate > 50% for > 5 minutes
- All services down
- API unavailable for > 10 minutes

# P2 Alerts (15 minutes)
- Error rate > 25% for > 15 minutes
- Response time > 30s p95
- Circuit breaker open for > 5 minutes

# P3 Alerts (1 hour)
- Error rate > 10% for > 1 hour
- Performance degradation > 20%
- Single service down > 30 minutes
```

------------------------------------------------------------------------

# # Tools & Commands Reference

# ## Service Management

``` bash
# Quick service check
docker compose ps

# Restart all services
docker compose restart

# Restart specific service
docker compose restart api_server

# View service logs
docker compose logs -f orchestrator
```

# ## Diagnostics

``` bash
# Network connectivity
docker compose exec orchestrator ping retriever

# Resource usage
docker stats

# Goroutine monitoring
curl http://localhost:9000/debug/pprof/goroutine

# Memory profiling
curl http://localhost:9000/debug/pprof/heap
```

# ## Log Analysis

``` bash
# Search for errors
docker compose logs | grep -i "error\|fail\|panic"

# Monitor specific service
docker compose logs -f api_server | grep -E "(ERROR|WARN)"

# Check recent activity
docker compose logs --tail=50 | grep -v "INFO"
```

------------------------------------------------------------------------

# # Related Documentation

-   **Error Codes Reference**:
    `docs/technical/reference/Error_Codes_Reference.md`
-   **Troubleshooting Guide**:
    `docs/technical/guides/Troubleshooting_Production.md`
-   **Understanding Error Classification**:
    `docs/technical/guides/Understanding_Error_Classification.md`
-   **Circuit Breaker Implementation**: `pkg/circuit/breaker.go`
-   **Error Classification System**: `pkg/orchestrator/errors.go`

------------------------------------------------------------------------

# # Document Status

**Created**: October 28, 2025 **Severity Levels**: 4 levels (P1-P4) with
clear criteria **Response Procedures**: Complete workflow from detection
to resolution **Escalation Paths**: Clear contacts and procedures
**Tools Reference**: All commands documented and validated

**Next Review**: After next major incident or quarterly review
