---
title: "Service Endpoints Reference"
summary: "Canonical service endpoints for Fluxibri cluster - see CLUSTER_STATE.md for live inventory"
updated: 2026-03-19
redirect_from: /docs/3_reference/Service_Endpoints.md
---

# Service Endpoints Reference

> **Single Source of Truth:** This document provides general reference patterns.
> For live node IPs, current service inventory, and fleet status, see
> **[CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md)**.

---

## In-Cluster Service Access (Kubernetes DNS)

All internal services use Kubernetes DNS: `<service>.<namespace>.svc.cluster.local`

### Core AI Stack

| Service | DNS | Port | Notes |
| :--- | :--- | :--- | :--- |
| **LiteLLM Proxy** | `litellm.llama-box-system.svc` | 4000 | Unified LLM proxy |
| **Open WebUI** | `open-webui.default.svc` | 8080 | Chat UI |
| **Cognee MCP** | `cognee-mcp.default.svc` | 8000 | MCP server |
| **Cognee REST API** | `cognee-api.default.svc` | 8011 | Search & storage API |
| **Cognee User Proxy** | `cognee-mcp-user-proxy.default.svc` | 8010 | Multi-user SSE proxy |
| **Embedding Server** | `embedding-server.default.svc` | 8080 | Vector embeddings |
| **Ingest Status API** | `ingest-status-api.default.svc` | 8090 | Ingestion bus |
| **Docling** | `docling.default.svc` | 5001 | Document parsing |
| **SearXNG** | `searxng.search.svc` | 8080 | Web search |

### LLM Inference Tiers

| Tier | DNS | Port | Description |
| :--- | :--- | :--- | :--- |
| **Eco** | `llama-box-api-eco.llama-box-system.svc` | 8080 | 0.5B CPU model |
| **Performance** | `llama-box-api-performance.llama-box-system.svc` | 8080 | 2B-VL vision model |
| **Distributed** | `llama-box-api-distributed.llama-box-system.svc` | 8080 | 7B Q4 model |

---

## External Access (Ingress / NodePort)

When accessing from outside the cluster, use the configured ingress domains or NodePort services:

```bash
# Get NodePort for a service
kubectl get svc -n <namespace> <service> -o jsonpath='{.spec.ports[0].nodePort}'

# Get any node IP
kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}'
```

### Ingress Domains (requires local DNS)

| Service | URL |
| :--- | :--- |
| Open WebUI | `https://openwebui.fluxibri.lan` |
| Cognee Visualizer | `https://cognee.fluxibri.lan` |
| SearXNG | `https://search.fluxibri.lan` |
| Grafana | `https://grafana.fluxibri.lan` |
| Prometheus | `https://prometheus.fluxibri.lan` |

> **Node IPs:** Never hardcode IPs. See [CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md) for the current node inventory.

---

## Quick Reference Commands

```bash
# Discover all services (recommended)
fluxibri cluster services

# Check registry
curl http://<registry-node>:30500/v2/_catalog

# Test LLM API
curl http://<node-ip>:30080/health

# Open WebUI health
curl http://open-webui.default.svc:8080/health
```

---

## Related Documentation

- **[CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md)** — Live node IPs and service inventory
- [Local CI/CD & Registry Architecture](../4_explanation/Local_CI_Registry_Concept.md)
- [Developer Quickstart](../../DEVELOPER_QUICKSTART.md)

---

*Last updated: 2026-03-19*
