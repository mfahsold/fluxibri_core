---
title: "LLM Inference Stack Guide"
summary: "Pointer to canonical inference documentation (llama.cpp baseline + SGLang tool-calling migration)"
updated: 2026-03-16
---

## LLM Inference Stack Guide

> **Canonical Documentation:** [MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md)

This document serves as a pointer to the authoritative LLM inference stack documentation.

---

## Quick Reference

| Resource | Location | Description |
| -------- | -------- | ----------- |
| **Canonical Guide** | [deploy/k3s/llama-box/MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md) | Complete architecture, API, deployment, troubleshooting |
| **Tool-Calling Decision** | [docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md](../../docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md) | Runtime decision (vLLM selected) and rollout plan for cognify tool-calling |
| **RPC Testing** | [deploy/k3s/llama-box/RPC-TESTING.md](../../deploy/k3s/llama-box/RPC-TESTING.md) | Distributed inference testing procedures |
| **Build Infrastructure** | [images/llama-cpp/README.md](../../images/llama-cpp/README.md) | Multi-arch container image builds |
| **Cluster State** | [deploy/k3s/CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md) | Current node and service status |

---

## Current Stack

**Primary engine:** llama.cpp (replaced EXO in January 2026)

**Tool-calling runtime track:** vLLM for Cognee `cognify` workloads (SGLang currently blocked on gfx1100 image availability).

**Modes:**

- **Single-Node** (Production) - Each worker runs full model
- **RPC Distributed** (Stable) - Coordinator distributes layers across workers

**API Endpoints:**

- Internal: Service DNS or dynamic discovery
- External: Via NodePort or Ingress (cluster-specific)

**Quick Test:**

```bash
# Discover in-cluster endpoint
LLM_API_HOST=$(kubectl get svc -n llama-box-system llama-box-api -o jsonpath='{.spec.clusterIP}:{.spec.ports[0].port}')
curl "http://${LLM_API_HOST}/health"
curl "http://${LLM_API_HOST}/v1/models" | jq '.data[] | .id'
```

For full API usage, see [docs/2_how-to/dev/LLM_API_USAGE.md](../2_how-to/dev/LLM_API_USAGE.md).

For the current `cognify` blocker status and planned actions, see [docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md](../../docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md).

---

## Why This Redirect?

Per DRY principle, LLM stack documentation is maintained in a single canonical location:

- **[MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md)** - The authoritative source

This avoids:

- Documentation drift between multiple files
- Conflicting information
- Maintenance burden of updating multiple locations

---

## Historical Note

Prior to January 2026, the project used EXO (exolabs/exo) with vLLM for distributed inference.
EXO v0.3.0+ became MLX-only (Apple Silicon), making it incompatible with our heterogeneous cluster.
The migration to llama.cpp is documented in MIGRATION.md.

Archived EXO documentation is available in `docs/7_archive/`.

---

Last updated: 2026-03-16.
