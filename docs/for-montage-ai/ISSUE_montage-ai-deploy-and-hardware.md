# Action required — Deploy montage‑ai on Fluxibri DEV (SLOs, DNS fixes, svclb placement, hardware config)


## Summary

This issue documents the recent Fluxibri infra changes required to run Montage‑AI in DEV, the verification steps we ran, and recommended application-side configuration (SLOs, resource requests, hardware-affinity, and ffmpeg/encoding knobs). It also includes an infra checklist the Montage‑AI team should follow before promoting to staging/production.

## Why this matters

- Recent cluster DNS and hostPort collisions caused preview failures; infra fixed node-local-dns and provided a reversible svclb placement to avoid hostPort contention.
- Montage‑AI needs a small, reproducible DEV verification path (p50 < 8s, p95 < 30s) and guidance for hardware affinity so maintainers can configure builds/tests and CI correctly.

## What Fluxibri infra changed (short)

- Fixed `node-local-dns` ConfigMap upstream placeholder and restarted DaemonSet (node-local-dns now healthy cluster-wide).
- Added `scripts/ops/fix-node-local-dns.sh` for idempotent node remediation (module load + agent restart + pod recreate).
- Added `scripts/ops/assign-svclb-nodes.sh` to pin `svclb-dnsmasq` to 1–2 nodes and to use mirrored images from the internal registry.
- DEV kustomize overlay: `deploy/k3s/overlays/dev/` (image promotion, `FFMPEG_HWACCEL=none` override, ServiceMonitor, Grafana preview SLO dashboard).

## Acceptance criteria (what infra expects from the app)

- Montage‑AI exposes these metrics: `montage_time_to_preview_seconds_bucket`, `montage_proxy_cache_hit_total`, `montage_proxy_cache_request_total`.
- DEV smoke (10 runs) attached to this issue with `/metrics`, pod logs and p50/p95 measured. Target: **p50 < 8s**, **p95 < 30s**.
- App-level environment options respected: `FFMPEG_HWACCEL` must be configurable by the operator (DEV overlay sets `none`).

## Action items for Montage‑AI maintainers (step-by-step)


1. Pull the DEV overlay and run the smoke locally (or in CI):

   ```bash
   kubectl apply -k deploy/k3s/overlays/dev/
   ./scripts/ci/preview-benchmark.sh BASE="https://<DEV_HOST>" RUNS=10 --collect-metrics
   ```

1. Verify metrics and upload artifacts to this issue: `/metrics`, `p50/p95`, pod logs, and a short note whether `FFMPEG_HWACCEL=none` changed behavior.

1. App config recommendations (for reliable DEV → staging promotion):

   - Provide a `montage.yaml` sample that documents expected CPU, memory and GPU affinity for preview workers.
   - Respect `FFMPEG_HWACCEL` and expose a `MONTAGE_PREVIEW_CPU_LIMIT` env var for CI reproducibility.
   - Instrument a histogram `montage_time_to_preview_seconds_bucket` with the buckets: [0.25,0.5,1,2,4,8,16,32,64].

1. Hardware & affinity guidance

   - Preview dispatcher: request 0.5–1 CPU, 512–1024Mi memory by default; a separate GPU-class node pool may be used for heavy encodes.
   - Use nodeSelector/affinity for GPU workloads and tolerate node taints only for GPU classes. Example:

```yaml
resources:
  requests:
    cpu: "500m"
    memory: "512Mi"
  limits:
    cpu: "1"
    memory: "1Gi"
nodeSelector:
  fluxibri.ai/tier: "gpu"    # for GPU-accelerated preview
```

## Questions for infra (what we need from you)

- Do you want Montage‑AI to opt in to the cluster-level `svclb` placement (we can label two nodes and pin it), or should Montage‑AI include a Helm value to prefer dedicated nodes?
- Confirm whether the CI runner should set `FFMPEG_HWACCEL=none` for benchmarking PRs (recommended).

## Checklist (to close)

- [ ] Montage‑AI team runs DEV smoke (10 runs) and attaches artifacts to this issue
- [ ] App exposes required metrics and histogram buckets
- [ ] App provides sample `montage.yaml` with recommended resources
- [ ] Team confirms choice for `svclb` placement and documents Helm values


## Notes / references

- Fluxibri infra runbook (cluster-specific): `docs/2_how-to/deploy/montage-preview-slo.md` (contains recovery steps, helper scripts and verification commands).
- Canonical app-level SLO draft: `docs/for-montage-ai/preview-slo-canonical.md` (please adopt into your repo).

---

If you want, I can open this issue in `mfahsold/montage-ai` now — please confirm and provide (or grant) a GitHub token/permission, or I can provide a one-liner `gh`/`curl` command you can run locally.
