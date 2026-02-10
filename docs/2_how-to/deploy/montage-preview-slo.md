---
title: "Montage-AI — Preview SLO & verification (DEV, minimal)"
summary: "Minimal verification path for the Montage-AI preview fast-path: image promotion, /metrics scrape, and reproducible CPU smoke runs (KISS)."
updated: 2026-01-21
---


Goal
----

This document is the **cluster-specific** runbook for verifying Montage‑AI preview on the Fluxibri cluster. The canonical, developer‑facing SLOs and benchmark guide live in the montage‑ai repository (draft available here: `docs/for-montage-ai/preview-slo-canonical.md`). Keep only operator/cluster instructions here; developers should update the canonical doc in the montage‑ai repo.

Canonical app-owned SLO doc (link to be finalized):

- [montage-ai SLO doc](https://github.com/mfahsold/montage-ai/blob/main/docs/operations/preview-slo.md)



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

   ./scripts/ci/preview-benchmark.sh BASE="https://$DEV_HOST" RUNS=10

3. Check metrics (Prometheus or direct):

   curl -sS "https://$DEV_HOST/metrics" | sed -n '1,200p'


PromQL examples
---------------

- p95 time_to_preview: histogram_quantile(0.95, sum(rate(montage_time_to_preview_seconds_bucket[5m])) by (le))
- proxy cache hit rate: rate(montage_proxy_cache_hit_total[5m]) / rate(montage_proxy_cache_request_total[5m])


Operator notes
--------------

- To force reproducible software encoding in CI, set `FFMPEG_HWACCEL=none` for the runner or apply the DEV overlay (it sets the env var).

- If p95 exceeds threshold, collect `/metrics`, `kubectl describe pod` and worker logs and attach them to the verification PR/issue.




Troubleshooting — DNS & image-pull (common failures)
---------------------------------------------------

If the DEV smoke fails with DNS errors (look for `node-local-dns` or `plugin/health` in logs) or pods stuck in `ImagePullBackOff`, follow these steps (KISS):

Quick health checks

- `kubectl -n kube-system get pods -l k8s-app=node-local-dns -o wide`
- `kubectl -n kube-system logs <node-local-dns-pod> -c node-cache --tail=200`
- `kubectl get pods --all-namespaces | grep ImagePullBackOff`

Immediate cluster fix (what we applied during recent recovery)
----------------------------------------------------------------

Problem

- The `node-local-dns` DaemonSet contained a template placeholder for the upstream DNS and `svclb-dnsmasq` contended for hostPort 53 on several nodes. Together these caused Pending/health-check failures and external image-pull timeouts.

Fixes applied (idempotent & safe)

1. Replace the node-local-dns upstream placeholder with the kube-dns ClusterIP and restart the DaemonSet:

   ```bash
   kubectl -n kube-system get configmap node-local-dns -o yaml \
     | sed 's/__PILLAR__CLUSTER__DNS__/<CLUSTER_IP>/g' \
     | kubectl -n kube-system apply -f - \
     && kubectl -n kube-system rollout restart daemonset node-local-dns
   ```

2. Run the non-disruptive node fixer on affected hosts (module load → agent restart → pod recreate):

   ```bash
   ./scripts/ops/fix-node-local-dns.sh --dry-run <node>   # inspect
   ./scripts/ops/fix-node-local-dns.sh <node1> <node2>   # apply
   ```

3. Temporarily evict conflicting `svclb-dnsmasq` pods so node-local-dns can bind hostPort 53 and recover; then pin `svclb-dnsmasq` to dedicated nodes (see below).

Pin `svclb-dnsmasq` to a small set of nodes (recommended, reversible)
--------------------------------------------------------------------

- Rationale: avoid hostPort collisions by running the K3s service-loadbalancer only on 1–2 dedicated nodes.

- Example (pick two healthy nodes):

  ```bash
  sudo ./scripts/ops/assign-svclb-nodes.sh pi-worker-1 worker-amd64
  ```

- What the helper does (safe):
  - labels the chosen nodes `fluxibri.ai/svclb=true`
  - patches the running `svclb-dnsmasq` DaemonSet to `nodeSelector: {fluxibri.ai/svclb: "true"}` and switches to the mirrored image in the internal registry
  - waits for rollout and reports pod status

- To revert:

  ```bash
  sudo ./scripts/ops/assign-svclb-nodes.sh --revert pi-worker-1 worker-amd64
  ```


1. Automated node repair (safe, idempotent)
   - Run the helper (attempts kernel-module load + agent restart + pod recreate):
     `scripts/ops/fix-node-local-dns.sh --dry-run <node>` (inspect) then
     `scripts/ops/fix-node-local-dns.sh <node1> <node2>`
   - If the helper cannot load conntrack/xt modules, **reboot the host** or **cordon** it and continue tests on healthy nodes:
     `kubectl cordon <node>`

1. Temporary image-mirroring (when egress or Docker Hub is flaky)
   - Mirror failing images to the internal registry and patch the Deployment/DaemonSet to use the mirrored image (example):

```bash
# port-forward registry (control-plane)
kubectl -n registry port-forward svc/registry 5000:5000 &
for img in \
  rancher/klipper-lb:v0.4.13 \
  registry.k8s.io/dns/k8s-dns-node-cache:1.23.1 \
  python:3.11-slim; do
  docker pull "$img" && docker tag "$img" "localhost:5000/$img" && docker push "localhost:5000/$img" || echo "mirror failed: $img"
done

# patch in-cluster to use mirror (temporary)
# use the helper which applies the mirrored image and pins scheduling
sudo ./scripts/ops/assign-svclb-nodes.sh pi-worker-1 worker-amd64
```

- Recommended mirrors for immediate recovery: `rancher/klipper-lb:v0.4.13`, `python:3.11-slim`, `registry.k8s.io/dns/k8s-dns-node-cache:1.23.1`.

Verification (post-fix)
----------------------

- Ensure `node-local-dns` is Running on every worker:

  ```bash
  kubectl -n kube-system get pods -l k8s-app=node-local-dns -o wide
  ```

- From any pod, validate cluster + external resolution via the node-local-dns IP (169.254.20.10):

  ```bash
  kubectl run --rm -i --restart=Never dns-debug --image=nicolaka/netshoot \
    --command -- sh -c "dig @169.254.20.10 kubernetes.default.svc.cluster.local; dig @169.254.20.10 google.com"
  ```

- Confirm Prometheus can scrape node-local-dns metrics (port 9253) and that a ServiceMonitor exists for the target.

If problems persist
------------------

- Collect artifacts and attach to the verification issue/PR:
  - `/metrics` (app + infra)
  - `kubectl -n kube-system describe pod <pod>`
  - `kubectl -n kube-system logs <pod> -c node-cache --tail=500`

- If a node repeatedly fails kernel/module checks, mark it for maintenance (cordon) and avoid running benchmarks on it until repaired.

Post-recovery checklist (before running benchmark)
-------------------------------------------------

- All `node-local-dns` pods are `Running` on all workers.
- No `ImagePullBackOff` remains for critical infra images.
- `svclb-dnsmasq` is scheduled only on the labeled nodes and `kubectl -n kube-system get pods -l app=svclb-dnsmasq -o wide` shows them `Running`.
- Run a 3‑run smoke to sanity-check the environment:

  ```bash
  ./scripts/ci/preview-benchmark.sh BASE="https://$DEV_HOST" RUNS=3 --collect-metrics
  ```


Follow-ups (deferred)
---------------------

- Provision full Grafana dashboard only after DEV SLOs are confirmed (keep rollout small until then).
- Add a Prometheus histogram in the app for precise p50/p95 (app PR).
- Optional: nightly opt-in SLO job that writes artifacts to the canonical artifact store.
