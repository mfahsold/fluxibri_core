---
title: "Adaptive Resource Quotas Concept (Issue 3337)"
summary: "Design for dynamic hardware resource allocation based on cluster energy mode"
updated: 2026-01-26
---

# Adaptive Resource Quotas (Issue 3337)

## Problem Statement

The Fluxibri cluster operates in multiple energy modes (Eco, Balanced, Performance). Static Kubernetes `ResourceQuotas` and `LimitRanges` do not account for these transitions, leading to either underutilization (in Performance mode) or power-budget exceedance (in Eco mode). Montage-AI (Issue 3337) requires a way to request hardware resources adaptively for batch processing jobs.

## Architecture

### 1. Adaptive Quota Templates

Instead of fixed values, we define mode-specific resource tiers for critical namespaces (e.g., `montage-ai`, `llama-box-system`).

| Mode | CPU Quota (montage-ai) | Memory Quota | GPU Allowance |
| :--- | :--- | :--- | :--- |
| **Eco** | 2 CPUs | 4Gi | Minimized (1) |
| **Balanced** | 8 CPUs | 16Gi | Normal (2) |
| **Performance** | 32 CPUs | 64Gi | Full (8) |

### 2. Quota Management Controller

The existing `energy-scheduler` will be extended to manage Kubernetes `ResourceQuota` objects.

#### Logic flow

1. `energy-scheduler` evaluates cluster power budget (via Kepler/Prometheus).
2. Steering decision is made (e.g., Switch to **Eco**).
3. Controller triggers `kubectl patch resourcequota` (or direct API call) for tagged namespaces.
4. Kubernetes prevents new high-resource jobs from starting if they exceed the new, lower Eco quota.
5. Existing jobs continue but may be throttled or preempted if PriorityClasses are configured.

## Implementation Roadmap

### Phase 1: Tagging & Templates

- Add labels to namespaces that should have adaptive quotas: `fluxibri.ai/adaptive-quota: "true"`.
- Define the templates in a ConfigMap within the `kube-system` or `default` namespace.

### Phase 2: Controller Implementation (Go)

- Extend `cmd/energy-scheduler/main.go` to include a `K8sClient`.
- Implement `ApplyAdaptiveQuotas(mode string)` function.
- Update the steering callback to execute this function after the gRPC call to the Orchestrator.

### Phase 3: Integration with Montage-AI

- Migrate Montage-AI jobs to use the `montage-ai` namespace with the adaptive label.
- Verify that `render-jobs` fail to schedule or wait in queue when the cluster is in Eco mode.

## Security & RBAC

The `energy-scheduler` ServiceAccount requires permissions to `get/patch` `resourcequotas` and `limitranges` cluster-wide.

```yaml
kind: ClusterRole
apiVersion: rbac.authorization.k8s.io/v1
metadata:
  name: energy-scheduler-quota-manager
rules:
- apiGroups: [""]
  resources: ["resourcequotas", "limitranges", "namespaces"]
  verbs: ["get", "list", "watch", "patch", "update"]
```

## Overcommitment & Dynamic Scaling (SOTA)

Adaptive Quotas sind nur eine Säule der Ressourcenverwaltung. Um Overcommitment sicher zu handhaben und "Parken" von Services zu erlauben, nutzen wir zwei weitere Mechanismen:

### 1. Priority-Based Preemption (Native K8s)

Anstatt Services manuell zu löschen, nutzen wir `PriorityClasses`.

- **Inference** (High Priority) kann **Batch-Jobs** (Low Priority) jederzeit verdrängen.
- Services können im Cluster "hinterlegt" bleiben, blockieren aber keine Kapazität, wenn höher priorisierte Dienste diese anfordern.

### 2. Scale-to-Zero (KEDA)

Für Dienste wie Montage-AI oder spezialisierte Inference-Tiers ist **Scale-to-Zero** der angestrebte Standard:

- Der Service existiert als Deployment, hat aber **0 Replikate**.
- Erst bei einem Request (oder wenn der Energy-Scheduler überschüssige Sonnenenergie meldet) skaliert KEDA den Dienst auf **1+**.
- Dies löst das Problem des Ressourcen-Blockings komplett, ohne manuelle CLI-Eingriffe.

## Status & Next Steps

1. **Approved**: Concept for Issue 3337 is approved and partially implemented.
2. **Done**: RBAC and Templates implemented in `deploy/k3s/security/`.
3. **Done**: PriorityClasses established for task differentiation.
4. **Next**: Extend `energy-scheduler` code to dynamically patch `ResourceQuota` objects based on the logic described above.
