---
title: "Distributed Inference Status"
summary: "Legacy snapshot (2026-01-11) – single-node fallback and registry TLS blockers while daemonset/statefulset waited on secure pulls."
updated: 2026-01-11
---

# Distributed Inference Status (2026-01-11)

## Observed condition
- `exo-noshard-5984b77f5b-8nf9x` is the only healthy pod; the standalone fallback still serves inference while the distributed shards stay offline.
- Registry TLS is now provisioned via repeated runs of `deploy/k3s/registry-tls-secure/setup-registry-tls.sh`: the script regenerates the CA, rewrites the node’s `/etc/rancher/k3s/registries.yaml` to trust it, points both `registry.fluxibri.lan:5000` and `192.168.1.12:5000` to NodePort `30500`, and installs PREROUTING+OUTPUT iptables REDIRECTs so `tcp/5000` is redirected to `30500`.
- Despite TLS + NAT, every `exo-node-*` pod still hits `https://192.168.1.12:5000/v2/...` and kubelet logs `http: server gave HTTP response to HTTPS client` / `dial tcp 192.168.1.12:5000: connect: connection refused`, so image pulls never start.
- `exo-vllm-0` still crashloops because the engine exits with `RuntimeError: Engine process failed to start` preceded by `zmq.error.ZMQError('Operation not supported')`, so the health endpoint stays unreachable.

## Implications
- Distributed shards (daemonset + statefulset) are intentionally unscheduled; multi-node sharding remains offline until the registry TLS connection is reachable.
- All inference traffic is therefore routed through `exo-noshard`, so no distributed throughput or GPU shards are available today.

## Short-term actions
1. Verify NodePort `30500` is reachable (e.g., `curl -vk https://192.168.1.12:30500/v2/` from every worker, inspect `sudo ss -tulpn` and `kube-proxy` logs) and that the iptables REDIRECT from `5000 → 30500` is active on both PREROUTING and OUTPUT chains; the image pull errors prove that at least one side of that path is still broken.
2. Once the registry TLS endpoint responds, roll out the `exo-node` daemonset and `exo-vllm` statefulset again so they can pull `192.168.1.12:5000/exo:latest` (NAT will transparently redirect to NodePort).
3. After the registry is reachable, revisit the `ZMQError('Operation not supported')` crash: capture `exo-vllm-0` logs, confirm `pyzmq`/`uvloop` versions (`kubectl run ... python -m pip show pyzmq`), and compare to known Linux/NFT incompatibilities; that will tell whether we need a patched dependency or configuration tweak.

## Next checkpoint
- Registry pulls succeed (kubelet can reach `https://192.168.1.12:5000/v2/`) and `exo-node`/`exo-vllm` pods reach `Ready`, at which point we can validate distributed inference and then focus on the `ZMQError` stacktrace.
