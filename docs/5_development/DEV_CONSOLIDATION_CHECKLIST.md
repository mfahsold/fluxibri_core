# DEV consolidation checklist (reduce overengineering)

Purpose: a short, actionable checklist for maintainers to make the cluster explicitly developer‑first.

Priority (high → low)

1) Remove or disable non-essential long-running services in DEV
   - Monitoring: scale Prometheus/Grafana → 1 replica; reduce retention to 2d
   - Energy/telemetry agents (Kepler) → scale to 0 in DEV
   - Heavy optional operators (Tekton in DEV) → set not-installed by default

2) Eliminate hostPort collisions
   - Pin `svclb` to 1–2 labeled nodes (helper: `scripts/ops/assign-svclb-nodes.sh`)
   - Prefer NodePort/ClusterIP for DEV local access where possible

3) Simplify ingress & load balancing
   - Run single Traefik/Ingress replica in DEV
   - Use simple DNS / hosts overrides for dev domains (avoid dynamic svclb when possible)

4) Reduce multi-arch surface area for DEV
   - Build/publish only the arch(s) your dev team uses (avoid cross-arch images in DEV)
   - Keep GPU images in a separate optional overlay

5) Observability & backups
   - Keep a minimal Prometheus + Grafana for dev debugging (1 replica)
   - Disable long retention/expensive dashboards by default
   - Keep registry + PVCs (do not remove PVs)

6) Documentation (must-haves)
   - Single DEV runbook: `docs/2_how-to/deploy/dev-slim.md`
   - Short checklist for on-call: recovery steps, mirroring recipe, and rollback commands
   - PR template for infra changes that affect PROD vs DEV

7) CI / Benchmarking
   - Keep a lightweight CI runner for smoke tests (FFMPEG_HWACCEL=none for reproducible CI runs)
   - Publish a canonical `preview-benchmark.sh` that is portable and records artifacts

Acceptance criteria (to mark complete)

- A single `dev-slim` overlay exists and is documented.
- All production-grade, high-cost services are disabled or scaled down in `dev-slim`.
- The dev runbook contains a 5-minute quickstart and a 15-minute recovery playbook.

Notes

- These changes are intentionally reversible; do not change production manifests in the same commit. Always use overlays/patches.
- When in doubt, make the change opt-in (e.g., a separate kustomize overlay or Helm value).
