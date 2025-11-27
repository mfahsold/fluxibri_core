---
title: 'Enable AMD GPU permissions for Ollama pods'
summary: 'Step-by-step guidance to fix permission issues (KFD) affecting GPU access in Ollama containers.'
updated: 2025-11-16
---

This short guide contains pragmatic steps to resolve `open /dev/kfd: permission denied` errors observed when Ollama attempts to access AMD GPUs in a container environment.

Context
-------
- Observed error in Ollama logs: `permissions not set up properly. Either run ollama as root, or add you user account to the render group. open /dev/kfd: permission denied`.
- This causes the model server to fallback to CPU mode and increases inference latency.

Suggested remedies
------------------

1. On AMD GPU nodes, ensure the `render` group owns the device nodes and is accessible to the container user (or add appropriate `fsGroup`).
   - On the node, run as root:

```bash
sudo chgrp render /dev/kfd
sudo chmod g+rw /dev/kfd
```

2. If possible, configure a Node-level udev rule (systemd) so the permissions persist across reboots.
   - Sample `/etc/udev/rules.d/99-amd-gpu.rules`:

```text
KERNEL=="kfd", GROUP="render", MODE="0660"
```

3. For Kubernetes containers, grant fsGroup with a proper `securityContext` in `kubeai-config` for AMD GPU profile(s) using `modelServerPods.securityContext.fsGroup => 1000` and `runAsUser` where applicable. Example patch in `kubeai-config`:

```yaml
modelServerPods:
  securityContext:
    runAsUser: 1000
    runAsGroup: 1000
    fsGroup: 1000
```

4. As an interim (dev) workaround, the Ollama container can be started as root by setting `securityContext.runAsUser: 0` in `models` or `modelServerPods` — this is not recommended for production.

5. Ensure the AMD device plugin and the kubelet are configured to expose devices correctly. Validate with the node's `kubectl get node` and ensure `amd.com/gpu` resource is available.


Validation
----------

1. After changes, restart the Ollama pod and observe logs for `amdgpu is supported` without the permission error.
2. Confirm that model loads and the runner starts with GPU available. Example: look for `memory.available` and `GPUs` in Ollama logs.

Security note
-------------
Granting `runAsUser: 0` increases security risk. Prefer group-based device access and persistent udev rules.

If you want I can prepare a Helm patch to insert these securityContext changes for AMD GPU resource profiles and a systemd/udev template - tell me if you prefer `fsGroup` or root workarounds and I will implement it.
