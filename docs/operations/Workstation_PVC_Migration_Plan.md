---
title: "Workstation PVC Migration Plan"
summary: "Move remaining local-path infrastructure workloads off interactive workstation nodes."
updated: 2026-03-09
---

# Workstation PVC Migration Plan

## Purpose

After the March 9, 2026 node harmonization pass, the main remaining stability risk is
`local-path` storage that still binds central services to `codeai-worker-amd64`, which is a
daily-driver workstation.

The goal is to move persistent infrastructure workloads onto dedicated nodes without losing
state and without reintroducing scheduler ambiguity.

## Current Blockers

These claims are still node-pinned through `local-path` and therefore keep their workloads on
`codeai-worker-amd64`:

| Namespace | PVC | Workload | Risk |
| :--- | :--- | :--- | :--- |
| `monitoring` | `grafana-data` | `grafana` | Dashboard and local state tied to workstation |
| `monitoring` | `prometheus-data` | `prometheus` | Metrics TSDB tied to workstation |
| `default` | `cognee-data-pvc` | `cognee-mcp`, `ingest-status-api` | Eternal memory state tied to workstation |
| `default` | `cognee-inputs-pvc` | `ingest-watcher` | Ingest queue path tied to workstation |

## Immediate Policy

- Do not schedule new stateless infra on workstation nodes.
- Treat `codeai-esprimo-q958` and `codeai-fluxibriserver` as the preferred dedicated AMD64 infra targets.
- Keep workstation labels (`fluxibri.ai/workstation=true`) on `codeai-worker-amd64` and `codeai-thinkpad-t14s-gen-6`.

## Migration Strategy

### 1. Grafana

- Export dashboards and datasources from Git-backed provisioning first.
- Snapshot `/var/lib/grafana` from the current PVC.
- Recreate `grafana-data` on `nfs-client` or a dedicated non-workstation local disk.
- Roll out `grafana` on a dedicated infra node and validate dashboards plus sidecar provisioning.

### 2. Prometheus

- Decide whether local TSDB retention matters more than portability.
- If historical data is not critical, rebuild `prometheus-data` on dedicated storage and accept a cold TSDB.
- If historical data matters, stop Prometheus cleanly, copy TSDB to target storage, then bring it up on the dedicated node.
- Keep retention and scrape targets unchanged during the first move.

### 3. Cognee

- Quiesce ingest traffic first.
- Copy `/.cognee_data` and the ingest input queue to the new PVCs.
- Recreate `cognee-data-pvc` and `cognee-inputs-pvc` on non-workstation storage.
- Roll `cognee-mcp`, `ingest-status-api`, and `ingest-watcher` together to avoid mixed old/new state.

## Recommended Target State

- `grafana` and `prometheus` on `codeai-esprimo-q958` or another dedicated AMD64 infra node.
- `cognee-*` on dedicated AMD64 infra, not on any workstation.
- `local-path` reserved for explicitly node-local, non-critical scratch workloads.
- Shared or durable infrastructure state on `nfs-client` or another non-workstation-backed storage class.

## Verification Checklist

- `kubectl get pods -A -o wide | rg 'grafana|prometheus|cognee|ingest'`
- `kubectl get pvc -A -o wide | rg 'grafana|prometheus|cognee'`
- `kubectl get pv -o wide | rg 'grafana|prometheus|cognee'`
- `kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded`
- `kubectl top nodes`

Success criteria:

- No central infra pod remains on `codeai-worker-amd64`.
- No `Pending` pod is introduced by the move.
- Grafana, Prometheus, Cognee, and ingest health endpoints stay green.
