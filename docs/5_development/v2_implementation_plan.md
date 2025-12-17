---
title: "Implementation Plan: Fluxibri v2 Stack"
summary: High-level roadmap for implementing Exo, LanceDB, Netbird, zrok, and Kepler.
updated: 2025-12-17
---

# Implementation Plan: Fluxibri v2 Stack

This document serves as the master plan for transitioning the Fluxibri cluster to the v2 "Elegant Stack". It focuses on execution steps, dependencies, and risk management.

## 1. High-Level Architecture

The v2 stack simplifies the architecture by replacing custom/complex components with modern, standard Open Source tools.

*   **Compute:** **Exo** (Distributed Inference) replaces KubeAI/Ollama.
*   **Data:** **LanceDB** (Embedded Vector DB) replaces Warp-Core.
*   **Network:** **Netbird** (Private Mesh) + **zrok** (Public Ingress) replaces Tailscale/Headscale.
*   **Energy:** **Kepler** (eBPF Metrics) + **KEDA** replaces Honey Badger.

## 2. Implementation Roadmap

### Phase 1: Foundation & Connectivity (The "Sovereign Mullet")
*Goal: Secure the perimeter and establish robust remote access.*

1.  **Security Hardening:**
    *   [x] Create Registry TLS Script (`scripts/generate_registry_certs.sh`).
    *   [x] Document Secret Encryption (`docs/2_how-to/security/k3s_secret_encryption.md`).
    *   [ ] Apply Registry Certs.
    *   [ ] Enable K3s Secret Encryption.
2.  **Netbird Deployment (Internal Mesh):**
    *   [ ] Deploy Netbird Management Server (Self-Hosted).
    *   [ ] Install Netbird Agent on all nodes (`raspillm8850`, `codeai-fluxibriserver`, etc.).
    *   [ ] Verify peer-to-peer connectivity (mesh ping).
2.  **zrok Deployment (Public Ingress):**
    *   [ ] Deploy `zrok-controller` (Self-Hosted) or configure SaaS token.
    *   [ ] Create `zrok-share` for Open WebUI (Test Access).
    *   [ ] Verify external access via public URL.
3.  **Network Isolation (Unifi):**
    *   [ ] Create VLAN 30 (AI Cluster).
    *   [ ] Move all nodes to VLAN 30.
    *   [ ] Apply Firewall Rules (Block VLAN 30 -> VLAN 10).

### Phase 2: Observability & Energy
*Goal: Visibility into power consumption for carbon-aware scheduling.*

1.  **Kepler Deployment:**
    *   [ ] Deploy Kepler DaemonSet (`deploy/k3s/core/monitoring/kepler`).
    *   [ ] Verify Prometheus metrics (`kepler_container_joules_total`).
    *   [ ] Create Grafana Dashboard for Energy Monitoring.
2.  **KEDA Integration:**
    *   [ ] Deploy KEDA Operator.
    *   [ ] Create `ScaledObject` for Exo based on Kepler metrics (optional/future).

### Phase 3: Data Layer Transformation
*Goal: Migrate from custom vector engine to standard tooling.*

1.  **LanceDB Adapter:**
    *   [ ] Implement `pkg/retriever/lancedb` (Go adapter).
    *   [ ] Create `Retriever` interface implementation.
2.  **Integration:**
    *   [ ] Update `orchestrator` to use LanceDB retriever.
    *   [ ] Verify RAG functionality with test documents.

### Phase 4: Compute Engine Swap
*Goal: Enable distributed inference across heterogeneous hardware.*

1.  **Exo Deployment:**
    *   [x] Create Manifests (`deploy/k3s/exo`).
    *   [ ] Apply Exo DaemonSet.
    *   [ ] Verify node discovery (Exo ring).
2.  **Application Migration:**
    *   [x] Update Open WebUI config (`kubeai-values-open-webui-enhanced.yaml`).
    *   [ ] Update n8n config (Env vars).
    *   [ ] Verify Chat & Workflow execution.

### Phase 5: Cleanup & Deprecation
*Goal: Remove legacy debt.*

1.  **Decommission:**
    *   [ ] Uninstall KubeAI Operator.
    *   [ ] Remove Warp-Core deployments.
    *   [ ] Remove Tailscale agents.
    *   [ ] Archive `pkg/warpstore`.

## 3. Risk Management

| Risk | Mitigation |
| :--- | :--- |
| **Network Lockout** | Maintain local SSH access via VLAN 10 until Netbird is fully verified. |
| **Data Loss** | Backup Warp-Core embeddings before migration (though re-indexing is preferred). |
| **Downtime** | Run v1 and v2 stacks in parallel (different namespaces/ports) where possible. |

## 4. Success Criteria

*   [ ] External testers can access Open WebUI via zrok URL.
*   [ ] Internal devs can access Grafana via Netbird DNS.
*   [ ] Inference runs distributed across `codeai-fluxibriserver` (AMD) and `codeaijetson-desktop`.
*   [ ] Energy metrics are visible in Grafana.
