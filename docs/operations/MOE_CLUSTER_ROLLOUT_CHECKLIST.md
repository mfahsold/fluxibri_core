---
title: "MoE Cluster Rollout Checklist"
summary: "Operator checklist for validating and accepting Montage AI rollout readiness"
updated: 2026-03-09
---

# MoE cluster rollout checklist

Use this checklist to turn a rollout issue into a verifiable operator handover.

## 1. Baseline

- Run the canonical cluster baseline check:
  ```bash
  bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
  ```
- Confirm no unexpected non-running workloads remain:
  ```bash
  kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
  ```

## 2. Must-gate validation

- Architecture:
  - verify Montage web and workers land on the intended node classes
- Images:
  - verify release image is multi-arch and not rollout-bound to a mutable-only tag
- GPU:
  - verify GPU-targeted workloads schedule on intended GPU-capable nodes
- Storage:
  - verify required PVCs are `Bound`
  - verify runtime read/write behavior for the declared shared paths
- Secrets:
  - verify no rollout-critical credential is hardcoded in the app manifests
- Network security:
  - verify Montage namespace is not left on a permissive placeholder network posture
- Observability:
  - verify probes, logs, Prometheus, and Grafana visibility exist
- Scheduling:
  - verify worker scaling and retry/timeout/resource bounds are explicit
- Rollback:
  - verify known-good tag and rollback path are documented before go-live

## 3. Preview and resilience

- Run the preview verification path from [Preview SLO](./preview-slo.md)
- Exercise at least one representative asset/job through the live web and worker path
- Record whether queue depth, worker errors, and request latency are observable
- Verify rollback command and target tag are ready without ad-hoc manifest edits

## 4. Acceptance artifact

Each rollout issue should end with a matrix containing:

| Category | Status | Evidence | Owner | Next action | Target date |
|---|---|---|---|---|---|
| Must item | `ready` or `gap` | command/doc/live state | team | concrete fix or confirmation | date |

## 5. Close only when

- all must criteria are `ready`, or
- remaining items are explicitly downgraded out of the must set by the issue owner

If real must-gaps remain, keep the issue open and attach the matrix.
