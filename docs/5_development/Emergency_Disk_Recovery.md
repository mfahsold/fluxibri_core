---
title: "Emergency Disk/PKI/K3s Recovery Runbook"
summary: "Field-tested steps to recover from disk pressure, PKI rotation fallout, and pause sandbox issues on K3s"
updated: 2026-01-07
---

This runbook captures the exact sequence we executed to recover the cluster after a storage saturation event on the control-plane triggered cert rotation and cascading failures.

Note: Keep source-of-truth docs DRY. For architecture and standards, see [AGENTS.md](../../AGENTS.md) and [docs/index.md](../index.md). For live node IPs/endpoints, always refer to [deploy/k3s/CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md).

Symptoms

- Control-plane kubelet unstable after µSD reached 100% usage; systemd operations stalling.
- Workers failed to authenticate to server: x509 unknown authority, token CA hash mismatches.
- Many pods stuck in ContainerCreating; local-path-provisioner Pending; helper pod failing with `exec: "/pause": stat /pause: no such file or directory`.
- Internal registry Deployment Pending due to unbound PVC.

Root Causes

- Disk saturation on control-plane µSD → k3s restart → server certs rotated.
- Workers retained stale server CA and old `K3S_TOKEN` (mismatched CA hash) → join failures.
- Kubelet/containerd sandbox failed: pause image present but sandbox couldn’t exec `/pause` on control-plane (see remediation below).

Additionally observed on control-plane after restart:

- CNI not initialized: Node Ready=false with message `NetworkPluginNotReady: cni plugin not initialized`, while flannel interfaces existed.

Immediate Remediation

- Free space and stabilize I/O:
  - Aggressive cleanup (logs, old images, caches).
  - Move heavy-write paths to SSD and make persistent via bind mounts: `/var/lib/rancher/k3s`, `/var/log`, containerd state.
  - Enable swap (2G), apply sysctl and kubelet image GC thresholds.
- PKI/token fixes (on all workers):
  - Copy fresh server CA from control-plane to worker agent dir.
  - Update worker `K3S_TOKEN` to match control-plane `node-token` (CA hash suffix must match).
  - Restart `k3s-agent`; verify node becomes Ready.
- Pause sandbox fix (control-plane + any failing node):
  - Ensure pause image available: `crictl pull rancher/mirrored-pause:3.6` (or `ctr -n k8s.io images pull`).
  - Provide host pause binary and symlink (k3s data path):
    - Copy from image layer to `"/var/lib/rancher/k3s/data/current/bin/pause"`.
    - `ln -sf /var/lib/rancher/k3s/data/current/bin/pause /pause`.
  - Restart k3s/kubelet; delete and let local-path-provisioner reschedule.
  - CNI not initialized (control-plane):
    - Verify the flannel conflist exists at `/var/lib/rancher/k3s/agent/etc/cni/net.d/10-flannel.conflist`.
    - If `/etc/cni/net.d` is an empty directory, replace it with a symlink to the k3s path:
      - `sudo rmdir /etc/cni/net.d && sudo ln -s /var/lib/rancher/k3s/agent/etc/cni/net.d /etc/cni/net.d`.
    - Restart k3s: `sudo systemctl restart k3s`; confirm node becomes Ready.

Verification

- Nodes: `kubectl get nodes` should show Ready for all nodes.
- Storage: `kubectl get pods -n kube-system` → `local-path-provisioner` Running; helper pods no longer error with `/pause`.
- PVCs: `kubectl get pvc -A` shows Bound for registry PVC; PV created under `/var/lib/rancher/k3s/storage/`.
- Registry: Deployment becomes Running; `curl http://<registry-svc>/v2/_catalog` returns JSON.

Automation (Hardening)

- Host baseline DaemonSet: auto-enforces CNI conf dir symlink and `/pause` symlink on all nodes as they (re)join.
  - Manifest: [deploy/k3s/iac/host-baseline-daemonset.yaml](../../deploy/k3s/iac/host-baseline-daemonset.yaml)
  - Apply: `kubectl apply -f deploy/k3s/iac/host-baseline-daemonset.yaml`
- Worker rejoin helper: refreshes CA/TOKEN, enforces pause/CNI, restarts agent.
  - Script: [scripts/ops/worker_rejoin.sh](../../scripts/ops/worker_rejoin.sh)
  - Usage (run on worker as root):

    ```bash
    export CONTROL_PLANE_IP=192.168.1.12
    export K3S_TOKEN="<paste node-token from control-plane>"
    bash /path/to/worker_rejoin.sh
    ```

- Batch rejoin all workers from your workstation:
  - Script: [scripts/ops/batch_rejoin_all.sh](../../scripts/ops/batch_rejoin_all.sh)
  - Usage:

    ```bash
    bash scripts/ops/batch_rejoin_all.sh
    # or override defaults
    CONTROL_PLANE_IP=192.168.1.12 CP_USER=codeai \
      NODES="codeai@192.168.1.16 codeai@192.168.1.37 codeai@192.168.1.157 codeai@192.168.1.17 codeai@192.168.1.237 codeaijetson@192.168.1.15" \
      bash scripts/ops/batch_rejoin_all.sh
    ```

Current Status (2026-01-07)

- Ready nodes: control-plane and Jetson worker (2/7). Remaining workers pending rejoin.
- kube-system: `coredns`, `metrics-server`, and `traefik` are Running; ServiceLB pods converging.
- Storage: `local-path-provisioner` Running.
- Registry: PVC Bound; Deployment Running on Jetson; TLS secret present.

Step-by-Step (Repeatable) Checklist

1) Control-plane recovery
   - Free disk space; move k3s/containerd data + logs to SSD (bind-mount).
   - Ensure `overlay` kernel module loaded; restart `k3s`.
2) Workers rejoin
   - Copy fresh `server-ca.crt` to worker agent dir.
   - Update `K3S_TOKEN` (includes new CA hash); restart `k3s-agent`.
3) Pause sandbox on each node
   - `crictl pull rancher/mirrored-pause:3.6` (or `registry.k8s.io/pause:3.9`).
   - Install host pause binary to k3s data path; symlink `/pause`.

4) Storage + registry

- Confirm `local-path-provisioner` Running; helper pods succeed.
- Verify registry PVC Bound; Deployment Running; TLS secret present.

Follow-ups / Preventive Actions

- Keep k3s/containerd state and logs on SSD, not µSD.
- Keep host-baseline DaemonSet deployed to auto-heal CNI/pause on node joins.
- Automate per-node health checks: free space, overlayfs, pause binary presence, server CA freshness, token CA hash.
- Centralize CA/token rotation procedure.
