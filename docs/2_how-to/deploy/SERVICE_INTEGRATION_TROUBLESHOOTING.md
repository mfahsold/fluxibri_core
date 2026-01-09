---
title: "Service Integration Troubleshooting Guide"
updated: 2026-01-09
---

# Service Integration Troubleshooting Guide

**Status**: ✅ Comprehensive troubleshooting reference
**Version**: 1.0 (2025-11-18)
**Audience**: DevOps, SREs, operations teams
**Scope**: Open WebUI, n8n, ComfyUI, KubeAI, Prometheus, Grafana

---

## 🎯 Quick Diagnosis Flowchart

```
"Services not working?"
         │
         ├─ Can you reach HTTP port?
         │  ├─ YES → Check environment variables
         │  └─ NO  → Check Traefik ingress / Docker network
         │
         ├─ Can you see KubeAI models?
         │  ├─ YES → Check model health
         │  └─ NO  → Verify KUBEAI_ENDPOINT / ServiceMonitor
         │
         └─ Is performance slow?
            ├─ Prometheus → Check retention/storage
            ├─ Open WebUI → Check KubeAI pod CPU/memory
            └─ n8n → Check database connection / timeout
```

---

## 🔍 Diagnosis Tools

### Essential Commands

```bash
# 1. Check all pods status
kubectl get pods -A
kubectl get pods -A --sort-by=.metadata.creationTimestamp

# 2. Check service connectivity
kubectl exec -it <pod> -- \
  curl https://kubeai.fluxibri.lan/health --insecure

# 3. Check resource usage
kubectl top nodes
kubectl top pods -A

# 4. Check ingress rules
kubectl get ingress -A
kubectl describe ingress <name> -n <namespace>

# 5. Check logs
kubectl logs -f deployment/<service> -n <namespace>
kubectl logs -f <pod> --previous  # If pod crashed

# 6. Port-forward for testing
kubectl port-forward svc/<service> <local>:<remote> -n <namespace>
```

---

## 📱 Service-Specific Issues

### Open WebUI

#### Issue 1: "No Models Showing"

```
Symptom: Open WebUI connects to KubeAI but no models in dropdown
Root causes:
  1. OPENAI_API_BASE_URL incorrect
  2. KubeAI /models endpoint fails
  3. Model names don't match expected format
```

**Diagnostic**:
```bash
# Check Open WebUI sees KubeAI endpoint
kubectl exec -it <open-webui-pod> -- \
  curl https://kubeai.fluxibri.lan/openai/v1/models -H "Content-Type: application/json"

# Expected response:
# {
#   "object": "list",
#   "data": [
#     {"id": "qwen2.5-7b", "object": "model"},
#     {"id": "qwen2.5-14b", "object": "model"},
#     ...
#   ]
# }
```

**Fix**:
```bash
# Option 1: Verify KUBEAI_ENDPOINT in Helm values
kubectl get deployment open-webui -o yaml | grep -i kubeai

# Option 2: Update Helm values and redeploy
helm upgrade kubeai <chart> \
  --set open-webui.openaiBaseApiUrl=https://kubeai.fluxibri.lan/openai/v1

# Option 3: Check KubeAI models are actually deployed
kubectl get models -n kubeai-system
kubectl get pods -n kubeai-system -l tier=small,tier=big
```

#### Issue 2: "Timeout When Generating"

```
Symptom: Chat times out after selecting model
Root causes:
  1. Model pod not running / OOMKilled
  2. Model still loading (first request after restart)
  3. Network timeout between Open WebUI and KubeAI
  4. Too many tokens requested
```

**Diagnostic**:
```bash
# Check model pod is running
kubectl get pods -n kubeai-system -l tier=small -o wide

# Check pod resources
kubectl top pod <model-pod> -n kubeai-system
# If memory high, pod may be swapping

# Check pod logs
kubectl logs <model-pod> -n kubeai-system | tail -20

# Check HTTP timeout in Open WebUI config
kubectl get configmap -n kubeai-system | grep openwebui
kubectl get configmap openwebui-config-seed -n kubeai-system -o yaml

# Look for: "timeout", "read_timeout", or similar
```

**Fix**:
```bash
# Option 1: Increase model resources
kubectl patch deployment qwen2.5-7b -n kubeai-system --patch='{
  "spec": {
    "template": {
      "spec": {
        "containers": [{
          "name": "vllm",
          "resources": {
            "limits": {"memory": "24Gi", "cpu": "8"}
          }
        }]
      }
    }
  }
}'

# Option 2: Reduce generation parameters
# In Open WebUI: Set max_tokens=200 (instead of 500)

# Option 3: Use smaller model
# Switch to qwen2.5:0.5b from qwen2.5-7b

# Option 4: Check if pod is still loading
kubectl logs qwen2.5-7b -n kubeai-system | grep -i "loading\|loaded\|ready"
# Wait for "Model loaded successfully" message
```

#### Issue 3: "Web Search Not Working"

```
Symptom: Web search feature disabled or failing
Root causes:
  1. SearxNG not running
  2. SearxNG_QUERY_URL incorrect
  3. Network routing to SearxNG blocked
```

**Diagnostic**:
```bash
# Check SearxNG is running
kubectl get pods -n default | grep searxng
# or: docker ps | grep searxng

# Test SearxNG endpoint
curl https://searxng.fluxibri.lan/search?q=test
# or: curl http://localhost:8080/search?q=test

# Check Open WebUI sees SearxNG
kubectl exec -it <open-webui-pod> -- \
  curl https://searxng.fluxibri.lan/search?q=test --insecure

# Check configuration
kubectl get configmap openwebui-config-seed -n kubeai-system -o yaml | grep -i searx
```

**Fix**:
```bash
# Option 1: Deploy SearxNG if missing
kubectl apply -f deploy/k3s/ingress-searxng.yaml

# Option 2: Update configuration
helm upgrade kubeai <chart> \
  --set open-webui.searxng_url=https://searxng.fluxibri.lan

# Option 3: Check network policy (if using)
kubectl get networkpolicies -A
# May be blocking communication
```

---

### n8n Automation

#### Issue 1: "Cannot Reach KubeAI from Workflow"

```
Symptom: HTTP Request node to KubeAI returns "connection refused"
Root causes:
  1. Wrong endpoint URL
  2. Network isolation (service can't reach ingress)
  3. TLS certificate validation failed
  4. Timeout too short
```

**Diagnostic**:
```bash
# Test from n8n pod
kubectl exec -it deployment/n8n -- \
  curl https://kubeai.fluxibri.lan/health --insecure

# Check n8n network policies
kubectl get networkpolicies -n default

# Check DNS resolution
kubectl exec -it deployment/n8n -- nslookup kubeai.fluxibri.lan

# Check HTTP node configuration in n8n
# - URL: https://kubeai.fluxibri.lan/openai/v1/chat/completions
# - Ignore SSL: true (if self-signed cert)
# - Timeout: 60s (default should work)
```

**Fix**:
```bash
# Option 1: Use internal K3s DNS instead
# In HTTP node URL: http://kubeai-gateway.kubeai-system:8080

# Option 2: Bypass ingress, use port-forward
# kubectl port-forward svc/kubeai-gateway -n kubeai-system 8080:8080
# Then use: http://localhost:8080

# Option 3: Check TLS certificate
# If self-signed: enable "Ignore SSL Problems" in HTTP node
# If Let's Encrypt: verify certificate not expired
# kubectl get certificate -A

# Option 4: Increase timeout in HTTP node
# Set to 120s instead of 60s
```

#### Issue 2: "Workflow Execution Timeout"

```
Symptom: Workflow hangs at KubeAI call, times out after 60s
Root causes:
  1. Model still loading
  2. GPU memory exhausted (swapping)
  3. Request is very long (many tokens)
  4. Network latency high
```

**Diagnostic**:
```bash
# Monitor model pod during execution
kubectl top pod <model-pod> -n kubeai-system --watch

# Check if pod is restarting
kubectl describe pod <model-pod> -n kubeai-system | grep -i restart

# Check logs for OOM errors
kubectl logs <model-pod> -n kubeai-system | grep -i "oom\|memory\|killed"

# Check network latency
kubectl exec -it deployment/n8n -- \
  time curl -w "\nTime: %{time_total}s\n" \
  http://kubeai-gateway.kubeai-system:8080/health

# If >1s, network is slow
```

**Fix**:
```bash
# Option 1: Reduce max_tokens in workflow
# In HTTP Request body: "max_tokens": 200

# Option 2: Increase HTTP node timeout
# Settings → 300s (5 minutes)

# Option 3: Use faster model
# "model": "qwen2.5-7b" instead of "qwen2.5-14b"

# Option 4: Scale model replicas
kubectl scale deployment qwen2.5-7b --replicas=3 -n kubeai-system

# Option 5: Check model pod resources
kubectl get pod <model-pod> -o yaml | grep -A5 "resources:"
# Ensure limits are not too low
```

#### Issue 3: "Webhook Not Triggering Workflow"

```
Symptom: POST to webhook URL returns 404 or times out
Root causes:
  1. Workflow not active/published
  2. Webhook URL is wrong format
  3. n8n ingress not accessible
  4. Firewall blocking request
```

**Diagnostic**:
```bash
# Check workflow is active
# n8n UI: Workflows → select workflow → "Active" toggle

# Get correct webhook URL
# n8n UI: Workflow → Webhook node → copy URL (blue button)

# Test webhook endpoint
curl -X POST https://n8n.fluxibri.lan/webhook/<workflow-id>/<webhook-path> \
  -H "Content-Type: application/json" \
  -d '{"test": true}'

# Check n8n ingress
kubectl get ingress -n default | grep n8n
kubectl describe ingress n8n-ingress

# Check Traefik logs
kubectl logs -n kube-system -l app=traefik | grep n8n
```

**Fix**:
```bash
# Option 1: Publish workflow
# n8n UI: Workflow → (three dots) → Activate

# Option 2: Check webhook configuration
# Webhook node: ensure "Respond to webhook" is set
# Path should be set (default: "/" is ok)

# Option 3: Verify public accessibility
# For external webhooks, ensure ingress is HTTPS ready
# kubectl get certificate | grep n8n

# Option 4: Add firewall rule (if using)
# If webhook caller is external IP, may need egress rule
```

---

### ComfyUI Image Generation

#### Issue 1: "CUDA Out of Memory"

```
Symptom: "CUDA out of memory" error when generating image
Root causes:
  1. SDXL model too large for GPU VRAM
  2. Batch size too large
  3. Context window too long
  4. Other pods consuming GPU memory
```

**Diagnostic**:
```bash
# Check GPU memory
kubectl exec -it <comfyui-pod> -- nvidia-smi
# Look for "Used / Total" memory

# Check other pods using GPU
kubectl get pods -n default -o json | jq '.items[] | select(.spec.containers[].resources.limits."nvidia.com/gpu")'

# Check model being used
# ComfyUI UI: Nodes → CheckpointLoader → Model name
# Then estimate VRAM: SDXL needs 24GB, smaller models need less
```

**Fix**:
```bash
# Option 1: Use smaller model
# Switch: sd_xl_base_1.0 (6.9GB) → deliberate-v6 (5.2GB)

# Option 2: Enable memory optimization
# ComfyUI launch args: --use-pytorch-cross-attention --memory-efficient-attention

# Option 3: Increase GPU allocation
# K3s deployment limits: nvidia.com/gpu: "1" → "2"

# Option 4: Reduce batch size
# Workflow: reduce num_of_images or batch_count to 1

# Option 5: Free GPU memory from other pods
# kubectl delete pod <pod> -n <namespace>
```

#### Issue 2: "Model Not Found"

```
Symptom: "Model not found" or "No checkpoint models"
Root causes:
  1. Model file not downloaded
  2. Model directory not mounted
  3. Model format unsupported
```

**Diagnostic**:
```bash
# Check ComfyUI model directory
kubectl exec -it <comfyui-pod> -- \
  ls -la /models/checkpoints/

# Expected: .safetensors or .ckpt files

# Check PVC is mounted
kubectl get pvc -n default | grep comfyui

# Check mount point exists
kubectl exec -it <comfyui-pod> -- mount | grep models
```

**Fix**:
```bash
# Option 1: Download model to PVC
kubectl exec -it <comfyui-pod> -- bash
cd /models/checkpoints
wget https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors

# Option 2: Mount PVC to host and download
kubectl get pvc
# Then mount to local machine and add files

# Option 3: Create InitContainer to download on pod start
# In K3s deployment spec: add initContainers section
```

#### Issue 3: "Open WebUI Integration Not Working"

```
Symptom: Open WebUI can't reach ComfyUI or image generation fails
Root causes:
  1. ComfyUI endpoint wrong in Open WebUI config
  2. ComfyUI service not running
  3. Network connectivity issue
```

**Diagnostic**:
```bash
# Check ComfyUI is running
kubectl get pods -n default | grep comfyui

# Check Open WebUI configuration
kubectl get configmap openwebui-config-seed -n kubeai-system -o yaml | grep -i comfy

# Test endpoint from Open WebUI pod
kubectl exec -it <open-webui-pod> -- \
  curl https://comfyui.fluxibri.lan/api/system/status

# Should return:
# {"system": {"ram_free_mb": ..., "vram_free": ...}}
```

**Fix**:
```bash
# Option 1: Update Open WebUI seed
# Edit deploy/k3s/bases/openwebui/openwebui-config-seed.json:
# "images": {
#   "engine": "comfyui",
#   "enabled": true
# },
# "comfyui": {
#   "url": "https://comfyui.fluxibri.lan"
# }
# Then rerun scripts/ops/seed_openwebui_config.sh (or re-apply the overlay)

# Option 2: Redeploy with correct config
kubectl rollout restart deployment/open-webui -n default

# Option 3: Check ComfyUI service exposure
kubectl get svc -n default | grep comfyui
kubectl describe svc comfyui
```

---

### Prometheus & Grafana

#### Issue 1: "No Data in Prometheus"

```
Symptom: Prometheus targets show "Down" or no metrics
Root causes:
  1. ServiceMonitor not created
  2. Service labels don't match selector
  3. Metrics endpoint unavailable
  4. Scrape interval too low
```

**Diagnostic**:
```bash
# Check ServiceMonitors exist
kubectl get servicemonitor -A

# Check Prometheus config
kubectl exec -it <prometheus-pod> -n monitoring -- \
  cat /etc/prometheus/prometheus.yml | grep -A10 scrape_configs

# Check targets
# Prometheus UI: Status → Targets
# Look for "Down" status and error message

# Test metrics endpoint directly
kubectl exec -it <target-pod> -- \
  curl localhost:9090/metrics

# Check pod labels match ServiceMonitor selector
kubectl get pods --show-labels | grep <pod-name>
```

**Fix**:
```bash
# Option 1: Create missing ServiceMonitor
kubectl apply -f deploy/k3s/kubeai-prometheus-rules.yaml

# Option 2: Update labels on pods
# In deployment spec: add labels matching ServiceMonitor selector

# Option 3: Fix metrics endpoint
# Ensure pod exports /metrics on expected port

# Option 4: Increase scrape interval if too low
# In Prometheus values: scrapeInterval: 30s (not 5s)
```

#### Issue 2: "Grafana Datasource Red (Unavailable)"

```
Symptom: Grafana shows red "×" for Prometheus datasource
Root causes:
  1. Prometheus service unreachable
  2. URL incorrect
  3. Authentication required
  4. TLS certificate issue
```

**Diagnostic**:
```bash
# Check Prometheus service exists
kubectl get svc -n monitoring | grep prometheus

# Check Grafana can reach Prometheus
kubectl exec -it <grafana-pod> -- \
  curl http://prometheus.monitoring:9090/api/v1/query?query=up

# Check Grafana datasource URL
# Grafana UI: Settings → Data Sources → Prometheus
# URL should be: http://prometheus-operated.monitoring.svc.cluster.local:9090

# Check Grafana logs
kubectl logs <grafana-pod> -n monitoring | grep -i "datasource\|prometheus\|error"
```

**Fix**:
```bash
# Option 1: Update Prometheus datasource URL
# In Grafana UI:
#   URL: http://prometheus-operated.monitoring.svc.cluster.local:9090
#   Click "Save & test"

# Option 2: Check Prometheus service name
kubectl get svc -n monitoring
# Use actual service name in URL

# Option 3: Port-forward if URL unreachable
kubectl port-forward -n monitoring svc/prometheus 9090:9090
# Then use: http://localhost:9090
```

#### Issue 3: "Disk Usage Growing Fast"

```
Symptom: /prometheus PVC filling up quickly
Root causes:
  1. Retention period too long
  2. Scrape interval too low
  3. Too many metrics labels
  4. Data corruption
```

**Diagnostic**:
```bash
# Check disk usage
kubectl exec -it <prometheus-pod> -n monitoring -- \
  du -sh /prometheus

# Check retention setting
kubectl get prometheus -o yaml | grep retention

# Check scrape interval
kubectl get prometheus -o yaml | grep scrapeInterval

# Estimate growth rate
# 1 hour of data = ~50MB (rough)
# 15d retention = 15 * 24 * 50MB = 18GB
```

**Fix**:
```bash
# Option 1: Reduce retention
# In prometheus-stack-values.yaml:
# retention: 7d (instead of 15d)
helm upgrade kube-prometheus-stack ... --set prometheus.prometheusSpec.retention=7d

# Option 2: Increase storage
# Edit PVC: kubectl patch pvc prometheus-... -p '{"spec":{"resources":{"requests":{"storage":"50Gi"}}}}'

# Option 3: Delete old data (if corrupted)
# kubectl delete pvc prometheus-...-db-prometheus-...
# Pod will recreate with empty DB

# Option 4: Enable compression
# Optional: use WAL compression (advanced)
```

---

## 🔗 Cross-Service Issues

### Issue: "One service down affects others"

**Example**: ComfyUI down → Open WebUI can't generate images

**Diagnostic**:
```bash
# Identify dependency chain
# Open WebUI ← KubeAI ← vLLM
# Open WebUI ← ComfyUI ← Stable Diffusion
# n8n → KubeAI
# Prometheus → All services

# Check each dependency
kubectl get pods -n kubeai-system
kubectl get pods -n default | grep comfyui
kubectl get svc -A
```

**Fix**:
```bash
# Option 1: Isolate failed service
# Set Open WebUI to use only KubeAI (disable ComfyUI)

# Option 2: Add fallbacks in n8n
# If KubeAI fails, try Ollama instead

# Option 3: Use health checks
# Ensure proper liveness/readiness probes

# Option 4: Scale replicas
# kubectl scale deployment <service> --replicas=2
# Provides redundancy
```

---

## 📊 Health Check Matrix

| Service | Health Check | Expected | Location |
|---------|---|---|---|
| **Open WebUI** | GET `/` | 200 OK | https://openwebui.fluxibri.lan |
| **n8n** | GET `/rest/health` | `{"status":"ok"}` | https://n8n.fluxibri.lan |
| **ComfyUI** | GET `/api/system/status` | `{"system":{...}}` | https://comfyui.fluxibri.lan |
| **KubeAI** | GET `/health` | 200 OK | https://kubeai.fluxibri.lan |
| **Prometheus** | GET `/api/v1/query?query=up` | JSON metrics | https://prometheus.fluxibri.lan |
| **Grafana** | GET `/api/health` | `{"status":"ok"}` | https://grafana.fluxibri.lan |

---

## 🎯 Quick Fixes Checklist

For each service issue:
- [ ] Service pod running? (`kubectl get pods`)
- [ ] Service healthy? (check logs, health endpoint)
- [ ] Endpoint accessible? (port-forward, curl test)
- [ ] Configuration correct? (check env vars, ConfigMaps)
- [ ] Resources sufficient? (`kubectl top pods`)
- [ ] Firewall/network policy blocking? (`kubectl get networkpolicies`)
- [ ] TLS certificate valid? (`kubectl get certificate`)
- [ ] Dependent services up? (check upstream services)

---

**Version**: 1.0
**Last Updated**: 2025-11-09
**Status**: ✅ Comprehensive Reference
