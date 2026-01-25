---
title: "Axera NPU Kubernetes Device Plugin"
summary: "How to integrate the Axera AX650 NPU into Kubernetes as a schedulable resource using a custom Device Plugin"
updated: 2025-12-15
---

# Axera NPU Kubernetes Device Plugin

## Overview

This guide explains how to integrate the Axera AX650 NPU on the Raspberry Pi 5 (M5Stack LLM-8850) into your Kubernetes cluster as a schedulable resource.

**Problem**: The NPU hardware is installed and working, but Kubernetes doesn't know about it.

**Solution**: A Kubernetes Device Plugin that:
- Detects the NPU hardware (`/dev/axcl_host`)
- Registers it as an extended resource: `axera.com/npu: 1`
- Automatically mounts devices and `/proc/ax_proc` into pods that request the NPU

## Architecture

```
┌─────────────────────────────────────────────────┐
│  Kubernetes Node: control-plane                  │
│                                                  │
│  ┌────────────────────┐                         │
│  │  Kubelet           │                         │
│  │  ┌──────────────┐  │                         │
│  │  │ Device Plugin│◄─┼─────────────┐           │
│  │  │ Manager      │  │             │           │
│  │  └──────────────┘  │             │           │
│  └────────────────────┘             │           │
│                                      │           │
│  ┌────────────────────────────────┐ │           │
│  │ Axera Device Plugin DaemonSet  │─┘           │
│  │                                │             │
│  │ - Discovers /dev/axcl_host     │             │
│  │ - Registers axera.com/npu: 1   │             │
│  │ - Handles device allocation    │             │
│  └────────────────────────────────┘             │
│                                                  │
│  Hardware:                                       │
│  /dev/axcl_host  ← AX650 NPU                    │
│  /proc/ax_proc/  ← NPU status/monitoring        │
└─────────────────────────────────────────────────┘
```

## Files Created

1. **Device Plugin Binary**:
   - `cmd/axera-device-plugin/main.go` - Go implementation
   - `cmd/axera-device-plugin/Dockerfile` - Container image

2. **Kubernetes Manifests**:
   - `deploy/k3s/core/device-plugins/axera-device-plugin.yaml` - DaemonSet

## Prerequisites

### On the Raspberry Pi (control-plane):

1. ✅ **Hardware**: M5Stack LLM-8850 (AX650 NPU) installed in PCIe slot
2. ✅ **Drivers**: Axera kernel modules loaded
   ```bash
   ssh control-plane 'lsmod | grep ax'
   # Should show: ax_pcie_p2p_rc, axcl_host, ax_pcie_mmb, etc.
   ```

3. ✅ **Device Nodes**: NPU device exists
   ```bash
  ssh control-plane 'ls -la /dev/axcl_host /proc/ax_proc'
   ```

### On the Development Machine:

1. Docker with buildx for ARM64
2. kubectl access to the cluster
3. Container registry (local or remote)

## Build and Deploy

### Step 1: Build the Device Plugin Image

```bash
cd /home/<user>/fluxibri_core

# Build for ARM64 (Raspberry Pi architecture)
docker buildx build \
  --platform linux/arm64 \
  -f cmd/axera-device-plugin/Dockerfile \
  -t localhost:5000/axera-device-plugin:latest \
  .

# Push to your local registry
docker push localhost:5000/axera-device-plugin:latest
```

**Alternative with multi-arch:**
```bash
docker buildx build \
  --platform linux/arm64,linux/amd64 \
  -f cmd/axera-device-plugin/Dockerfile \
  -t localhost:5000/axera-device-plugin:latest \
  --push \
  .
```

### Step 2: Deploy the DaemonSet

```bash
# Deploy the device plugin
kubectl apply -f deploy/k3s/core/device-plugins/axera-device-plugin.yaml

# Check DaemonSet status
kubectl get daemonset -n kube-system axera-device-plugin-daemonset

# Expected output:
# NAME                            DESIRED   CURRENT   READY   UP-TO-DATE   AVAILABLE
# axera-device-plugin-daemonset   1         1         1       1            1
```

### Step 3: Verify Device Plugin is Running

```bash
# Check pod status
kubectl get pods -n kube-system -l name=axera-device-plugin-ds

# Check logs
kubectl logs -n kube-system -l name=axera-device-plugin-ds --tail=50

# Expected log output:
# Starting Axera NPU Device Plugin
# Looking for NPU devices at: /dev/axcl_host or /dev/axcl0
# Found Axera NPU at /dev/axcl_host
# Successfully registered with kubelet
# Registered 1 device(s) as resource: axera.com/npu
```

### Step 4: Verify NPU Resource is Available

```bash
# Check node capacity
kubectl get node control-plane -o json | jq '.status.capacity'

# Should now show:
# {
#   "cpu": "4",
#   "ephemeral-storage": "60784820Ki",
#   "memory": "16219Mi",
#   "pods": "110",
#   "axera.com/npu": "1"    ← NEW!
# }
```

```bash
# Check allocatable resources
kubectl get node control-plane -o json | jq '.status.allocatable'

# Should also show:
# {
#   ...
#   "axera.com/npu": "1"    ← NEW!
# }
```

## Testing the Device Plugin

### Test 1: Simple Pod Requesting NPU

Create a test pod that requests the NPU:

```bash
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: Pod
metadata:
  name: axera-npu-test
  namespace: default
spec:
  restartPolicy: Never
  nodeSelector:
    kubernetes.io/hostname: control-plane
  containers:
  - name: test
    image: alpine:3.19
    command:
    - sh
    - -c
    - |
      echo "=== NPU Device Check ==="
      ls -la /dev/axcl* || echo "No axcl devices"
      echo ""
      echo "=== NPU Proc Check (mounted at /ax_proc) ==="
      ls -la /ax_proc || echo "No ax_proc"
      echo ""
      echo "=== Sleep for inspection ==="
      sleep 3600
    resources:
      limits:
        axera.com/npu: 1
      requests:
        axera.com/npu: 1
EOF

# Wait for pod to start
kubectl wait --for=condition=Ready pod/axera-npu-test --timeout=60s

# Check pod logs
kubectl logs axera-npu-test

# Expected output:
# === NPU Device Check ===
# crw-rw-rw- 1 root root ... /dev/axcl_host
#
# === NPU Proc Check (mounted at /ax_proc) ===
# dr-xr-xr-x ... /ax_proc
```

### Test 2: Verify Device Allocation in Pod Spec

```bash
# Describe the pod to see allocated devices
kubectl describe pod axera-npu-test

# Look for:
# Limits:
#   axera.com/npu: 1
# Requests:
#   axera.com/npu: 1
```

### Test 3: Clean Up Test Pod

```bash
kubectl delete pod axera-npu-test
```

## Integration with KubeAI Models

Now that the NPU is a Kubernetes resource, you can request it in your model deployments:

```yaml
# deploy/k3s/kubeai/models/qwen3-axera-npu.yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen3-0.6b-axera
  namespace: kubeai-system
spec:
  features: [TextGeneration]
  owner: AXERA-TECH
  url: hf://AXERA-TECH/Qwen3-0.6B-axera
  engine: axera-worker
  resourceProfile: axera-npu
  minReplicas: 1
  maxReplicas: 1
  targetRequests: 100
---
# Resource profile in system ConfigMap
apiVersion: v1
kind: ConfigMap
metadata:
  name: kubeai-config
  namespace: kubeai-system
data:
  system.yaml: |
    resourceProfiles:
      axera-npu:
        imageName: fluxibri-axera-worker:latest
        requests:
          cpu: "500m"
          memory: "1Gi"
          axera.com/npu: "1"    # Request NPU
        limits:
          cpu: "2"
          memory: "2Gi"
          axera.com/npu: "1"    # Limit NPU
        nodeSelector:
          kubernetes.io/hostname: control-plane
```

## Troubleshooting

### Device Plugin Not Starting

**Check logs:**
```bash
kubectl logs -n kube-system -l name=axera-device-plugin-ds
```

**Common issues:**

1. **NPU device not found**:
   ```
   WARNING: No Axera NPU device found at /dev/axcl_host or /dev/axcl0
   ```

   **Solution**: Check on the Raspberry Pi:
   ```bash
   ssh control-plane 'ls -la /dev/axcl*'
   ssh control-plane 'lsmod | grep ax'
   ssh control-plane 'dmesg | grep -i axera | tail -20'
   ```

2. **Permission denied on /var/lib/kubelet**:
   ```
   failed to create listener: permission denied
   ```

   **Solution**: Ensure the DaemonSet has `hostNetwork: true` and proper volume mounts.

### NPU Resource Not Showing

**Check device plugin registration:**
```bash
# On the Raspberry Pi node
ssh control-plane 'ls -la /var/lib/kubelet/device-plugins/'
# Should show: axera-npu.sock

# Check kubelet logs
ssh control-plane 'sudo journalctl -u k3s -n 100 | grep -i "device plugin\|axera"'
```

### Pod Stuck in Pending

**Check pod events:**
```bash
kubectl describe pod <pod-name>

# Look for:
# Warning  FailedScheduling  ... 0/6 nodes are available: 1 Insufficient axera.com/npu
```

**Solution**: Ensure the NPU resource is available and not already allocated:
```bash
kubectl describe node control-plane | grep -A 5 "Allocated resources"
```

## How It Works

### Device Plugin Workflow

1. **Discovery**:
   - DaemonSet starts on `control-plane` (via `nodeSelector`)
   - Plugin checks for `/dev/axcl_host` or `/dev/axcl0`
   - If found, creates device entry: `ID: "axera-npu-0", Health: Healthy`

2. **Registration**:
   - Plugin creates Unix socket: `/var/lib/kubelet/device-plugins/axera-npu.sock`
   - Connects to kubelet at `/var/lib/kubelet/device-plugins/kubelet.sock`
   - Sends `RegisterRequest` with resource name: `axera.com/npu`

3. **ListAndWatch**:
   - Kubelet calls `ListAndWatch()` to get device list
   - Plugin streams device status updates
   - Periodic health checks every 30s

4. **Allocation**:
   - When a pod requests `axera.com/npu: 1`
   - Kubelet calls `Allocate()` with device IDs
   - Plugin returns:
     - Device mounts: `/dev/axcl_host`
     - Volume mounts: `/proc/ax_proc`
   - Kubelet injects these into the pod spec

### Key Device Plugin API Methods

| Method                     | Purpose                 | Implementation                              |
| -------------------------- | ----------------------- | ------------------------------------------- |
| `GetDevicePluginOptions()` | Plugin capabilities     | Returns options (no pre-start)              |
| `ListAndWatch()`           | Stream device list      | Reports 1 NPU device, health checks         |
| `Allocate()`               | Allocate devices to pod | Mounts `/dev/axcl_host` and `/proc/ax_proc` |
| `PreStartContainer()`      | Pre-start hooks         | Not used (returns empty)                    |

## Next Steps

1. ✅ **Device Plugin Running**: NPU is now a Kubernetes resource
2. 🔄 **Update KubeAI Models**: Add `axera.com/npu: 1` to resource profiles
3. 🔄 **Test Inference**: Deploy a model and verify NPU usage
4. 🔄 **Monitor**: Check NPU utilization in pods

## References

- **Kubernetes Device Plugin API**: https://kubernetes.io/docs/concepts/extend-kubernetes/compute-storage-net/device-plugins/
- **NVIDIA Device Plugin** (reference implementation): https://github.com/NVIDIA/k8s-device-plugin
- **Axera NPU Documentation**: `/home/<user>/fluxibri_core/docs/2_how-to/deploy/AX8850_NPU_QUICK_START.md`

## Maintenance

### Updating the Device Plugin

```bash
# Rebuild and push
docker buildx build \
  --platform linux/arm64 \
  -f cmd/axera-device-plugin/Dockerfile \
  -t localhost:5000/axera-device-plugin:v1.1 \
  --push \
  .

# Update DaemonSet image
kubectl set image daemonset/axera-device-plugin-daemonset \
  -n kube-system \
  axera-device-plugin-ctr=localhost:5000/axera-device-plugin:v1.1

# Verify rollout
kubectl rollout status daemonset/axera-device-plugin-daemonset -n kube-system
```

### Removing the Device Plugin

```bash
# Delete DaemonSet
kubectl delete -f deploy/k3s/core/device-plugins/axera-device-plugin.yaml

# Verify resource is removed from node
kubectl get node control-plane -o json | jq '.status.capacity' | grep npu
# Should return nothing
```
