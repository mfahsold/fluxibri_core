---
title: "Distributed Inference Status"
summary: "NodePort still refuses TLS traffic, the registry pod cannot satisfy liveness/readiness, and Exo shards remain blocked by the registry outage plus the vLLM cache crash."
updated: 2026-02-01
---

# Distributed Inference Status (2026-02-01)

## Observed condition
- `exo-node-*` DaemonSet pods are still `ImagePullBackOff` because kubelet cannot reach `registry.registry.svc.cluster.local:5000/exo:latest`: `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` from the control plane and a `kubectl run curlimages/curl` pod both fail with `Connection refused` before TLS negotiates, so the NodePort is still being rejected by the host network even though kube-proxy injects DNAT for both `tcp/5000` and `tcp/30500`.
- `deploy/k3s/registry-tls-secure/setup-registry-tls.sh` was just rerun: it regenerated the CA, rewrote `/etc/rancher/k3s/registries.yaml` on all seven nodes, rebuilt the nft PREROUTING/OUTPUT DNAT rules, enforced `net.ipv4.ip_forward=1`, and inserted an `INPUT` filter that accepts `tcp/30500`. Phase 4 still logs the jsonpath warning and the injected `registry-test` pod inside the cluster fails with `wget: can't connect to remote host (192.168.1.12): Connection refused`, so the helper sequenced the fixes but the NodePort still drops new TLS connections.
- Only one registry pod remains and it keeps failing the HTTPS liveness/readiness probes (`dial tcp 10.42.1.54:5000: connect: connection refused`). The cluster cannot reach the service ClusterIP either (`curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` timed out with `Connection refused` from inside the cluster), so kubelet cannot download registry-provided images yet.
- `exo-vllm-0` is still CrashLooping with `TypeError: unsupported operand type(s) for *: 'NoneType' and 'int'` in `CPUCacheEngine.get_cache_block_size`, immediately followed by repeated `zmq.error('Operation not supported')` traces. The StatefulSet now inserts `--hf-overrides={"hidden_size":2048,"num_attention_heads":32,"num_hidden_layers":22,"head_dim":64,"num_key_value_heads":32}`, but the vLLM API server continues to log `hf_overrides=None`, so the crash path has not resolved yet.
- Until the secure registry is stable and the StatefulSet stops crashing, `exo-noshard` remains the only inference endpoint.

## Implications
- Without a reachable TLS registry on NodePort 30500 and ClusterIP registry.registry.svc.cluster.local:5000, `exo-node-*` pods cannot pull `registry.registry.svc.cluster.local:5000/exo:latest` and stay in `ImagePullBackOff`.
- Even if the registry became reachable, the vLLM replica would still fail before the sharded API port (`8000`) could become healthy, so we cannot expose distributed inference until both problems are resolved.

## Tests
- `kubectl get nodes` (after the TLS helper rebooted each agent, all eight nodes show Ready)
- `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` (blocked: connection attempt times out after ~100 s)
- `kubectl run --rm -it curlimages/curl -- sh -c "curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog"` (`Connection refused` before TLS handshake)
- `kubectl run --rm -it curlimages/curl -- sh -c "curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog"` (ClusterIP probe also reports `Connection refused`)
- `kubectl describe pod -n registry registry-dcc6fdbd4-7r5dw` (readiness/liveness repeatedly fail with `dial tcp 10.42.1.54:5000: connect: connection refused`, even though the container logs show `listening on [::]:5000, tls`)
- `kubectl logs -n registry registry-dcc6fdbd4-7r5dw --previous` (registry startup logs show TLS binding before the probe rejects the port)
- `bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh` (re-applied CA, registries.yaml, nft/iptables rules; Phase 4 warns about jsonpath and `registry-test` cannot connect)
- `kubectl logs -n exo-system exo-vllm-0 --tail=200` (still prints `hf_overrides=None`, the `TypeError` + `zmq.error('Operation not supported')` cascade)
- `kubectl get pods -n exo-system` (`exo-node-*` in `ImagePullBackOff`, `exo-vllm-0` in `CrashLoopBackOff`, `exo-noshard` healthy)

## Next checkpoint
- Every worker node and the control plane can successfully `curl -vk https://registry.registry.svc.cluster.local:5000/v2/_catalog` and the ClusterIP `https://registry.registry.svc.cluster.local:5000/v2/_catalog` (local and in-cluster checks) so that the TLS registry responds on both NodePort and Service IP.
- `exo-node-*` pods leave `ImagePullBackOff`, pull `registry.registry.svc.cluster.local:5000/exo:latest` without TLS errors, and `exo-vllm-0` stops crashing once `hf_overrides` is recognized so `/health` on port `8000` becomes `Ready`. When both hold, switch inference traffic back to the sharded API.
