---
name: dev: simplify development cluster
about: Apply the `dev-slim` profile (scale down monitoring, pin svclb, reduce retention)
---

# dev: simplify development cluster

## Summary

This PR adds a reversible `dev-slim` kustomize overlay and documentation to make the Fluxibri DEV cluster cheaper and easier to operate for day-to-day development.

## Changes

- `deploy/k3s/overlays/dev-slim/` (new)
- `scripts/ops/assign-svclb-nodes.sh` (helper to pin svclb)
- Docs: `docs/2_how-to/deploy/dev-slim.md`, `docs/5_development/DEV_CONSOLIDATION_CHECKLIST.md`

## Rollout plan

1. Review and merge to `main`.
2. Test in DEV by running `kubectl apply -k deploy/k3s/overlays/dev-slim/` (non-disruptive for production).

## Verification (required)

- [ ] `kubectl -n monitoring get sts prometheus` shows 1 replica
- [ ] `node-local-dns` is Running on all workers
- [ ] `svclb-dnsmasq` schedules only on labeled nodes

## Revert

- Remove the overlay or run: `scripts/ops/assign-svclb-nodes.sh --revert <nodes>`
