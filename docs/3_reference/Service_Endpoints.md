---
title: "Service Endpoints Reference"
summary: "Canonical service endpoints and configuration constants for Fluxibri cluster"
updated: 2026-01-20
---

# Service Endpoints Reference

This document is the **single source of truth** for all service endpoints, ports, and configuration constants used throughout the Fluxibri cluster.

---

## Container Registry

| Context | Endpoint | Notes |
|---------|----------|-------|
| **ClusterIP (in-cluster)** | `registry.container-registry.svc.cluster.local:5000` | Use from pods |
| **NodePort (external)** | `<node-ip>:30500` | Use from dev machines |
| **Legacy alias** | `registry.registry.svc.cluster.local:5000` | Deprecated, use above |

**Auto-detection pattern** (for scripts):
```bash
# Try known cluster nodes
for node in 192.168.1.16 192.168.1.240 192.168.1.157 192.168.1.237; do
    if curl -s --max-time 2 "http://${node}:30500/v2/_catalog" >/dev/null 2>&1; then
        REGISTRY="${node}:30500"
        break
    fi
done
```

---

## LLM Inference (llama-box)

| Context | Endpoint | Notes |
|---------|----------|-------|
| **ClusterIP (in-cluster)** | `llama-rpc-api.llama-box-system.svc.cluster.local:8080` | Recommended |
| **NodePort (external)** | `<node-ip>:30080` | For external access |
| **Individual workers** | `<worker-pod-ip>:50051` | Direct worker access |

**OpenAI-compatible API paths:**
- Health: `GET /health`
- Models: `GET /v1/models`
- Chat: `POST /v1/chat/completions`
- Completions: `POST /v1/completions`

**Python usage:**
```python
from openai import OpenAI
client = OpenAI(
    base_url="http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1",
    api_key="not-needed"
)
```

---

## Kubernetes Namespaces

| Namespace | Purpose |
|-----------|---------|
| `container-registry` | Docker registry |
| `llama-box-system` | LLM inference workers |
| `traefik-system` | Ingress controller |
| `ci` | Tekton CI/CD |
| `monitoring` | Prometheus/Grafana |

---

## Common Ports

| Port | Service | Protocol |
|------|---------|----------|
| 5000 | Registry ClusterIP | HTTP |
| 30500 | Registry NodePort | HTTP |
| 8080 | LLM API ClusterIP | HTTP |
| 30080 | LLM API NodePort | HTTP |
| 50051 | RPC Worker | gRPC |
| 443 | Traefik HTTPS | HTTPS |
| 80 | Traefik HTTP | HTTP |

---

## Environment Variables

Use these environment variables to configure service discovery:

| Variable | Default | Description |
|----------|---------|-------------|
| `REGISTRY_ENDPOINT` | Auto-detected | Registry push endpoint |
| `REGISTRY_NODEPORT` | `30500` | Registry NodePort |
| `LLM_API_URL` | `http://llama-rpc-api.llama-box-system.svc.cluster.local:8080` | LLM API base URL |

---

## BuildKit Configuration

For pushing to the local HTTP registry, configure `buildkitd.toml`:

```toml
[registry."<node-ip>:30500"]
  http = true
  insecure = true
```

See `buildkitd.concrete.toml` for current cluster configuration.

---

## Quick Reference Commands

```bash
# Check registry
curl http://<node-ip>:30500/v2/_catalog

# List registry images
curl http://<node-ip>:30500/v2/<image>/tags/list

# Test LLM API health
curl http://<node-ip>:30080/health

# Test LLM inference
curl -X POST http://<node-ip>:30080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'
```

---

## Related Documentation

- [Local CI/CD & Registry Architecture](../4_explanation/Local_CI_Registry_Concept.md)
- [Developer Quickstart](../DEVELOPER_QUICKSTART.md)
- [Day-1 Deployment SOP](../1_tutorials/Day1_Deployment_SOP.md)

---

*Last updated: 2026-01-20*
