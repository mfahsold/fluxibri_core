---
title: "Cluster Recovery Runbook"
summary: "Diagnose and recover a degraded Fluxibri K3s cluster: NotReady nodes, registry outage, NFS failure, CronJob quota errors"
updated: 2026-03-07
---

# Cluster Recovery Runbook

Step-by-step procedure to diagnose and recover the Fluxibri K3s cluster when it is partially degraded (some nodes offline, services broken). Complements the [Cluster Power Cycle Runbook](Cluster_Power_Cycle_Runbook.md) (full shutdown/startup) and [Health Check Guide](HEALTH_CHECK_GUIDE.md) (routine checks).

## 1) Triage — Assess the Damage

### 1.1 Node readiness

```bash
kubectl get nodes -o wide
```

Healthy = all nodes `Ready`. If any show `NotReady` or `Unknown`, note their names and IPs.

Detailed per-node reason:

```bash
kubectl get nodes -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.status.conditions[?(@.type=="Ready")].status}{"\t"}{.status.conditions[?(@.type=="Ready")].message}{"\n"}{end}'
```

Common messages:
| Message | Meaning |
|---|---|
| `Kubelet stopped posting node status.` | Node or kubelet process is down |
| `kubelet is posting ready status` | Healthy |

### 1.2 Failing pods

```bash
# All non-Running pods (excludes Completed jobs)
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded --no-headers
```

Classify failures:
- **Pending** — usually missing node capacity or nodeSelector mismatch
- **ImagePullBackOff** — registry unreachable or image missing
- **CrashLoopBackOff** — application error, check logs
- **Init:ImagePullBackOff** — init container can't pull

### 1.3 Event stream

```bash
kubectl get events -A --sort-by='.lastTimestamp' | grep -i -E "failed|error|back-off" | tail -30
```

### 1.4 Infrastructure dependencies

Check the three critical infrastructure services:

```bash
# Registry
kubectl get pods -n registry -o wide

# NFS server (192.168.1.16) — from a node with network access
showmount -e 192.168.1.16

# ResourceQuota headroom
kubectl get resourcequota -n default
```

## 2) Node Recovery

### 2.1 Check physical reachability

From a machine on the same LAN (not via `curl`/`ping` in Claude — use a local terminal):

```bash
for ip in 192.168.1.75 192.168.1.157 192.168.1.179 192.168.1.105 192.168.1.219; do
  echo -n "$ip: "; ping -c1 -W2 "$ip" >/dev/null 2>&1 && echo "UP" || echo "DOWN"
done
```

Node IP reference:

| Node | IP | Arch | Notes |
|---|---|---|---|
| codeai | 192.168.1.75 | amd64 | 12 CPU |
| codeai-esprimo-q958 | 192.168.1.157 | amd64 | 6 CPU |
| codeai-fluxibriserver | 192.168.1.179 | amd64 | AMD GPU (ROCm) |
| codeaijetson-desktop | 192.168.1.105 | arm64 | Jetson edge |
| pi-worker-1 | 192.168.1.219 | arm64 | Raspberry Pi |
| codeai-thinkpad-t14s-gen-6 | 192.168.1.237 | amd64 | Control plane |
| codeai-worker-amd64 | 192.168.1.37 | amd64 | Worker |
| raspillm8850 | 192.168.1.12 | arm64 | Worker |

### 2.2 Recovery priority

Recover nodes in this order (highest impact first):

1. **codeai-fluxibriserver** — GPU inference workloads depend on it
2. **codeai** — largest CPU capacity (12 cores)
3. **codeai-esprimo-q958** — additional amd64 capacity
4. **codeaijetson-desktop** — edge/Jetson inference
5. **pi-worker-1** — lightweight worker

### 2.3 Bring a node back

If the node is powered off, use Wake-on-LAN or power it on physically:

```bash
wakeonlan <mac-address>
```

If the node is powered on but kubelet is stopped:

```bash
# For worker nodes (k3s-agent)
ssh <user>@<ip> "sudo systemctl restart k3s-agent"

# For the control-plane node (k3s server)
ssh <user>@<ip> "sudo systemctl restart k3s"
```

Verify it rejoins:

```bash
kubectl get nodes -w
```

### 2.4 Uncordon if previously drained

```bash
kubectl uncordon <node-name>
```

## 3) Registry Recovery

The in-cluster registry (`registry.registry.svc.cluster.local:5000`) is required for all custom image pulls. If it is down, most deployments will show `ImagePullBackOff`.

### 3.1 Diagnose

```bash
kubectl get pods -n registry -o wide
kubectl get deploy registry -n registry
kubectl describe pod -n registry -l app=registry | grep -A10 "Events:"
```

### 3.2 Common failure modes

**Pod stuck on offline node (Terminating)**

The pod was scheduled on a node that went NotReady. Force-delete and let it reschedule:

```bash
kubectl delete pod <pod-name> -n registry --force --grace-period=0
```

If the deployment has a `nodeSelector` pinning it to the offline node:

```bash
kubectl patch deploy registry -n registry --type=json \
  -p='[{"op":"remove","path":"/spec/template/spec/nodeSelector"}]'
```

**PodSecurity violation (hostPort)**

If the namespace enforces `restricted` PSS and the registry spec uses `hostPort`:

```bash
kubectl patch deploy registry -n registry --type=json \
  -p='[{"op":"remove","path":"/spec/template/spec/containers/0/ports/0/hostPort"}]'
```

The NodePort service (port 30500) provides equivalent cluster-wide access.

**NFS mount failure**

If the registry uses NFS storage and the NFS server is unreachable:

```
MountVolume.SetUp failed for volume "..." : mount failed: exit status 32
```

The NFS server is at `192.168.1.16`. Verify it is reachable and exporting:

```bash
showmount -e 192.168.1.16
```

If the NFS server cannot be recovered quickly, deploy a temporary local-storage registry:

```bash
kubectl patch deploy registry -n registry --type=json -p='[
  {"op":"replace","path":"/spec/template/spec/volumes/0","value":{"name":"registry-storage","emptyDir":{"sizeLimit":"10Gi"}}}
]'
```

> **Warning:** `emptyDir` is ephemeral — images must be re-pushed after pod restart. Only use as a short-term workaround.

### 3.3 Verify recovery

```bash
# Pod running?
kubectl get pods -n registry -o wide

# API responding? (from a cluster node)
curl -s http://<node-ip>:30500/v2/_catalog
```

After the registry is back, stuck `ImagePullBackOff` pods will retry automatically (backoff up to 5 min). To speed up recovery, delete the stuck pods:

```bash
kubectl delete pods -A --field-selector=status.phase=Pending
```

## 4) NFS Server Recovery

The NFS server at `192.168.1.16` provides shared storage for the registry and model caches.

### 4.1 Check from LAN

```bash
ping -c3 192.168.1.16
showmount -e 192.168.1.16
```

### 4.2 If unreachable

1. Check physical power and network cable
2. SSH into the NFS server and verify the NFS daemon:

```bash
ssh <user>@192.168.1.16 "sudo systemctl status nfs-kernel-server"
sudo systemctl restart nfs-kernel-server
```

3. Verify exports:

```bash
ssh <user>@192.168.1.16 "cat /etc/exports"
```

### 4.3 Impact while NFS is down

- Registry cannot mount storage (see Section 3 for emptyDir workaround)
- `nfs-backup-cronjob` will fail (expected, no action needed)
- Any PVC using `nfs-client` StorageClass will fail to mount

## 5) CronJob Quota Failures

If CronJobs fail with `failed quota: must specify requests.cpu / requests.memory`, the job spec is missing resource requests while a `ResourceQuota` is enforced.

### 5.1 Diagnose

```bash
kubectl get events -n default | grep "failed quota" | head -5
kubectl get resourcequota -n default
```

### 5.2 Fix

Add resource requests to the CronJob container spec:

```yaml
resources:
  requests:
    cpu: 100m
    memory: 128Mi
  limits:
    cpu: 500m
    memory: 256Mi
```

Affected CronJobs in this cluster:
- `deploy/k3s/iac/nfs-backup-cronjob.yaml`
- `deploy/k3s/iac/cluster-maintenance-cronjob.yaml`

### 5.3 Clean up accumulated failed jobs

```bash
# List dead jobs
kubectl get jobs -n default --no-headers | wc -l

# Delete all failed jobs
kubectl delete jobs -n default --all
kubectl delete jobs -n kube-system --all
```

## 6) Post-Recovery Verification

Run these checks after any recovery action:

```bash
# All nodes Ready?
kubectl get nodes

# All pods healthy?
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded --no-headers

# Registry accessible?
curl -s http://localhost:30500/v2/_catalog

# NFS server responding?
showmount -e 192.168.1.16

# CronJobs scheduled?
kubectl get cronjobs -n default

# No quota violations in events?
kubectl get events -n default | grep -c "failed quota"
```

## 7) Quick Reference: Recovery Decision Tree

```
Pods in ImagePullBackOff?
  └─> Is registry pod Running?
        ├─ No  → Section 3 (Registry Recovery)
        └─ Yes → Check image exists: curl <registry>:30500/v2/_catalog

Pods in Pending?
  └─> kubectl describe pod <name> → check Events
        ├─ "no nodes available"    → Section 2 (Node Recovery)
        ├─ "failed quota"          → Section 5 (CronJob Quota)
        └─ "FailedMount"           → Section 4 (NFS Recovery)

Nodes NotReady?
  └─> "Kubelet stopped posting"   → Section 2.3 (restart kubelet)
```
