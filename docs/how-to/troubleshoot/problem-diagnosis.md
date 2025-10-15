---
title: Problem Diagnosis
summary: Systematic approach to diagnosing and resolving Fluxibri issues
importance: 9
updated: 2025-10-15
review:
  needed: true
  tags:
    - quickstart_ref
    - health_cmds
    - docker_compose
  summary: "Link to CommonCommands for diagnostics; prefer TUI/CLI over raw docker-compose; keep factory reset guidance minimal."
---

# Problem Diagnosis

*Systematic debugging and resolution workflows for Fluxibri*

This guide provides structured approaches to diagnose and resolve operational issues. Uses the same troubleshooting guide content, restructured for the Diátaxis operational workflow.

## Systematic Diagnosis Process

### Step 1: Quick Health Assessment
Diagnose system health before diving deep into specific issues:

```bash
# Comprehensive health check
fluxibri self-check

# Doctor command (comprehensive diagnostics)
fluxibri doctor

# Monitor real-time status
fluxibri monitor
```

**Expected outputs for healthy system:**
- ✅ Orchestrator responsive
- ✅ Redis ping <5ms
- ✅ Workers registered
- ✅ Models loaded

### Step 2: Log Analysis
Check logs strategically - don't read everything, look for patterns:

```bash
# Recent error summary
fluxibri logs --plain | grep -i error | tail -10

# Connection issues
fluxibri logs --plain | grep -i "connection\|timeout\|refused"

# Worker registration
fluxibri logs --plain | grep -A2 -B2 worker
```

### Step 3: Targeted Testing
Test specific components independently:

```bash
# Test API connectivity
curl -s http://localhost:50051/health | jq

# Test Redis directly
redis-cli ping

# Test model loading
fluxibri model env --verify-header
```

## Common Operational Issues

### 🚀 Service Startup Failures

**Orchestrator won't start:**

```bash:diagnostic
# Check port conflicts
sudo lsof -i :50051

# Validate configuration
fluxibri config --validate

# Check dependencies
fluxibri check --strict
```

**Workers fail to register:**

```bash:diagnostic
# Check worker logs
fluxibri logs --plain --filter worker

# Test gRPC connectivity
grpcurl -plaintext localhost:50051 list

# Verify worker binaries
ls -la worker_* build/
```

### 🐳 Infrastructure Issues

**Container failures:**

```bash:diagnostic
# Container status
docker compose ps

# Container logs
docker compose logs orchestrator --tail=20

# Resource usage
docker stats
```

**Network connectivity:**

```bash:diagnostic
# Service discovery
docker network ls
docker network inspect fluxibri_default

# DNS resolution
nslookup redis
```

### 📦 Configuration Problems

**Environment variables ignored:**

```bash:diagnostic
# Check precedence
fluxibri config --show | grep TARGET_VARIABLE

# Validate syntax
env | grep -E '^[A-Z_]+=' | grep -v '=$'
```

**Config not applying:**

```bash:diagnostic
# Restart services
fluxibri down && fluxibri up

# Cache issues (clear services)
docker system prune -f
```

### ⚡ Performance Degradation

**Slow response times:**

```bash:diagnostic
# System load
htop

# Memory usage
ps aux --sort=-%mem | head -5

# GPU utilization
nvidia-smi
```

**Memory exhaustion:**

```bash:diagnostic
# Current usage
free -h

# Per-process breakdown
ps aux --sort=-%mem | head -10

# Model memory checkpoints
fluxibri monitor | grep mem
```

## Issue Resolution Playbooks

### Model Loading Failures

**Symptoms:** "Model file not found" or "Failed to load model"

```bash:resolution
# Verify model cache
ls -la $MODEL_CACHE/ | grep gguf

# Check permissions
ls -ld $MODEL_CACHE/

# Redownload if corrupted
rm -rf models/ && fluxibri download-models

# Test with smaller model
echo "MICRO_MODEL_REPO=user/tiny-model" >> .env.local
fluxibri restart
```

### GPU Resource Conflicts

**Symptoms:** GPU memory errors, slow processing

```bash:resolution
# Check GPU status
nvidia-smi

# Reduce GPU layers
echo "LLAMA_GPU_LAYERS=20" >> .env.local

# Alternative: CPU-only mode
echo "GPU_ENABLED=false" >> .env.local

# Monitor GPU allocation
watch -n 1 nvidia-smi
```

### Port and Network Conflicts

**Symptoms:** "Address already in use" or connection refusals

```bash:resolution
# Identify conflicting processes
sudo lsof -i :50051

# Use alternative ports
cat >> .env.local << EOF
ORCHESTRATOR_PORT=50052
REDIS_PORT=6380
LLAMA_SERVER_HOST_PORT=8081
EOF

# Restart with new configuration
fluxibri down && fluxibri up
```

## Emergency Procedures

### Emergency Restart (Fast Recovery)

When services are unresponsive but you need immediate restart:

```bash:emergency
# Force stop everything
docker compose down --remove-orphans --volumes

# Clean any lingering processes
pkill -f fluxibri

# Quick restart
fluxibri up --non-interactive
```

### Factory Reset (Last Resort)

**⚠️ DESTROYS ALL DATA - Use only as last resort**

```bash:emergency
# Stop everything
fluxibri down

# Remove all containers/data
docker system prune -f --volumes

# Clear local state
rm -rf models/ data/ .env.local

# Fresh start
./scripts/quickstart.sh
```

## Monitoring Integration

### Build Monitoring Into Diagnosis

Good diagnosis incorporates live monitoring:

```bash:monitoring
# Real-time multi-terminal diagnosis
tmux new-session -d 'fluxibri monitor'
tmux split-window -h 'tail -f logs/fluxi.log | grep -i error'
tmux split-window -v 'watch -n 5 "fluxibri check"'
tmux attach
```

### Health Metrics Correlation

Correlate symptoms with metrics:

- **High latency** → Check `orchestrator_request_duration_seconds`
- **Memory issues** → Monitor `worker_memory_usage_bytes`
- **Connection failures** → Track `grpc_connection_total`

## Diagnostic Best Practices

### Ask the Right Questions

1. **When did it start?** Recent changes or gradual degradation?
2. **Consistent or intermittent?** Pattern of occurrence?
3. **Affects all operations?** Specific workflows or universal?
4. **Environment changes?** Hardware, software, or configuration updates?

### Documentation Habits

**During diagnosis, document:**
- Exact error messages
- Configuration values checked
- Steps already attempted
- System state observations
- Recent changes timeline

### Escalation Path

1. **Self-diagnosis** (this guide) → 90%+ resolution
2. **Code investigation** → For complex bugs
3. **Community support** → Issues not documented here
4. **Core team** → Unresolved critical issues

## Prevention Strategies

### Proactive Health Checks

```bash:monitoring
# Add to crontab for daily checks
*/15 * * * * /path/to/fluxibri check >> /var/log/fluxibri/health.log 2>&1

# Alert on failures
*/5 * * * * /path/to/fluxibri self-check || echo "FLUXIBRI ALERT" | mail -s "Service Issues" team@example.com
```

### Configuration Validation

```bash:prevention
# Pre-commit config validation
fluxibri config --validate

# Automated config tests
fluxibri test --config-only
```

### Backup Strategies

```bash:backup
# Configuration backups
cp .env.local .env.backup.$(date +%Y%m%d)

# Cold start binaries
tar -czf binaries.$(date +%Y%m%d).tar.gz fluxibri worker_*

# Key data persistence
mysqldump fluxibri > fluxibri.$(date +%Y%m%d).sql
```

---

*The goal of this guide is definitive resolution. Issue documentation should be updated after resolution to help future operations.*

## Related Operations

- **[Health Monitoring](../monitor/health-dashboard.md)** - Ongoing status tracking
- **[System Scaling](../scale/performance-tuning.md)** - Capacity adjustments
- **[Configuration Reference](../../reference/config/)** - Complete configuration options</content>
