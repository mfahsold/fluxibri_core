# DEV-slim: simplify the Fluxibri DEV cluster (operator runbook)

## Purpose

Provide a minimal, safe profile for developers that reduces operational overhead and aligns the cluster with a dev-first posture.

## What "dev-slim" does (intent)

- Run critical infra only (single-replica monitoring, minimal ingress, internal registry kept).
- Avoid hostPort collisions by pinning svclb to a small set of nodes.
- Reduce observability retention and scrape cardinality in DEV.
- Keep changes reversible and well-documented.

## How to use

Deploy the dev-slim overlay for fast, low-cost DEV iterations:

```bash
kubectl apply -k deploy/k3s/overlays/dev-slim/
```

## Quick verification

- `kubectl -n monitoring get sts prometheus` → should show `1` replica
- `kubectl -n kube-system get pods -l k8s-app=node-local-dns -o wide` → node-local-dns Running
- `kubectl -n kube-system get pods -l app=svclb-dnsmasq -o wide` → only runs on labeled nodes

## Revert

- Remove the overlay or revert labels applied by `scripts/ops/assign-svclb-nodes.sh --revert`.

## Docs to update (consolidation)

- Consolidate operator runbooks into `docs/2_how-to/deploy/` (dev-specific vs production-specific)
- Add a short `DEV_CONSOLIDATION_CHECKLIST.md` that lists what to remove/disable when switching to dev-slim

## Safety notes

- dev-slim is for development only; do NOT apply to staging/production.
- All patches are idempotent and reversible via kustomize or the provided helper scripts.
