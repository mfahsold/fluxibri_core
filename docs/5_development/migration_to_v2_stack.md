---
title: "Migration Plan: Fluxibri v2 Stack"
summary: Strategy for migrating to Exo, LanceDB, Netbird, and Kepler.
updated: 2025-12-17
---

# Migration Plan: Fluxibri v2 Stack

This document outlines the step-by-step migration strategy to move Fluxibri from its v1 architecture (KubeAI, Warp-Core, Tailscale, Honey Badger) to the v2 "Elegant Stack" (Exo, LanceDB, Netbird, Kepler).

## 1. Overview

| Component | v1 (Legacy) | v2 (Target) | Benefit |
| :--- | :--- | :--- | :--- |
| **Inference** | KubeAI (Ollama/vLLM) | **Exo** | Distributed inference on consumer hardware without manual sharding. |
| **Retrieval** | Warp-Core (Custom) | **LanceDB** | Standard, high-performance, hybrid search, zero maintenance. |
| **Networking** | Tailscale -> Headscale | **Netbird + zrok** | Netbird for private mesh, zrok for public sharing (Zero Trust). |
| **Energy** | Honey Badger (Custom) | **Kepler + KEDA** | Standard eBPF metrics, carbon-aware autoscaling. |

## 2. Migration Phases

### Phase 1: Infrastructure & Networking (Netbird + zrok)
1.  **Deploy Netbird Management Server:** Set up the self-hosted control plane.
2.  **Migrate Nodes:** Install Netbird agent on all cluster nodes.
3.  **Deploy zrok:** Install zrok controller for public sharing of internal services.
4.  **Replace CNI:** (Optional) Evaluate Cilium if not already using Flannel/Calico.
5.  **Decommission Tailscale:** Once all nodes are reachable via Netbird, remove Tailscale.

### Phase 2: Energy Observability (Kepler)
1.  **Deploy Kepler:** Install Kepler DaemonSet to start collecting energy metrics.
2.  **Verify Metrics:** Check Prometheus for `kepler_container_joules_total`.
3.  **Decommission Honey Badger:** Remove custom energy monitoring scripts.

### Phase 3: Retrieval Engine (LanceDB)
1.  **Implement LanceDB Adapter:** Create a new implementation of the `Retriever` interface using `lancedb-go`.
2.  **Data Migration:**
    *   **Option A (Re-index):** Re-ingest documents from source into LanceDB (Recommended for cleaner start).
    *   **Option B (Convert):** Write a script to read Warp-Core MP4 embeddings and insert into LanceDB.
3.  **Switch Traffic:** Update `orchestrator` to point to the new LanceDB retriever.
4.  **Archive Warp-Core:** Move `pkg/warpstore` to `archive/`.

### Phase 4: Inference Engine (Exo)
1.  **Deploy Exo Cluster:** Deploy Exo on all worker nodes via `deploy/k3s/exo/exo.yaml`.
2.  **Model Migration:** Download GGUF models to the shared storage accessible by Exo.
3.  **API Gateway:** Configure Exo to expose an OpenAI-compatible endpoint.
4.  **Update Orchestrator:** Point the orchestrator's LLM client to the Exo endpoint.
5.  **Decommission KubeAI:** Uninstall KubeAI operator and CRDs.

## 3. Rollback Plan

*   **Snapshots:** Take a snapshot of the K3s cluster state (etcd) before starting.
*   **Parallel Run:** Run v1 and v2 stacks in parallel where possible (e.g., run Kepler alongside Honey Badger).
*   **DNS Switch:** Use DNS or Service IP switching to cut over traffic, allowing quick reversion.

## 4. Next Steps

1.  [x] Create `deploy/k3s/exo` manifests.
2.  [x] Create `deploy/k3s/core/monitoring/kepler` manifests.
3.  [x] Create Netbird/zrok setup scripts and docs.
4.  [ ] Complete LanceDB integration in `pkg/retriever`.
5.  [ ] Execute Netbird installation on all nodes.
6.  [ ] Configure zrok token and enable public share.
