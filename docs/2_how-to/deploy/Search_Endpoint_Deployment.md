---
title: "Search Endpoint Deployment & Configuration"
summary: "Deploy MCP SearXNG server and configure search endpoints for AI agents"
updated: 2026-01-06
---

# Search Endpoint Deployment & Configuration

## Prerequisites

- Kubernetes cluster running (K3s v1.34+)
- `kubectl` CLI configured for cluster access
- SearXNG service deployed in `search` namespace
- MCP server images built and pushed to registry

---

## Quick Deployment (5 minutes)

### Step 1: Verify SearXNG is Running

```bash
# Check SearXNG service
kubectl get pods -n search -l app=searxng

# Should see:
# NAME                    READY   STATUS    ...
# searxng-xxxxx           1/1     Running   ...
# searxng-yyyyy           1/1     Running   ...
```

### Step 2: Deploy MCP SearXNG Server

```bash
# Deploy to default namespace
kubectl apply -k deploy/k3s/core/mcp-servers/

# Verify deployment
kubectl get pods -l app=mcp-searxng

# Should see:
# NAME                       READY   STATUS    ...
# mcp-searxng-xxxxx          1/1     Running   ...
# mcp-searxng-yyyyy          1/1     Running   ...
```

### Step 3: Test Connectivity

```bash
# Port-forward for local testing
kubectl port-forward deployment/mcp-searxng 3000:3000 &

# Test MCP health
kubectl exec -it deployment/mcp-searxng -- \
  python3 -c "
import sys; sys.path.insert(0, '/app')
from mcp_searxng_server import create_app
app = create_app()
tools = [t.name for t in app._tools]
print('✓ MCP Server Ready')
print('Tools:', ', '.join(tools))
"

# Expected output:
# ✓ MCP Server Ready
# Tools: web_search, search_health
```

---

## Full Deployment Manifest

If you need to deploy manually, use this complete manifest:

### File: `deploy/k3s/core/mcp-servers/kustomization.yaml`

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

namespace: default

resources:
  - mcp-searxng-deployment.yaml
  - mcp-searxng-service.yaml

images:
  - name: mcp-searxng
    newName: 192.168.1.12:5000/fluxibri/mcp-searxng
    newTag: latest

configMapGenerator:
  - name: mcp-searxng-config
    files:
      - mcp-searxng-server.py
```

### File: `deploy/k3s/core/mcp-servers/mcp-searxng-deployment.yaml`

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-searxng
  namespace: default
  labels:
    app: mcp-searxng
    version: v1
    component: mcp-server
spec:
  replicas: 2
  strategy:
    type: RollingUpdate
    rollingUpdate:
      maxUnavailable: 1
      maxSurge: 1
  selector:
    matchLabels:
      app: mcp-searxng
  template:
    metadata:
      labels:
        app: mcp-searxng
        version: v1
      annotations:
        prometheus.io/scrape: "true"
        prometheus.io/port: "3000"
        prometheus.io/path: "/metrics"
    spec:
      serviceAccountName: default
      securityContext:
        fsGroup: 1000
      containers:
      - name: searxng
        image: mcp-searxng:latest
        imagePullPolicy: Always
        
        ports:
        - containerPort: 3000
          name: mcp
          protocol: TCP
        
        env:
        - name: SEARXNG_HOST
          value: "http://searxng"  # Service in search namespace
        - name: SEARXNG_TIMEOUT
          value: "30"              # Seconds
        - name: MCP_LOG_LEVEL
          value: "INFO"
        
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
          limits:
            cpu: 500m
            memory: 1Gi
        
        livenessProbe:
          exec:
            command:
            - python3
            - -c
            - "import sys; sys.path.insert(0, '/app'); from mcp_searxng_server import create_app; print('OK')"
          initialDelaySeconds: 10
          periodSeconds: 30
          timeoutSeconds: 5
          failureThreshold: 3
        
        readinessProbe:
          exec:
            command:
            - python3
            - -c
            - "import sys, httpx; resp = httpx.get('http://searxng:8080/status', timeout=5); assert resp.status_code == 200"
          initialDelaySeconds: 5
          periodSeconds: 10
          timeoutSeconds: 5
          failureThreshold: 2
        
        securityContext:
          runAsNonRoot: true
          runAsUser: 1000
          allowPrivilegeEscalation: false
          capabilities:
            drop:
            - ALL
            add:
            - NET_BIND_SERVICE
        
        volumeMounts:
        - name: config
          mountPath: /app
          readOnly: true
      
      affinity:
        podAntiAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
          - weight: 100
            podAffinityTerm:
              labelSelector:
                matchExpressions:
                - key: app
                  operator: In
                  values:
                  - mcp-searxng
              topologyKey: kubernetes.io/hostname
      
      terminationGracePeriodSeconds: 30
      
      volumes:
      - name: config
        configMap:
          name: mcp-searxng-config
          defaultMode: 0755
```

### File: `deploy/k3s/core/mcp-servers/mcp-searxng-service.yaml`

```yaml
apiVersion: v1
kind: Service
metadata:
  name: mcp-searxng
  namespace: default
  labels:
    app: mcp-searxng
spec:
  type: ClusterIP
  ports:
  - name: mcp
    port: 3000
    targetPort: mcp
    protocol: TCP
  selector:
    app: mcp-searxng
```

---

## Configuration

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `SEARXNG_HOST` | `http://searxng` | SearXNG service URL (internal) |
| `SEARXNG_TIMEOUT` | `30` | Search timeout in seconds |
| `MCP_LOG_LEVEL` | `INFO` | Python logging level (DEBUG/INFO/WARNING/ERROR) |

**Example (Kubernetes):**
```yaml
env:
- name: SEARXNG_HOST
  value: "http://searxng"
- name: SEARXNG_TIMEOUT
  value: "60"
- name: MCP_LOG_LEVEL
  value: "DEBUG"
```

### Resource Limits

**Recommended (per pod):**
```yaml
resources:
  requests:
    cpu: 100m
    memory: 256Mi
  limits:
    cpu: 500m
    memory: 1Gi
```

**For high-traffic (>1000 req/min):**
```yaml
resources:
  requests:
    cpu: 500m
    memory: 512Mi
  limits:
    cpu: 2000m
    memory: 2Gi
```

### Scaling

**Horizontal scaling (more replicas):**
```bash
# Scale to 3 pods
kubectl scale deployment mcp-searxng --replicas=3

# Verify
kubectl get pods -l app=mcp-searxng
```

**Vertical scaling (more resources per pod):**
Edit deployment and increase `resources.limits`.

---

## AI Agent Configuration

### VSCode / GitHub Copilot

**File:** `~/.config/Code/User/settings.json`

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-search": {
          "command": "kubectl",
          "args": [
            "exec", "-i",
            "deployment/mcp-searxng",
            "--",
            "python3", "/app/mcp-searxng-server.py"
          ],
          "description": "Fluxibri web search (SearXNG)"
        }
      }
    }
  }
}
```

**Test in VSCode:**
```
Open Command Palette (Ctrl+Shift+P)
Type: "GitHub Copilot: Debug MCP"
Select "fluxibri-search"
Check connection status
```

### Claude / Cline Extension

**File:** `~/.config/cline/cline_mcp_settings.json`

```json
{
  "mcpServers": {
    "fluxibri-search": {
      "command": "kubectl",
      "args": [
        "exec", "-i",
        "deployment/mcp-searxng",
        "--",
        "python3", "/app/mcp-searxng-server.py"
      ]
    }
  }
}
```

**Test in Cline:**
```
Open Claude conversation
Message: "List available tools"
Should see: web_search, search_health
```

### Cursor / Continue.dev

**File:** `.cursor/cursor_mcp_settings.json` (in project root)

```json
{
  "mcp": {
    "servers": {
      "fluxibri-search": {
        "command": "kubectl",
        "args": [
          "exec", "-i",
          "deployment/mcp-searxng",
          "--",
          "python3", "/app/mcp-searxng-server.py"
        ]
      }
    }
  }
}
```

---

## Building the Docker Image

### Build for Single Architecture (Native)

```bash
# ARM64 (native on RPi5, Jetson)
docker build \
  -t 192.168.1.12:5000/fluxibri/mcp-searxng:latest \
  -f deploy/k3s/core/mcp-servers/Dockerfile.searxng \
  .

# Push to registry
docker push 192.168.1.12:5000/fluxibri/mcp-searxng:latest
```

### Build for Multi-Architecture (BuildKit)

```bash
# Using buildx (cross-compile for amd64+arm64)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/fluxibri/mcp-searxng:latest \
  --push \
  -f deploy/k3s/core/mcp-servers/Dockerfile.searxng \
  .
```

### Dockerfile Reference

```dockerfile
FROM python:3.13-slim

WORKDIR /app

# Install dependencies
RUN pip install --no-cache-dir \
    mcp \
    httpx \
    pydantic

# Copy server code
COPY deploy/k3s/core/mcp-servers/mcp-searxng-server.py .

# Run server
CMD ["python3", "/app/mcp-searxng-server.py"]
```

---

## Monitoring

### Health Check

```bash
# Check pod status
kubectl get pods -l app=mcp-searxng -o wide

# Check logs
kubectl logs deployment/mcp-searxng --tail=50

# Test endpoint directly
kubectl exec -it deployment/mcp-searxng -- \
  python3 -c "
import httpx
resp = httpx.get('http://searxng:8080/status', timeout=5)
print('SearXNG status:', resp.status_code)
"
```

### Prometheus Metrics (Optional)

```bash
# Port-forward Prometheus
kubectl port-forward svc/prometheus 9090:9090 &

# Query MCP server metrics
# http://localhost:9090
# Metrics: mcp_searxng_search_duration_seconds
```

---

## Troubleshooting

### Pod Crashes

**Symptom:** `CrashLoopBackOff` or `Error`

```bash
# Check logs
kubectl logs deployment/mcp-searxng

# Common issues:
# 1. SearXNG not accessible
kubectl exec -it deployment/mcp-searxng -- \
  curl http://searxng:8080/status

# 2. Python dependencies missing
kubectl exec -it deployment/mcp-searxng -- \
  pip list | grep mcp
```

### MCP Tool Not Recognized

**Symptom:** AI agent says "unknown tool"

```bash
# Verify tools are exposed
kubectl exec -it deployment/mcp-searxng -- \
  python3 -c "
import sys; sys.path.insert(0, '/app')
from mcp_searxng_server import create_app
app = create_app()
for tool in app._tools:
    print(f'✓ {tool.name}')
"

# Should show:
# ✓ web_search
# ✓ search_health
```

### Slow Searches

**Symptom:** Searches take >30 seconds

```bash
# Increase timeout
kubectl set env deployment/mcp-searxng \
  SEARXNG_TIMEOUT=60

# Check SearXNG load
kubectl exec -it -n search deployment/searxng -- \
  top -b -n 1 | head -5
```

---

## Best Practices

✅ **Run 2+ replicas** for high availability  
✅ **Set resource limits** to prevent OOMKill  
✅ **Use readiness probes** to detect failures  
✅ **Log all requests** for debugging (set MCP_LOG_LEVEL=DEBUG)  
✅ **Monitor latency** with Prometheus metrics  
✅ **Enable pod anti-affinity** to spread across nodes  

---

## Next Steps

1. **Deploy:** `kubectl apply -k deploy/k3s/core/mcp-servers/`
2. **Configure:** Add to your editor config (see above)
3. **Test:** Ask your AI agent to search the web
4. **Monitor:** Check logs and metrics
5. **Scale:** Increase replicas if needed

---

**Last Updated:** 2026-01-06  
**Status:** Production-ready  
**Maintainer:** Fluxibri Core Team
