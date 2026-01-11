---
title: "Distributed Inference Status"
summary: "NodePort TLS and vLLM engine readiness remain blockers; `exo-noshard` stays available while we rebuild the secure registry bridge and debug new cache/polling failures."
updated: 2026-01-19
---

# Distributed Inference Status (2026-01-17)

## Observed condition
- `exo-noshard` remains the only stable pod (`1/1 Running` on `codeai-fluxibriserver`); the distributed `exo-node-*` DaemonSet pods stay in `ImagePullBackOff` because kubelet still rejects `https://192.168.1.12:5000/exo:latest` with TLS handshake errors.
- The registry TLS helper (`deploy/k3s/registry-tls-secure/setup-registry-tls.sh`) now uses `python3` to regenerate the CA, sync `/etc/rancher/k3s/registries.yaml`, and ship nft/iptables rules that rewrite both `tcp/5000` and NodePort `30500` to the registry ClusterIP before restarting k3s/docker across all seven nodes.
- Despite the helper, `curl -vk https://192.168.1.12:30500/v2/_catalog` still times out with “Connection refused” from the control plane and workers, meaning the NodePort relay (or a host-level firewall) never reaches the registry service even though NAT rules exist in both PREROUTING and OUTPUT.
- `exo-vllm-0` is CrashLooping with a `TypeError` in `vllm.worker.cpu_worker` (`NoneType` * `head_size`) during CPU cache initialization and repeated `zmq.error.ZMQError('Operation not supported')` events, so port `8000` never stays open and the readiness probe keeps crashing.

## Implications
- Without a reachable NodePort (30500 → registry ClusterIP), `exo-node` pods cannot pull `192.168.1.12:5000/exo:latest`, so the distributed DaemonSet never runs and all inference traffic is still stuck on `exo-noshard`.
- The extra NAT/iptables rules we just installed keep the necessary hooks in place, but an opaque host-level firewall or missing kube-proxy firewall acceptance is now the suspected reason for the “Connection refused”.
- Even if image pulls succeed, the new `TypeError` in `vllm.worker.cpu_worker` plus the downstream `zmq.error.ZMQError('Operation not supported')` mean the `exo-vllm` container cannot finish initialization, so a patched `vllm` build or modified model config is needed before readiness probes pass.

## Short-term actions
1. Run `deploy/k3s/registry-tls-secure/setup-registry-tls.sh` again (it now uses `python3` to rebuild CA + NAT) and verify NAT/NodePort with `curl -vk https://192.168.1.12:30500/v2/_catalog` plus `sudo nft list chain ip nat {PREROUTING,OUTPUT}`; if the TLS connection still refuses, look for host firewalls (for example `ufw`/`nft` policies) blocking `tcp/30500`.
2. When NodePort is responsive, redeploy `exo-node`/`exo-vllm` so kubelet can pull `192.168.1.12:5000/exo:latest` and the DaemonSet can transition out of `ImagePullBackOff`.
3. Capture the `exo-vllm-0` crash log to inspect the `CPUCacheEngine` `NoneType` error and the repeated `zmq.error.ZMQError('Operation not supported')` stack traces. Patch the `vllm` container or model config so the cache block size/head size values are defined before spinning up the engine, and pin `pyzmq`/`uvloop` to the versions known to work with the current kernel/polling backend.

## Next checkpoint
- NodePort proof: every worker (and the control plane) can `curl -vk https://192.168.1.12:30500/v2/_catalog` and the NAT chains (`sudo nft list chain ip nat PREROUTING` / `OUTPUT`) still rewrite `tcp/30500` to the registry ClusterIP.
- `exo-node` pods move from `ImagePullBackOff` to `Ready`, and `exo-vllm-0` starts without cache or ZMQ errors so its health endpoint responds on port `8000`; at that point we can benchmark sharded inference throughput and issue an updated report.
