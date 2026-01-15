---
title: "SearxNG Helm Chart for Fluxibri"
updated: 2026-01-09
---

# SearxNG Helm Chart for Fluxibri

Optimized SearxNG deployment for Kubernetes with intelligent search integration.

## Features

- **Curated Search Coverage**: Builds on SearxNG default engines and boosts developer & research sources (Stack Overflow, GitHub, arXiv, PubMed).
- **JSON API Ready**: Web UI and API workloads consume the same configuration.
- **HTTP/2 + Connection Pooling**: Concurrent engine queries with tuned timeouts.
- **Built-in Rate Limiting**: Memory-based limiter blocks abusive clients without external Redis.
- **Secret Management**: Helm chart manages the SearxNG `secret_key` through Kubernetes secrets.

## Quick Start

### Install SearxNG

```bash
# Install the Helm chart
helm install searxng ./deploy/k3s/searxng -n kubeai-system

# Verify deployment
kubectl get pods -n kubeai-system -l app.kubernetes.io/name=searxng
kubectl get svc -n kubeai-system -l app.kubernetes.io/name=searxng
```

### Upgrade Existing Deployment

If you already have SearxNG running, upgrade it to use the new optimized configuration:

```bash
# Upgrade the Helm release
helm upgrade searxng ./deploy/k3s/searxng -n kubeai-system

# Restart the pod to apply new configuration
kubectl rollout restart deployment/searxng -n kubeai-system

# Wait for rollout to complete
kubectl rollout status deployment/searxng -n kubeai-system

# Verify the pod is running
kubectl get pods -n kubeai-system -l app.kubernetes.io/name=searxng
```

### Verify Configuration

```bash
# Check if JSON format is enabled
kubectl exec -n kubeai-system deployment/searxng -- grep -A 3 "formats:" /etc/searxng/settings.yml

# Should show:
#   formats:
#     - html
#     - json
#     - csv

# Test search API
curl "http://<CONTROL_PLANE_IP>:30088/search?q=kubernetes&format=json" | jq '.results | length'
# Should return: number > 0
```

## Configuration

### Settings via `values.yaml`

All key SearxNG options are driven by the `settings` block in `values.yaml`. The chart renders these values directly into `settings.yml`, keeping configuration version-controlled and reviewable.

```yaml
settings:
  use_default_settings: true
  general:
    instance_name: "Fluxibri Search"
    enable_metrics: true
  server:
    limiter: true
    secret_key: !env_var SEARXNG_SECRET
  outgoing:
    request_timeout: 3.0
    enable_http2: true
  limiter:
    search:
      rate: 8/60
      burst: 8
      block: 600
  engines:
    - name: stackoverflow
      weight: 1.5
    - name: github
      weight: 1.3
    - name: arxiv
      weight: 1.3
```

### Secret Management

The chart provisions a secret (`searxng-secret` by default) and injects it via the `!env_var SEARXNG_SECRET` tag. Update `secret.secretKey` in `values.yaml` or reference an existing secret:

```yaml
secret:
  create: true
  secretKey: "replace-me-with-a-strong-random-value"
```

### Rate Limiting and Resources

- Memory-based limiter throttles search and download requests (HTTP 429 when exceeded).
- Default resource requests/limits protect the cluster from noisy neighbours:
  - Requests: `cpu=300m`, `memory=512Mi`
  - Limits: `cpu=1`, `memory=1Gi`

### Performance Settings

The outgoing request pool, HTTP/2 support, and retries have been tuned for mixed workloads (CLI + WebUI). Adjust `settings.outgoing` for alternative latency targets.

### Customization Workflow

```bash
# Update values
vim deploy/k3s/searxng/values.yaml

# Apply changes
helm upgrade searxng ./deploy/k3s/searxng -n kubeai-system
kubectl rollout status deployment/searxng -n kubeai-system
```

## Integration with Open WebUI

### NodePort Service

The Helm chart creates a NodePort service on port 30088:

```yaml
service:
  type: NodePort
  port: 8080
  nodePort: 30088
```

### Open WebUI Configuration

Configure Open WebUI to use this SearxNG instance:

```yaml
ENABLE_RAG_WEB_SEARCH: "true"
RAG_WEB_SEARCH_ENGINE: "searxng"
SEARXNG_QUERY_URL: "http://searxng:8080/search?q=<query>&format=json"
RAG_WEB_SEARCH_RESULT_COUNT: "10"
RAG_WEB_SEARCH_CONCURRENT_REQUESTS: "10"
```

## Testing

### Manual API Tests

```bash
# Basic search
curl "http://<CONTROL_PLANE_IP>:30088/search?q=test&format=json" | jq

# Technical query (uses Stack Overflow, GitHub)
curl "http://<CONTROL_PLANE_IP>:30088/search?q=golang+error&format=json&categories=it" | jq

# Academic query (uses Google Scholar, arXiv)
curl "http://<CONTROL_PLANE_IP>:30088/search?q=machine+learning&format=json&categories=science" | jq

# Check result count
curl "http://<CONTROL_PLANE_IP>:30088/search?q=kubernetes&format=json" | jq '.results | length'
```

### Automated Tests

Run the full test suite:

```bash
./tests/api_integration_test.sh
```

## Troubleshooting

### No Search Results

```bash
# Check if JSON format is enabled
kubectl exec -n kubeai-system deployment/searxng -- grep "formats:" /etc/searxng/settings.yml -A 3

# Check logs
kubectl logs -n kubeai-system deployment/searxng --tail=50

# Verify ConfigMap
kubectl get configmap -n kubeai-system searxng-config -o yaml
```

### Pod Not Starting

```bash
# Check pod status
kubectl describe pod -n kubeai-system -l app.kubernetes.io/name=searxng

# Check events
kubectl get events -n kubeai-system --sort-by='.lastTimestamp' | grep searxng
```

### Configuration Not Applied

```bash
# Verify ConfigMap exists
kubectl get configmap -n kubeai-system searxng-config

# Check if mounted correctly
kubectl exec -n kubeai-system deployment/searxng -- ls -la /etc/searxng/

# Force pod restart
kubectl delete pod -n kubeai-system -l app.kubernetes.io/name=searxng
```

## Uninstall

```bash
# Remove the Helm release
helm uninstall searxng -n kubeai-system

# Verify removal
kubectl get all -n kubeai-system -l app.kubernetes.io/name=searxng
```

## Architecture

```
┌─────────────────┐
│   Open WebUI    │
│                 │
│  RAG Enabled    │
└────────┬────────┘
         │
         │ HTTP JSON API
         ↓
┌─────────────────┐
│    SearxNG      │
│                 │
│  Meta-Search    │
│  Engine         │
└────────┬────────┘
         │
         │ Parallel HTTP/2
         ↓
┌─────────────────────────────────┐
│  25+ Search Engines             │
│                                 │
│  • Google, Bing, DuckDuckGo    │
│  • Stack Overflow, GitHub       │
│  • Google Scholar, arXiv        │
│  • Wikipedia, Maps, News        │
└─────────────────────────────────┘
```

## References

- [SearxNG Documentation](https://docs.searxng.org/)
- [Fluxibri Documentation](../../../docs/README.md)
- [Open WebUI RAG Configuration](../../../docs/how-to/Intelligent_Search_Integration_Guide.md)

---

**Version**: v0.0.1
**Last Updated**: 2025-11-04
**Maintainer**: Fluxibri Team
