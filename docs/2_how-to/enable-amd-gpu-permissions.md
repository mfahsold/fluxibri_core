---
title: 'Enable AMD GPU for K3s Workloads'
summary: 'Comprehensive guide for AMD GPU access in Kubernetes - permissions, Vulkan, ROCm configuration'
updated: 2025-12-03
---

This guide covers AMD GPU configuration for K3s workloads including permission setup, Vulkan environment, and ROCm integration.

## Quick Reference

| GPU         | GFX Version | HSA_OVERRIDE | Devices                       |
| ----------- | ----------- | ------------ | ----------------------------- |
| RX 7900 XTX | gfx1100     | 11.0.0       | /dev/dri/renderD128, /dev/kfd |
| RX 6800 XT  | gfx1030     | 10.3.0       | /dev/dri/renderD128, /dev/kfd |
| RX 5700 XT  | gfx1010     | 10.1.0       | /dev/dri/renderD128, /dev/kfd |

## Part 1: Device Permissions (KFD)

### Context

Observed error in container logs:

```text
permissions not set up properly. Either run ollama as root, 
or add you user account to the render group. 
open /dev/kfd: permission denied
```

This causes fallback to CPU mode and increases inference latency.

### Suggested Remedies

**Step 1**: On AMD GPU nodes, ensure the `render` group owns the device nodes:

```bash
sudo chgrp render /dev/kfd
sudo chmod g+rw /dev/kfd
```

**Step 2**: Configure a Node-level udev rule for persistence across reboots.
Sample `/etc/udev/rules.d/99-amd-gpu.rules`:

```text
KERNEL=="kfd", GROUP="render", MODE="0660"
```

**Step 3**: For Kubernetes containers, grant fsGroup with proper `securityContext`:

```yaml
modelServerPods:
  securityContext:
    runAsUser: 1000
    runAsGroup: 1000
    fsGroup: 1000
```

**Step 4**: As an interim (dev) workaround, start container as root with `securityContext.runAsUser: 0` — not recommended for production.

**Step 5**: Ensure the AMD device plugin exposes devices correctly:

```bash
kubectl get nodes -o json | jq '.items[].status.allocatable | select(.["amd.com/gpu"])'
```

## Part 2: Vulkan Environment Variables

For GPU-accelerated workloads using Vulkan (Real-ESRGAN, video processing, etc.):

```yaml
env:
  # Vulkan ICD loader
  - name: VK_ICD_FILENAMES
    value: "/usr/share/vulkan/icd.d/radeon_icd.x86_64.json"
  
  # Force RADV driver (Mesa open-source)
  - name: AMD_VULKAN_ICD
    value: "RADV"
  
  # Runtime directory for Vulkan
  - name: XDG_RUNTIME_DIR
    value: "/tmp"
```

### Verify Vulkan in Container

```bash
kubectl exec -n <namespace> <pod> -- vulkaninfo --summary
# Expected: deviceName = AMD Radeon Graphics (RADV GFX1100)
```

## Part 3: ROCm/HIP Environment Variables

For PyTorch ROCm, TensorFlow ROCm, or HIP-based applications:

```yaml
env:
  # Make GPU visible to HIP runtime
  - name: HIP_VISIBLE_DEVICES
    value: "0"
  
  # ROCr runtime visibility
  - name: ROCR_VISIBLE_DEVICES
    value: "0"
  
  # Override GFX version (wichtig für RDNA3!)
  - name: HSA_OVERRIDE_GFX_VERSION
    value: "11.0.0"  # Für RX 7900 XTX
```

### Verify ROCm in Container

```bash
kubectl exec -n <namespace> <pod> -- python3 -c "import torch; print(torch.cuda.is_available())"
# Expected: True (wenn PyTorch ROCm installiert)

kubectl exec -n <namespace> <pod> -- rocm-smi
# Zeigt GPU-Status wenn ROCm installiert
```

## Part 4: Complete Deployment Example

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: gpu-workload
spec:
  template:
    spec:
      containers:
        - name: app
          image: myapp:latest
          resources:
            limits:
              amd.com/gpu: "1"
              memory: "32Gi"
              cpu: "8"
          env:
            # Vulkan
            - name: VK_ICD_FILENAMES
              value: "/usr/share/vulkan/icd.d/radeon_icd.x86_64.json"
            - name: AMD_VULKAN_ICD
              value: "RADV"
            - name: XDG_RUNTIME_DIR
              value: "/tmp"
            # ROCm
            - name: HIP_VISIBLE_DEVICES
              value: "0"
            - name: ROCR_VISIBLE_DEVICES
              value: "0"
            - name: HSA_OVERRIDE_GFX_VERSION
              value: "11.0.0"
          securityContext:
            runAsUser: 0  # Dev only - use fsGroup in prod
      nodeSelector:
        kubernetes.io/arch: amd64
        # Optional: specific GPU node
        # kubernetes.io/hostname: codeai-fluxibriserver
```

## Part 5: AMD GPU Device Plugin

### Installation

```bash
kubectl apply -f https://raw.githubusercontent.com/ROCm/k8s-device-plugin/master/k8s-ds-amdgpu-dp.yaml
```

### Verify Plugin

```bash
# Check DaemonSet
kubectl get ds -n kube-system amd-gpu-device-plugin-daemonset

# Check node resources
kubectl describe node <gpu-node> | grep -A5 "Allocatable:"
# Should show: amd.com/gpu: 1
```

## Validation Checklist

1. **Device Plugin**: `kubectl get ds -n kube-system | grep amd-gpu`
2. **Node Resources**: `kubectl describe node <node> | grep "amd.com/gpu"`
3. **Pod Scheduling**: `kubectl get pod -o wide` - Pod auf GPU-Node?
4. **Device Mounts**: `kubectl exec <pod> -- ls -la /dev/dri/`
5. **Vulkan**: `kubectl exec <pod> -- vulkaninfo --summary`
6. **ROCm** (optional): `kubectl exec <pod> -- rocm-smi`

## Troubleshooting

### GPU nicht erkannt

```bash
# Auf dem Node prüfen
lspci | grep -i amd
ls -la /dev/dri/
ls -la /dev/kfd
```

### Permission Denied

```bash
# Auf dem Node
sudo usermod -aG render,video $USER
sudo chmod 666 /dev/dri/renderD128
sudo chmod 666 /dev/kfd
```

### Vulkan findet keine GPU

```bash
# ICD file vorhanden?
ls /usr/share/vulkan/icd.d/
# Falls nicht: mesa-vulkan-drivers installieren
```

## Security Note

Granting `runAsUser: 0` increases security risk. Prefer group-based device access and persistent udev rules for production environments.

## See Also

- [Tekton CI/CD Pipeline Setup](deploy/Tekton_CI_CD_Pipeline_Setup.md)
- [KubeAI Quick Reference](deploy/KubeAI_Quick_Reference.md)
- [K3s Worker Node Setup](deploy/K3s_Worker_Node_Setup.md)
