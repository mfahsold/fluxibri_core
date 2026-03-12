---
title: "Service Endpoints Reference"
summary: "Canonical service endpoints and configuration constants for Fluxibri cluster"
updated: 2026-02-21
---

# Service Endpoints Reference

This document is the **single source of truth** for all service endpoints, ports, and configuration constants used throughout the Fluxibri cluster.

---

## Container Registry

| Context | Endpoint | Notes |
| :--- | :--- | :--- |
| **ClusterIP (in-cluster)** | `registry.registry.svc.cluster.local:5000` | Use from pods |
| **NodePort (external)** | `<node-ip>:30500` | Use from dev machines |
| **Legacy alias** | `registry.registry.svc.cluster.local:5000` | Deprecated, use above |

**Getting the actual endpoint:**
```bash
# Option 1: From inside a pod (ClusterIP)
REGISTRY_IP=$(kubectl get svc -n registry registry \
  -o jsonpath='{.spec.clusterIP}')
echo "Registry: http://${REGISTRY_IP}:5000"

# Option 2: Get NodePort and any node's IP (from external machine)
REGISTRY_NODEPORT=$(kubectl get svc -n registry registry \
  -o jsonpath='{.spec.ports[0].nodePort}')
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
echo "Registry: http://${NODE_IP}:${REGISTRY_NODEPORT}"

# Option 3: Auto-detect by trying all nodes
for node in $(kubectl get nodes -o jsonpath='{.items[*].status.addresses[?(@.type=="InternalIP")].address}'); do
    if curl -s --max-time 2 "http://${node}:30500/v2/_catalog" >/dev/null 2>&1; then
        REGISTRY="${node}:30500"
        echo "Found registry at: $REGISTRY"
        break
    fi
done
```

---

## LLM Inference (llama-box Fleet)

| Context | Endpoint | Notes |
| :--- | :--- | :--- |
| **Unified Proxy** | `litellm.llama-box-system.svc.cluster.local:4000` | **Recommended proxy for all apps** |

---

## AI Agent Integration (MCP Servers)

| Component | Endpoint / Port | Transport | Notes |
| :--- | :--- | :--- | :--- |
| **cognee-mcp-user-proxy** | `cognee-mcp-user-proxy.default.svc.cluster.local:8010/sse` | SSE | **Eternal Memory** (GraphRAG user proxy) |
| **mcp-filesystem** | Pod: `mcp-filesystem` | Stdio | Filesystem access (via kubectl) |
| **mcp-fetch** | Pod: `mcp-fetch` | Stdio | Web fetching (via kubectl) |
| **mcp-git** | Pod: `mcp-git` | Stdio | Git operations (via kubectl) |
| **mcp-searxng** | Pod: `mcp-searxng` | Stdio | Local search (via kubectl) |

**Connecting to Eternal Memory (Manual Test):**
```bash
# Verify SSE endpoint
curl -v http://cognee-mcp-user-proxy.default.svc.cluster.local:8010/sse
```

---

## LLM Tier Details (Direct Access)

| Tier | Internal DNS | NodePort | Description |
| :--- | :--- | :--- | :--- |
| **Eco** | `llama-box-api-eco.llama-box-system.svc.cluster.local:8080` | `:30081` | 0.5B CPU Model (Logic/Veris) |
| **Perf** | `llama-box-api-performance.llama-box-system.svc.cluster.local:8080` | `:30082` | 2B-VL Vision Model (Interactive) |
| **Dist** | `llama-box-api-distributed.llama-box-system.svc.cluster.local:8080` | `:30083` | 32B Reasoning Model (Research) |
| **Memory** | `cognee-mcp-user-proxy.default.svc.cluster.local:8010/sse` | - | MCP server (SSE transport) |
| **Workflow** | `n8n.llama-box-system.svc.cluster.local:5678` | - | n8n automation hub |
| **Database** | `postgres-n8n.llama-box-system.svc.cluster.local:5432` | - | Postgres backend |
| **Legacy** | `llama-box-api-eco.llama-box-system.svc.cluster.local:8080` | - | Alias to Eco |

### Local Access from Outside Cluster

**Important:** The internal DNS names (like `llama-box-api-eco.llama-box-system.svc.cluster.local:8080`) only work from within the Kubernetes cluster, not from your local machine.

To access services from your local machine, use the **NodePort service** instead:

```bash
# Eco service (0.5B CPU model)
http://<any-node-ip>:30080

# Example with control plane IP
http://192.168.1.12:30080

# Available node IPs:
# - 192.168.1.12 (raspillm8850 - control plane)
# - 192.168.1.157 (codeai-esprimo-q958)
# - 192.168.1.179 (codeai-fluxibriserver)
# - 192.168.1.237 (codeai-thinkpad-t14s-gen-6)
# - 192.168.1.37 (codeai-worker-amd64)
# - 192.168.1.105 (codeaijetson-desktop)
# - 192.168.1.219 (pi-worker-1)
```

**Why this works:**
- `llama-box-api-eco` is a ClusterIP service (only accessible within cluster)
- `llama-box-api-external` is a NodePort service with `nodePort: 30080`
- The NodePort service routes to the eco deployment when it's running
- NodePort services are accessible from any node's IP address on the specified port

**OpenAI-compatible API paths:**

- Health: `GET /health`
- Models: `GET /v1/models`
- Chat: `POST /v1/chat/completions` (via Proxy or direct Tier)

**Go/Python usage:**

```python
import os

# Targeting the Unified Proxy (Recommended)
from openai import OpenAI
client = OpenAI(
    base_url="http://litellm.llama-box-system.svc.cluster.local:4000/v1",
    api_key=os.environ["LITELLM_API_KEY"]
)
```

---

## Kubernetes Namespaces

| Namespace | Purpose |
| :--- | :--- |
| `registry` | Docker registry |
| `llama-box-system` | LLM inference fleet, LiteLLM proxy, n8n, Open WebUI |
| `montage-ai` | Cross-team AI application (web, workers, cGPU, Redis) |
| `monitoring` | Prometheus, Grafana, Alertmanager, node-exporters |
| `keda` | KEDA autoscaler (scale-to-zero for inference tiers) |
| `kepler-system` | Kepler energy monitoring (eBPF) |
| `search` | SearXNG search engine + MCP bridge |
| `cert-manager` | TLS certificate automation |
| `visual-chess-opener` | Visual Chess Opener static SPA |
| `kube-system` | Core K3s services, device plugins, Traefik |

---

## Common Ports

| Port | Service | Protocol |
| :--- | :--- | :--- |
| 5000 | Registry ClusterIP | HTTP |
| 30500 | Registry NodePort | HTTP |
| 8080 | LLM API ClusterIP | HTTP |
| 30080 | LLM API NodePort | HTTP |
| 50051 | RPC Worker | gRPC |
| 443 | Traefik HTTPS | HTTPS |
| 80 | Traefik HTTP | HTTP |

---

## Application Ingress (Traefik)

These endpoints are available when Traefik is operational and local DNS is configured.

| Service | Local URL | Cluster IP |
| :--- | :--- | :--- |
| **Open WebUI** | `https://openwebui.fluxibri.lan` | `open-webui.default.svc` |
| **n8n Automation** | `https://n8n.fluxibri.lan` | `n8n.default.svc` |
| **SearXNG** | `https://search.fluxibri.lan` | `searxng.search.svc` |
| **ComfyUI** | `https://comfyui.fluxibri.lan` | `comfyui.default.svc` |
| **Grafana** | `https://grafana.fluxibri.lan` | `grafana.monitoring.svc` |
| **Prometheus** | `https://prometheus.fluxibri.lan` | `prometheus.monitoring.svc` |
| **Visual Chess Opener** | `https://chess.fluxibri.lan` | `visual-chess-opener.visual-chess-opener.svc` |

NodePort fallback for Visual Chess Opener:

```bash
./scripts/ops/get-service-url.sh visual-chess-opener visual-chess-opener
```

---

## Environment Variables

Use these environment variables to configure service discovery:

| Variable | Default | Description |
|----------|---------|-------------|
| `REGISTRY_ENDPOINT` | Auto-detected | Registry push endpoint |
| `REGISTRY_NODEPORT` | `30500` | Registry NodePort |
| `LLM_API_URL` | `http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080/v1` | LLM API base URL |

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

# Test LLM inference (Discover model first)
# export OPENAI_MODEL=$(curl -s http://<node-ip>:30080/v1/models | jq -r '.data[0].id')
curl -X POST http://<node-ip>:30080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d "{\"model\":\"<model-id>\",\"messages\":[{\"role\":\"user\",\"content\":\"Hello!\"}]}"
```

## Automated Discovery (SOTA 2026)

The easiest way to find all currently reachable service endpoints is using the `fluxibri` CLI:

```bash
# Discover all external Ingress and NodePort URLs
fluxibri cluster services
```

This dynamically queries the cluster and presents a unified table of reachable URLs.

---

## Related Documentation

- [Local CI/CD & Registry Architecture](../4_explanation/Local_CI_Registry_Concept.md)
- [Developer Quickstart](../../DEVELOPER_QUICKSTART.md)
- Day-1 Deployment SOP

---

*Last updated: 2026-02-21*
