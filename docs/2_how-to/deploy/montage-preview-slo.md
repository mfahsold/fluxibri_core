---
title: "Montage-AI — Preview SLO & verification (DEV, minimal)"
summary: "Minimal verification path for the Montage-AI preview fast-path: image promotion, /metrics scrape, and reproducible CPU smoke runs (KISS)."
updated: 2026-01-21
---

Goal
----
Provide a minimal, auditable path to verify the Montage-AI preview fast-path in DEV **without** adding long-lived infra complexity.

Principle (KISS)
----------------
- Keep the DEV rollout minimal: **image tag + FFMPEG_HWACCEL override + ServiceMonitor**. Defer dashboard automation and nightly jobs until SLOs are validated.
- Avoid introducing new long-running controllers or high-cardinality metrics in the DEV overlay.

SLO (DEV):
- p50 time_to_preview < 8s
- p95 time_to_preview < 30s
- proxy_cache_hit_rate > 70%

Quick verification (minimal)
----------------------------
1. Deploy the DEV overlay (example):

   kubectl apply -k deploy/k3s/overlays/dev/

2. Run the benchmark (local or CI):

   ./scripts/ci/preview-benchmark.sh BASE=https://<dev-host> RUNS=10

3. Check metrics (Prometheus or direct):

   curl -sS https://<dev-host>/metrics | sed -n '1,200p'

PromQL examples
---------------
- p95 time_to_preview: histogram_quantile(0.95, sum(rate(montage_time_to_preview_seconds_bucket[5m])) by (le))
- proxy cache hit rate: rate(montage_proxy_cache_hit_total[5m]) / rate(montage_proxy_cache_request_total[5m])

Operator notes
--------------
- To force reproducible software encoding in CI, set `FFMPEG_HWACCEL=none` for the runner or apply the DEV overlay (it sets the env var).
- If p95 exceeds threshold, collect `/metrics`, `kubectl describe pod` and worker logs and attach them to the verification PR/issue.

Follow-ups (deferred)
---------------------
- Provision full Grafana dashboard only after DEV SLOs are confirmed (keep rollout small until then).
- Add a Prometheus histogram in the app for precise p50/p95 (app PR).
- Optional: nightly opt-in SLO job that writes artifacts to the canonical artifact store.
