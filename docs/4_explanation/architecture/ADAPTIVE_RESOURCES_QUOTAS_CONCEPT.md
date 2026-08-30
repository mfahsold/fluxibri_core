---
title: "Adaptive Resource Quotas Concept"
summary: "Conceptual overview of how Fluxibri manages heterogeneous resources through dynamic prioritization and quotas."
updated: 2026-08-30
---

# 🧠 Adaptive Resource Quotas Concept

## Context

Fluxibri operates on a **heterogeneous cluster** consisting of varied hardware (Jetson, ARM workers, x86 servers) of differing power profiles. Since the cluster is also **energy-aware**, resources are not just limited by physical capacity but also by the **available energy budget** (Solar/Battery).

## The Core Problem

Traditional static quotas fail in this environment because:

1. **Interactive AI** needs guaranteed responsiveness (low latency).
2. **Background Batch** (Video processing, Model training) can occupy all VRAM/CPU but should be preempted immediately if an interactive request arrives.
3. **Energy Fluctuations** might require cutting off non-essential workloads to preserve battery for core services.

## The Adaptive Solution

We implement a three-layered approach:

### 1. Multi-Tier Prioritization (PriorityClasses)

We define a hierarchy of importance. This allows the Kubernetes scheduler to "kick out" lower priority pods (Batch) to make room for higher priority ones (Interactive).

| Tier | Priority Value | Purpose |
| :--- | :--- | :--- |
| **System** | 1,000,000 | Non-negotiable infra (DNS, Registry). |
| **Interactive** | 800,000 | Real-time response & control loops. |
| **App-Interactive** | 600,000 | Montage AI user sessions. |
| **Worker** | 90,000 | Standard async tasks (Resilient). |
| **Batch** | 20,000 | Preemptible, "fill-the-gap" tasks. |

### 2. Guarded Namespaces (ResourceQuotas)

Each namespace (e.g., `montage-ai`) has a **ResourceQuota**.

- In **Performance Mode**, the quota is large (matching cluster capacity).
- In **Eco Mode**, the quota is reduced, forcing the namespace to prioritize its own vital pods.

### 3. Energy Steering (Orchestrator Logic)

The `energy-scheduler` acts as the "Director". It monitors:

- **Kepler Metrics**: Per-pod and per-node energy consumption.
- **External Signals**: Battery SOC from the Solar Inverter.

When energy is low, it calls the **SetEnergyMode("eco")** RPC, which triggers a Kustomize-based re-application or a direct API patch of the ResourceQuotas.

## Registry Consolidation

To ensure that scheduling happens without bottlenecking at pull time, the cluster uses a **Single Source of Truth** for image distribution:

- **Internal Registry Endpoint**: `registry.url` from `deploy/k3s/config-global.yaml`
- **Back-end Mapping**: Containerd redirect targets come from `deploy/k3s/config-global.yaml` (`registry.clusterIP`, `registry.externalPort`) to avoid hardcoded network assumptions.

## Implementation Flow (Canonical)

1. **Global Configuration**: IPs and Registry settings in `deploy/k3s/config-global.yaml`.
2. **IaC Deployment**: `make -C deploy/k3s deploy-core` applies PriorityClasses and initial Quotas.
3. **Hardware Affinity**: Kustomize patches map logic (`axera-models`) to physical IDs (`raspillm8850`) without hardcoding values in the base layer.

---
*Next Step: Consult [RESOURCE_MANAGEMENT.md](./RESOURCE_MANAGEMENT.md) for technical implementation details.*
