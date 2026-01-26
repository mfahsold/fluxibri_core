---
title: "Axera NPU (AX8850/AX650) Integration Guide"
summary: "Comprehensive guide for onboarding, configuring, and deploying Axera NPUs on Raspberry Pi 5"
updated: 2026-01-26
---

# Axera NPU Integration Guide

This guide provides a unified workflow for integrating Axera Semiconductor NPUs (specifically the AX8850/AX650 found in the M5Stack LLM-8850) into the Fluxibri cluster.

## 1. Hardware Onboarding

### 1.1 Detection

Verify the NPU is physically detected on your Raspberry Pi 5:

```bash
lspci | grep -i axera
# Expected: 0001:01:00.0 Multimedia video controller: Axera Semiconductor Co., Ltd Device 0650
```

### 1.2 SDK & Drivers

The NPU requires the Axera AXCL SDK and kernel modules.

1. **Drivers**: Ensure `axcl_host` and related modules are loaded.

   ```bash
   lsmod | grep ax
   # Should show: ax_pcie_p2p_rc, axcl_host, ax_pcie_mmb, etc.
   ```

2. **SDK**: Install the AXCL SDK (typically under `/opt/axcl`).

   ```bash
   export AXCL_ROOT=/opt/axcl
   $AXCL_ROOT/bin/axinfo  # Verify NPU info
   ```

## 2. Native Inference Backend (`ax-llm`)

For native inference outside Kubernetes, build the `ax-llm` engine:

```bash
git clone https://github.com/AXERA-TECH/ax-llm.git
cd ax-llm && mkdir build && cd build
cmake .. -DAXCL_ROOT=/opt/axcl -DCMAKE_BUILD_TYPE=Release
make -j4
```

Refer to the official [ax-llm documentation](https://github.com/AXERA-TECH/ax-llm) for specific runtime flags.

## 3. Kubernetes Integration

Fluxibri uses a custom Device Plugin to expose the NPU as a schedulable resource.

### 3.1 Device Plugin Deployment

The Device Plugin registers the NPU as `axera.com/npu`.

```bash
# Deploy the DaemonSet
kubectl apply -k deploy/k3s/core/device-plugins/
```

### 3.2 Requesting NPU in Pods

To use the NPU, add a resource limit to your pod specification:

```yaml
resources:
  limits:
    axera.com/npu: 1
```

## 4. Model Onboarding

Fluxibri automates the syncing of Axera-quantized models (ONNX/Axmodel) to the cluster.

### 4.1 Vendor Package Installation (on Node)

If using the M5Stack vendor packages:

```bash
sudo apt install lib-llm llm-model-[Model]
```

### 4.2 Syncing to PVC

Use the `fluxibri` CLI or helper scripts to move models into the cluster's persistent storage:

```bash
# Example sync command
./scripts/models/sync_axera_assets.sh \
  --remote <user>@<NODE_IP> \
  --bundle [Model] \
  --model [Model]
```

## 5. Troubleshooting

- **Device not found**: Check PCIe connection and `dmesg | grep axcl`.
- **Permission denied**: Ensure your user is in the `video` or `render` group, or check `/dev/axcl_host` permissions.
- **Plugin not registering**: Check the logs of the `axera-device-plugin` pod in the `kube-system` namespace.
