---
title: "Distributed Inference Status"
summary: "ARCHIVED: Superseded by DISTRIBUTED_INFERENCE_STATUS_2026-02-01.md - see that file for current status."
updated: 2026-01-11
---

# ⚠️ ARCHIVED DOCUMENT

**This document has been archived as of 2026-01-11.**

**Current distributed inference status:** See [DISTRIBUTED_INFERENCE_STATUS_2026-02-01.md](DISTRIBUTED_INFERENCE_STATUS_2026-02-01.md) for the latest status.

**Reason for archiving:** Outdated status information. The newer version contains updated observations and test results.

---

## Legacy Content (For Historical Reference Only - 2026-01-11)

### Observed condition

- Re-running `deploy/k3s/registry-tls-secure/setup-registry-tls.sh` successfully reprovisioned the Fluxibri CA, rewrote `/etc/rancher/k3s/registries.yaml`, and pushed the Python-driven nft/iptables rules for both `tcp/5000` and NodePort `30500`, but the helper still reports that the injected `registry-test` pod cannot hit `https://registry.registry.svc.cluster.local:5000/v2/` (wget ends with "Connection refused").
- All direct checks remain blocked: local `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` now simply spins on "Trying registry.registry.svc.cluster.local:5000" until the attempt times out, and the test pod launched inside the cluster (`kubectl run ... curlimages/curl ...`) also hangs at that same "Trying" line before the probe is killed. The NAT chains already contain the expected `dnat to registry.registry.svc.cluster.local:5000` entries, so the missing piece appears to be a host-level or kube-proxy firewall acceptance step for the NodePort.
- Every `exo-node-*` pod is still in `ImagePullBackOff` because kubelet repeatedly hits TLS failures while downloading `registry.registry.svc.cluster.local:5000/exo:latest` (`x509: certificate signed by unknown authority` and later `dial tcp registry.registry.svc.cluster.local:5000: connect: connection refused` in the daemonset events). Without a reachable NodePort/HTTPS bridge the distributed pods cannot pull the multi-arch image and remain offline.
- `exo-vllm-0` keeps restarting: the previous container log shows `CPUCacheEngine.get_cache_block_size` crashing with `NoneType`/`head_size` differences followed by a barrage of `zmq.error.ZMQError('Operation not supported')` from the vLLM client versions, so the HTTP/metrics port (`8000`) never starts and both readiness and liveness probes fail.

### Implications

- Until the NodePort is reachable over HTTPS, the DaemonSet cannot read `exo:latest` and the cluster continues to rely on the single `exo-noshard` pod for inference.
- The TLS helper now pushes the CA + NAT rules everywhere, so we know the certificate expiry/path is correct; the remaining blocker is likely missing `kube-proxy`/firewall hooks for `tcp/30500` on each node.
- Even if image pulls succeed, the vLLM engine currently aborts during cache initialization, so port `8000` never stays up and the readiness probe keeps killing the container. We must either patch the vLLM config or try a known-good model/dependency combination before the API can be exposed.

### Short-term actions

1. Validate NodePort reachability after running the helper: check `sudo nft list chain ip nat PREROUTING` / `OUTPUT` to confirm the registry rules, inspect `sudo nft list chain ip filter` (or `iptables -S KUBE-EXTERNAL-SERVICES`) for drops on `tcp/30500`, and run `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` both locally and via a cluster pod until the TCP connection succeeds.
2. When the NodePort becomes responsive, redeploy the Exo stack (`make -C deploy/k3s deploy-exo` or `kubectl apply -k deploy/k3s/exo/`), verify the DaemonSet pods can pull `registry.registry.svc.cluster.local:5000/exo:latest` without TLS errors, and ensure the pods leave `ImagePullBackOff`.
3. Capture the `exo-vllm-0` crash logs (already recorded) and pin or patch the vLLM dependency set so the CPU cache block size computation finds valid `head_size` / `num_kv_heads` (e.g., use a HF model whose config supplies those fields or update to a vLLM release that backfills them) and the repeated `zmq.error('Operation not supported')` events disappear.

### Next checkpoint

- Every worker and the control plane can `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` (the `registry-test` pod succeeds) and the NAT/filter rules still rewrite `tcp/30500` to the registry ClusterIP.
- `exo-node-*` pods transition from `ImagePullBackOff` to `Running`, and `exo-vllm-0` finishes cache initialization so `/health` on port `8000` becomes ready; once those conditions are met we can re-enable sharded inference benchmarking instead of routing all traffic through `exo-noshard`.
