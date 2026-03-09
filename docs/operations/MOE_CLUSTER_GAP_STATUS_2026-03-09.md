---
title: "MoE Cluster Gap Status"
summary: "Ready/gap validation snapshot for Montage AI rollout requirements on 2026-03-09"
updated: 2026-03-09
---

# MoE cluster gap status (2026-03-09)

This snapshot reflects the live Fluxibri cluster and current repo state on 2026-03-09.

## Ready/gap matrix

| Category | Status | Evidence | Owner | Next action | Target date |
|---|---|---|---|---|---|
| Baseline reconcile | ready | `reconcile_cluster_baseline.sh --check` is the canonical operator gate and the cluster baseline is green | Infra | keep as entrypoint | done |
| Architecture classes | partial | Montage web is pinned away from workstation nodes and onto Intel iGPU nodes; workers use mixed-arch affinity, but there is no strict cluster-wide four-pool contract encoded as a formal ops requirement | Infra | decide whether four explicit pools remain a must or reduce to label-based execution classes | 2026-03-16 |
| Multi-arch rollout | partial | Montage workloads run from cluster registry images and mixed-arch worker affinity exists, but live deployments still use mutable `:latest` | Infra + Montage AI | switch rollout handover to immutable tag or digest per release | 2026-03-16 |
| GPU readiness | ready | Montage web is scheduled to Intel iGPU-capable nodes; worker path and cluster GPU scheduling primitives are present | Infra | retain validation in rollout checklist | done |
| Shared storage contract | gap | Montage PVCs are `Bound` on `nfs-client`, but all current claims show `RWO`, not `RWX` | Infra + Storage/Ops | reconcile claimed requirement with real runtime need; if RWX is required, change storage contract and validate behavior | 2026-03-16 |
| Secrets posture | partial | cluster-side secrets flow exists, but mutable image/env rollout remains contract-sensitive and should stay under explicit handover review | Infra + Montage AI | keep rollout-critical values secret-backed and review remaining manifest hygiene on each release | 2026-03-16 |
| Network security | gap | Montage namespace currently only exposes `allow-all` `NetworkPolicy` | Infra | replace placeholder policy with explicit ingress/egress rules | 2026-03-16 |
| Observability base | ready | Prometheus, Grafana, and kube-prometheus operator are live in `monitoring` | Observability | keep baseline healthy | done |
| Montage-specific observability | gap | no canonical Montage dashboard/alert contract for queue depth, worker failures, preview latency, or fallback/error path was found | Observability + Montage AI | define dashboard and minimum alerts | 2026-03-23 |
| Scheduling and autoscaling | partial | `montage-ai-worker` has a live KEDA `ScaledObject` with bounded min/max replicas, but the production safety policy is not yet documented as a must-level contract | Infra + Montage AI | document scaler semantics and retry/timeout/resource expectations | 2026-03-16 |
| Rollback readiness | partial | canonical rollback doc exists, but live Montage deployments still reference mutable `:latest`, weakening deterministic rollback | Infra + Montage AI | promote immutable rollout tags before go-live sign-off | 2026-03-16 |
| Go-live acceptance | gap | no dated acceptance window or explicit sign-off record exists yet | Infra + Montage AI | schedule preview validation and attach sign-off artifact to the rollout issue | 2026-03-23 |

## Notes

- This file is an operator snapshot, not the long-term product contract.
- If the rollout issue keeps `RWX` and restrictive `NetworkPolicies` in the must set, the issue should stay open until those items move to `ready`.
- If the issue owner intentionally narrows the must set, update [Cluster requirements](./CLUSTER_REQUIREMENTS.md) and this matrix together.
