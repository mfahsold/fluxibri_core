---
title: "Fluxibri MCP Search Integration - SOTA 2026"
updated: 2026-01-09
---

# Fluxibri MCP Search Integration - SOTA 2026

## Architecture

```
AI Agents (VSCode/Cline/Cursor)
        ↓ kubectl exec (stdio transport)
MCP Search Server (3 replicas, K8s)
        ↓ HTTP requests
SearxNG (2 replicas, K8s)
        ↓ Search aggregation
Web Search Engines (Google, DDG, Bing, etc.)
```

## Features

✅ **Privacy-First Search:** SearxNG aggregates results without tracking  
✅ **Multi-Engine:** Google, DuckDuckGo, Bing, Wikipedia, GitHub, Stack Overflow, arXiv, PyPI  
✅ **High Availability:** 2 SearxNG replicas + 3 MCP search replicas  
✅ **Rate Limited:** 100 req/min per client (Traefik middleware)  
✅ **Kubernetes-Native:** Full K8s deployment with proper scaling  
✅ **MCP Protocol:** Official Anthropic stdio transport  

## Deployment

### 1. Deploy SearxNG Search Engine

```bash
kubectl apply -f deploy/k3s/apps/search/searxng.yaml
```

**Verifies:**
- Namespace `search` created
- ConfigMap with SearxNG settings
- Deployment (2 replicas)
- Service (ClusterIP)
- IngressRoute (HTTPS with TLS)

### 2. Build MCP Search Server

```bash
docker buildx build \
  --builder secure-multiarch \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/fluxibri/mcp-search:latest \
  -f Dockerfile.mcp-search \
  --push \
  .
```

### 3. Deploy MCP Search Server

```bash
kubectl apply -f deploy/k3s/core/mcp-servers/mcp-search-deployment.yaml
```

### 4. Configure VS Code

**Add to `settings.json`:**

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-search": {
          "command": "kubectl",
          "args": [
            "exec",
            "-i",
            "-n",
            "mcp-servers",
            "deployment/mcp-search",
            "--",
            "node",
            "/app/mcp-search-wrapper.js"
          ],
          "description": "Fluxibri web search (SearxNG cluster)"
        }
      }
    }
  }
}
```

**Or use ready-made config:**

```bash
cp examples/vscode-mcp-fluxibri-search.json ~/.config/Code/User/settings.json
```

## Testing

### Test SearxNG directly

```bash
# Via kubectl port-forward
kubectl port-forward -n search svc/searxng 8080:80

# Search query
curl "http://localhost:8080/search?q=kubernetes&format=json" | jq '.results[:3]'
```

### Test MCP Search Server

```bash
# Manual stdio test
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i -n mcp-servers deployment/mcp-search -- \
  node /app/mcp-search-wrapper.js

# Search via MCP
echo '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search","arguments":{"query":"kubernetes best practices"}}}' | \
  kubectl exec -i -n mcp-servers deployment/mcp-search -- \
  node /app/mcp-search-wrapper.js
```

### Test from VS Code

1. Open Command Palette (`Ctrl+Shift+P`)
2. Type "GitHub Copilot: Reload MCP Servers"
3. Ask Copilot: "Search the web for latest Kubernetes security best practices"
4. Copilot will use `fluxibri-search` MCP server

## Monitoring

```bash
# Check SearxNG pods
kubectl get pods -n search -o wide

# Check MCP search pods
kubectl get pods -n mcp-servers -l app=mcp-search -o wide

# View SearxNG logs
kubectl logs -n search -l app=searxng -f

# View MCP search logs
kubectl logs -n mcp-servers -l app=mcp-search -f

# Check Prometheus metrics (if enabled)
curl http://searxng.search.svc.cluster.local/stats
```

## Access URLs

| Service | Internal URL | External URL |
|---------|-------------|--------------|
| SearxNG | `http://searxng.search.svc.cluster.local` | `https://search.fluxibri.lan` |
| MCP Search | `mcp-search.mcp-servers.svc.cluster.local:3000` | N/A (stdio only) |

## MCP Search Server API

### Available Tools

**1. `search`** - Web search via SearxNG

**Parameters:**
- `query` (string, required): Search query
- `category` (string, optional): Search category (`general`, `images`, `videos`, `news`, `files`, `it`, `science`)
- `engines` (string, optional): Comma-separated engine names

**Example:**

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "search",
    "arguments": {
      "query": "Python async best practices",
      "category": "it",
      "engines": "stackoverflow,github"
    }
  }
}
```

**Response:**

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "content": [{
      "type": "text",
      "text": "{\"results\": [...], \"query\": \"...\", \"number_of_results\": 123}"
    }]
  }
}
```

## Configuration

### SearxNG Settings

Edit `deploy/k3s/apps/search/searxng.yaml` ConfigMap:

```yaml
data:
  settings.yml: |
    search:
      max_page: 5          # Maximum pages to aggregate
      safe_search: 0       # 0=off, 1=moderate, 2=strict
      autocomplete: "google"
    
    engines:
      - name: google
        weight: 1
        disabled: false
```

### MCP Search Environment

Edit `deploy/k3s/core/mcp-servers/mcp-search-deployment.yaml`:

```yaml
env:
- name: SEARXNG_URL
  value: "http://searxng.search.svc.cluster.local"
- name: MAX_RESULTS
  value: "20"           # Max results per query
- name: SAFE_SEARCH
  value: "0"            # 0=off, 1=moderate, 2=strict
```

## Troubleshooting

### MCP Search not responding

```bash
# Check pod status
kubectl get pods -n mcp-servers -l app=mcp-search

# View logs
kubectl logs -n mcp-servers -l app=mcp-search --tail=50

# Restart deployment
kubectl rollout restart deployment/mcp-search -n mcp-servers
```

### SearxNG connection errors

```bash
# Check SearxNG health
kubectl exec -n search deployment/searxng -- wget -qO- http://localhost:8080/healthz

# Test from MCP pod
kubectl exec -n mcp-servers deployment/mcp-search -- \
  wget -qO- http://searxng.search.svc.cluster.local/search?q=test&format=json
```

### VS Code not finding MCP server

1. Check kubectl context: `kubectl config current-context`
2. Verify pod running: `kubectl get pods -n mcp-servers -l app=mcp-search`
3. Test manual connection: `kubectl exec -i -n mcp-servers deployment/mcp-search -- echo "test"`
4. Reload MCP in VS Code: `Ctrl+Shift+P` → "GitHub Copilot: Reload MCP Servers"

## Performance

### Resource Usage (Observed)

| Service | CPU | Memory | Replicas |
|---------|-----|--------|----------|
| SearxNG | 100m-1000m | 256Mi-1Gi | 2 |
| MCP Search | 50m-500m | 128Mi-512Mi | 3 |

### Response Times

- SearxNG search: 200-800ms (depends on upstream engines)
- MCP Search overhead: <50ms (stdio transport)
- Total latency: 250-850ms per search

### Scaling

**Horizontal scaling:**

```bash
# Scale SearxNG
kubectl scale deployment searxng -n search --replicas=4

# Scale MCP Search
kubectl scale deployment mcp-search -n mcp-servers --replicas=5
```

**Auto-scaling (HPA):**

```yaml
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: searxng-hpa
  namespace: search
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: searxng
  minReplicas: 2
  maxReplicas: 10
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 70
```

## Security

✅ **No tracking:** SearxNG doesn't log queries or IPs  
✅ **Rate limiting:** 100 req/min via Traefik middleware  
✅ **Non-root containers:** UID 1000, dropped capabilities  
✅ **Network policies:** Pods only communicate via defined services  
✅ **TLS ingress:** HTTPS only for external access  

## Comparison to Alternatives

| Feature | Fluxibri MCP Search | Google API | Brave Search API |
|---------|---------------------|------------|------------------|
| Privacy | ✅ No tracking | ❌ Tracked | ⚠️ Minimal tracking |
| Cost | ✅ Free | ❌ $5/1000 queries | ❌ $5/1000 queries |
| Multi-engine | ✅ 10+ engines | ❌ Google only | ❌ Brave only |
| Self-hosted | ✅ K8s cluster | ❌ Cloud API | ❌ Cloud API |
| MCP Native | ✅ stdio transport | ❌ Needs wrapper | ❌ Needs wrapper |
| Rate limits | ✅ 100/min (configurable) | ❌ Hard limits | ❌ Hard limits |

## Future Enhancements

- [ ] Add Firecrawl integration for web scraping
- [ ] Implement semantic search with embeddings
- [ ] Add caching layer (Redis) for frequent queries
- [ ] Support streaming responses for long searches
- [ ] Add query history and analytics (opt-in)
- [ ] Implement query rewriting for better results
- [ ] Add multi-language support beyond English

---

**Last Updated:** 2026-01-06  
**Status:** Production-ready, deployed in Fluxibri cluster  
**Access:** `kubectl` required for MCP stdio transport
