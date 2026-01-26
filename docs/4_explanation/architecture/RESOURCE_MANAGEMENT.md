---
title: "Resource Management & Adaptive Quotas"
summary: "Canonical architecture for PriorityClasses, ResourceQuotas, and Energy-Aware Scaling."
updated: 2026-01-26
---

# 🏗️ Resource Management Architecture

Fluxibri uses a multi-tier resource management strategy to ensure cluster stability, prioritize interactive AI workloads, and enable energy-aware scaling.

## 1. Priority Classes (Preemption Logic)

We define functional tiers for workloads to allow Kubernetes to preempt lower-priority tasks when resources are scarce (e.g., during low-solar periods or high-load interactive sessions).

| Class Name | Value | Description | Typical Workload |
| :--- | :--- | :--- | :--- |
| `fluxibri-system` | 1,000,000 | Critical cluster infrastructure | Monitoring, Registry, DNS |
| `fluxibri-interactive` | 800,000 | Core internal logic & control | Orchestrator, Energy-Scheduler |
| `montage-ai-interactive` | 600,000 | User-facing UI & Real-time APIs | Montage-AI Web UI |
| `montage-ai-worker` | 90,000 | Standard async processing | Video background processing |
| `montage-ai-batch` | 20,000 | Preemptible background tasks | Bulk rendering, Training |

**Canonical File**: [deploy/k3s/security/priority-classes.yaml](../../deploy/k3s/security/priority-classes.yaml)

## 2. Resource Quotas (Budgeting)

Quotas prevent a single namespace from exhausting cluster resources. We use standard labels to identify namespaces that are eligible for "Adaptive Steering".

### Labels

- `fluxibri.ai/adaptive-quota: "true"`: Flag for the `energy-scheduler` to dynamically modify quota values.

### Implementation Tiers

- **Minimal**: For auxiliary services (Registry, Monitoring).
- **GPU-Heavy**: Large buffers for VRAM and high CPU worker counts.

**Example Montage-AI Quota**:

```yaml
spec:
  hard:
    requests.cpu: "40"
    requests.memory: "80Gi"
    limits.cpu: "80"
    limits.memory: "160Gi"
```

## 3. Adaptive Scaling (KEDA)

Workloads are scaled based on energy signals (Battery %, Solar W) using KEDA Prometheus scalers.

- **Eco Mode**: High-resource tiers (e.g., 32B models) scale to zero.
- **Performance Mode**: All tiers scale up to max available workers.

## 4. Single Source of Truth Policy

- **Values**: Master values are defined in [deploy/k3s/config-global.yaml](../../deploy/k3s/config-global.yaml).
- **Manifests**: Use Kustomize components to apply quotas to namespaces.
- **Automation**: The `energy-scheduler` service is the exclusive writer for quota updates in production.

---
*See also: [ENERGY_ORCHESTRATION_COMPLETE.md](./ENERGY_ORCHESTRATION_COMPLETE.md) for the optimization engine logic.*
