---
title: "Cluster Scope & Roadmap"
summary: "Snapshot of what the Fluxibri cluster currently supports, the blockades for Exo, and the next actions for operators."
updated: 2026-01-19
---

# Cluster Scope & Roadmap (Jan 2026)

- ## Current scope
- - 7-node K3s cluster (1 control plane + 6 workers) spanning ARM64/AMD64 + hybrid Jetson compute.
- - Core infra: TLS registry (`registry.fluxibri.lan:5000` ↔ NodePort 30500), MCP servers, Prometheus + Grafana + Kepler, host-baseline DaemonSet, SearXNG search, and customer namespaces (`montage-ai`, `pxltshirt`, etc.).
- - Inference: `exo-noshard` is running and provides the public API; distributed `exo-node` daemonset/statefulset is blocked because each pod still hits TLS handshake failures for `https://registry.registry.svc.cluster.local:5000/exo:latest` (kubelet logs report `x509: certificate signed by unknown authority` and then `connect: connection refused` for the NodePort).
- - The registry TLS helper (deploy/k3s/registry-tls-secure/setup-registry-tls.sh) has been rerun on every node and reprovisions the CA + NAT rewrite, but `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` still times out and the helper’s `registry-test` pod fails with “Connection refused”, so NodePort traffic is still being rejected before reaching the ClusterIP.
- - `exo-vllm-0` keeps restarting: its previous log shows `CPUCacheEngine.get_cache_block_size` crashing because `head_size` is `None`, followed by a cascade of `zmq.error.ZMQError('Operation not supported')` events, so port 8000 never opens and readiness fails even if the container starts.
- - Security: PodSecurity restricted, network policies are tightening, and all custom images are pushed to the TLS registry.

## Project priorities
1. Finish migrating to the secure registry (TLS CA + NAT rewrite) so every node can `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` and pull production images without HTTP downgrade errors.
2. Enable `exo-node` DaemonSet to pull from the registry by stabilizing NodePort 30500 (current NAT rules are in place via `deploy/k3s/registry-tls-secure/setup-registry-tls.sh`, but the NodePort still refuses), then verify the pods leave `ImagePullBackOff`.
3. Get `exo-vllm-0` ready by addressing the `CPUCacheEngine` `NoneType` calculation and the `zmq.error.ZMQError('Operation not supported')` polls; once port 8000 stays open, we can benchmark sharded inference and retire `exo-noshard` as the only API.
4. Keep documentation/DX clean: share the helper, NodePort proofs, and failure patterns with devs (see `DX_Quick_Reference.md` and this doc) so future work follows the cluster scope/roadmap.

-## Next actions
-**NodePort validation:** Re-run the TLS helper (already executed) and then verify `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` succeeds from the control plane and from an in-cluster pod; inspect `sudo nft list chain ip nat {PREROUTING,OUTPUT}` plus `sudo nft list chain ip filter` (or the K3s-generated `KUBE-EXTERNAL-SERVICES` chain) to make sure nothing is rejecting `tcp/30500`.
-**Exo redeploy:** Once NodePort/HTTPS is reachable, redeploy the Exo stack (`kubectl apply -k deploy/k3s/exo/` or `make -C deploy/k3s deploy-exo`) so the nodes can pull `registry.registry.svc.cluster.local:5000/exo:latest` without TLS failures; make sure the `ImagePullBackOff` events disappear in the DaemonSet.
-**vLLM dependency audit:** The `exo-vllm-0` pod keeps crashing in `CPUCacheEngine.get_cache_block_size` before port `8000` is ready, so capture the failing logs (see the archived stack trace) and pin or patch the vLLM wheel/model config such that `head_size`/`num_kv_heads` are defined (e.g., try another HF model or vLLM release that ships those fields). Also make sure `pyzmq`/`uvloop` versions match the host kernel to avoid repeated `ZMQError('Operation not supported')` polls.
- **DX/Status updates:** Record progress in `docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md` and keep `Developer_Workflow_DRY.md` / `DX_Quick_Reference.md` aligned for the next contributor.

## How to coordinate
- Always rerun `setup-registry-tls.sh` after any cert rotation or node addition; it now uses the same python3 helper everywhere for NAT rewrites.
- Link diagnostics to the status document above; updating the status doc is how we surface blockers to operators.
- Once NodePort/registry + vLLM are stable, shift focus to other workloads (GPU operators, Tekton prep, Netbird mesh) while keeping this doc updated.
