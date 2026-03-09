---
title: "Cluster Requirements"
summary: "Canonical must/should/could requirements for Montage AI rollout on Fluxibri"
updated: 2026-03-09
---

# Cluster requirements

This document defines the operator-owned rollout contract for Montage AI on Fluxibri.

It is intentionally compact:

- deployment entrypoint and delivery contract live in [Montage AI Deployment Contract](../2_how-to/deploy/Montage_AI_Deployment_Contract.md)
- preview verification lives in [Preview SLO](./preview-slo.md)
- rollback mechanics live in [Rollback](./rollback.md)
- current live status lives in [Gap status 2026-03-09](./MOE_CLUSTER_GAP_STATUS_2026-03-09.md)

## Must

These are go-live blockers.

| Category | Requirement | Acceptance signal |
|---|---|---|
| Architecture | Stable control-plane plus dedicated execution classes for web, CPU worker, and GPU-capable workloads | node labels / affinity rules are present and effective |
| Images | Multi-arch images plus immutable rollout tag or digest for each release | manifest inspection passes and rollout references a non-mutable candidate |
| GPU | Required device/runtime support is present on the target nodes | target workloads schedule and start on intended GPU-capable nodes |
| Storage | Shared workload paths are backed by storage that satisfies the declared runtime semantics | PVCs are `Bound` and runtime read/write checks pass for the required access mode |
| Secrets | No hardcoded credentials or cluster-specific secrets in app manifests | sensitive values come from Secrets or sealed/external secret flow |
| Network security | Explicit network policy and ingress/TLS posture for Montage paths | namespace is not relying on broad `allow-all` as the final state |
| Observability | Logs, metrics, health probes, and alertable failure signals are available | Prometheus/Grafana can observe service health and rollout regressions |
| Scheduling | Worker scaling, retry, timeout, and resource limits are explicit | queue/scaler config exists and bounded behavior is documented |
| Rollback | Known-good image and operator rollback path are defined before rollout | tag-based rollback path is documented and usable |

## Should

These reduce rollout risk and operator toil.

| Category | Requirement | Target outcome |
|---|---|---|
| Architecture | Queue-based decoupling between web and heavy processing | front-end responsiveness is isolated from batch spikes |
| Autoscaling | KEDA or equivalent scaling policy is documented with safe defaults | no silent under-scaling or runaway worker bursts |
| Storage | End-to-end shared-storage test is automated | operators validate behavior, not only YAML |
| Observability | Montage-specific dashboards and alerts exist | queue depth, failure rate, latency, and fallback behavior are visible |
| Rollout | Canary or staged acceptance is evidence-driven | preview assets and representative workloads are exercised before promotion |

## Could

These are optimizations, not launch gates.

| Category | Requirement | Value |
|---|---|---|
| Worker classes | Specialized analysis/render/upscaling pools | better placement and cost control |
| Scheduling | Priority classes and workload classes | cleaner burst handling |
| Storage | Archive/object tier split | cheaper retention and cleaner hot-path IO |
| Telemetry | MoE-specific expert/conflict dashboards | better diagnosis of advanced routing behavior |

## Sign-off shape

Before closing a rollout issue, operators should have:

1. a `ready` / `gap` matrix for all must criteria
2. an owner, action, and target date for each gap
3. a named preview verification window
4. a known-good rollback target
