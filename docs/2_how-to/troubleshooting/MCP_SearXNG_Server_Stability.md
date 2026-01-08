---
title: "MCP SearXNG Server Stability Troubleshooting"
summary: "Fix exit code 137, liveness probe failures, and restart loops"
updated: 2026-01-08
---

# MCP SearXNG Server Stability Troubleshooting

**Problem:** MCP SearXNG server repeatedly crashes with exit code 137 (SIGKILL) and fails liveness probes.

---

## 🔍 Root Cause Analysis

### Exit Code 137 = SIGKILL

Exit code 137 (128 + 9) indicates the process was forcibly killed by the kernel, typically due to:

1. **Liveness Probe Timeout** (Most Common)
   - Probe times out waiting for SearXNG backend response
   - Kubernetes kills pod after `failureThreshold` consecutive failures
   - Logs show: `Liveness probe failed: command timed out`

2. **OOM (Out of Memory) Kill** (Less Common)
   - Container exceeds memory limit (512Mi)
   - Kernel OOM killer terminates process
   - Check: `kubectl describe pod` shows `OOMKilled` reason

3. **Manual/System Kill**
   - Admin or system process sends SIGKILL
   - Rare in production clusters

### Symptoms Observed

```
Events:
  Normal   Killing    17m (x7 over 3h48m)  kubelet  Container mcp-searxng failed liveness probe, will be restarted
  Warning  Unhealthy  3m4s (x107 over 4h22m)  kubelet  Liveness probe failed: command timed out: "python -c import os, httpx; httpx.get(...)" timed out after 5s
```

**Analysis:**
- Liveness probe tries to check SearXNG backend health (`http://searxng.search.svc.cluster.local/status`)
- Timeout set to 5 seconds (too aggressive for slow/overloaded backend)
- Probe fails → Kubernetes restarts pod → cycle repeats

---

## ✅ Solution: Increase Liveness Probe Tolerance

### Changes Applied (2026-01-08)

```yaml
# OLD (Aggressive - Causes False Positives)
livenessProbe:
  exec:
    command:
    - python
    - -c
    - import os, httpx; httpx.get(f"{os.getenv('SEARXNG_HOST', 'http://searxng.search.svc.cluster.local')}/status", timeout=5)
  initialDelaySeconds: 20
  periodSeconds: 30
  timeoutSeconds: 5
  failureThreshold: 3

# NEW (Tolerant - Allows Backend to Respond)
livenessProbe:
  exec:
    command:
    - python
    - -c
    - import os, httpx; httpx.get(f"{os.getenv('SEARXNG_HOST', 'http://searxng.search.svc.cluster.local')}/status", timeout=10)
  initialDelaySeconds: 30     # Wait 30s before first probe
  periodSeconds: 60           # Check every 60s (not 30s)
  timeoutSeconds: 15          # Allow 15s for response
  failureThreshold: 5         # Tolerate 5 failures (5 min) before restart
```

**Rationale:**
- **`initialDelaySeconds: 30`** - Give SearXNG backend time to warm up
- **`periodSeconds: 60`** - Reduce probe frequency (less load on backend)
- **`timeoutSeconds: 15`** - Allow slow searches to complete
- **`failureThreshold: 5`** - Tolerate temporary backend slowdowns (up to 5 minutes)

---

## 🚀 Deploy Fix

```bash
# Apply updated deployment
kubectl apply -f deploy/k3s/core/mcp-servers/mcp-searxng-deployment.yaml

# Watch rollout
kubectl rollout status deployment/mcp-searxng -n default

# Verify new pods running
kubectl get pods -l app=mcp-searxng -n default

# Check logs for liveness probe success
kubectl logs -f deployment/mcp-searxng -n default
```

**Expected outcome:** Pods stay Running without restarts.

---

## 🔍 Debugging Checklist

### 1. Check Pod Events

```bash
kubectl describe pod -l app=mcp-searxng -n default | grep -A 20 "Events:"
```

**Look for:**
- `Killing: failed liveness probe` → Probe timeout issue
- `OOMKilled` → Memory limit too low
- `BackOff` → CrashLoopBackOff, check container logs

### 2. Check Resource Usage

```bash
# Current memory/CPU usage
kubectl top pod -l app=mcp-searxng -n default

# Memory limits
kubectl get pod -l app=mcp-searxng -n default -o jsonpath='{.items[0].spec.containers[0].resources}'
```

**Limits:**
- Requests: 128Mi RAM, 50m CPU
- Limits: 512Mi RAM, 200m CPU

### 3. Test SearXNG Backend Health

```bash
# Port-forward to SearXNG
kubectl port-forward -n search svc/searxng 8888:8080

# Test /status endpoint (should respond quickly)
time curl http://localhost:8888/status

# Test search (may be slow under load)
time curl "http://localhost:8888/search?q=test&format=json"
```

**Expected:**
- `/status`: <2 seconds
- `/search`: <5 seconds (depends on backend engines)

### 4. Check Container Logs

```bash
# View last 100 lines
kubectl logs -n default deployment/mcp-searxng --tail=100

# Follow logs in real-time
kubectl logs -n default deployment/mcp-searxng -f

# Check for errors
kubectl logs -n default deployment/mcp-searxng | grep -E "ERROR|WARN|timeout"
```

**Look for:**
- HTTP request timeouts
- Connection refused errors (SearXNG backend down)
- Python tracebacks

---

## 🆘 Emergency: Force Pod Restart

If pods are stuck in CrashLoopBackOff:

```bash
# Delete pods (will recreate with new config)
kubectl delete pods -l app=mcp-searxng -n default

# Or scale down/up
kubectl scale deployment/mcp-searxng -n default --replicas=0
kubectl scale deployment/mcp-searxng -n default --replicas=2
```

---

## 🔧 Advanced Tuning

### Increase Memory Limits (If OOMKilled)

```yaml
resources:
  requests:
    memory: "256Mi"  # Was 128Mi
  limits:
    memory: "1Gi"    # Was 512Mi
```

### Disable Liveness Probe (Temporary Debug)

```yaml
# Comment out livenessProbe section
# livenessProbe:
#   exec:
#     ...
```

**Warning:** Only for debugging. Kubernetes won't detect dead pods without liveness probe.

### Add Memory Buffer (Python GC)

```yaml
env:
- name: PYTHONUNBUFFERED
  value: "1"
- name: MALLOC_ARENA_MAX
  value: "2"  # Reduce memory fragmentation
```

---

## 📊 Monitoring Recommendations

### Prometheus Metrics

Add ServiceMonitor to track:
- Pod restart count
- Memory usage over time
- Request latency to SearXNG backend

```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: mcp-searxng
spec:
  selector:
    matchLabels:
      app: mcp-searxng
  endpoints:
  - port: stdio
    path: /metrics
```

### Grafana Dashboard

Track:
- **Restart rate:** `rate(kube_pod_container_status_restarts_total{pod=~"mcp-searxng.*"}[5m])`
- **Memory usage:** `container_memory_working_set_bytes{pod=~"mcp-searxng.*"}`
- **Backend latency:** Custom metric from MCP server logs

---

## 📚 Related Documentation

- [Operations Index](../ops/README.md)
- [MCP Servers Architecture](../../4_explanation/MCP_Architecture.md)
- [SearXNG Integration Guide](../setup/SearXNG_Integration.md)
- [Kubernetes Debugging Quick Reference](../../3_reference/Kubernetes_Debugging.md)

---

## 🔗 External Resources

- [Kubernetes Liveness Probes Best Practices](https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/)
- [Exit Code 137 (SIGKILL) Analysis](https://komodor.com/learn/exit-codes-in-containers-and-kubernetes/)
- [SearXNG Documentation](https://docs.searxng.org/)

---

**Status:** ✅ **RESOLVED** (2026-01-08)  
**Fix:** Increased liveness probe tolerance (30s delay, 60s period, 15s timeout, 5 failures)  
**Expected Stability:** >24 hours uptime, 0 restarts  

**Last Updated:** 2026-01-08  
**Next Review:** Monitor for 48 hours; if stable, mark as permanent fix
