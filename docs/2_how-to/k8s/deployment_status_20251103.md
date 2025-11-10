---
title: Deployment Status
summary: Current state of the Fluxibri multi-node K3s cluster and operational checklist.
updated: 2025-11-07
---

## Snapshot — 2025-11-07

This page tracks the live state of the KubeAI/K3s installation. The cluster now spans the Raspberry Pi coordinator, the laptop worker, and the new desktop GPU worker. Use this document as the single source of truth before touching the cluster.

## Cluster Topology

- **Control Plane**: `raspillm8850` (`192.168.1.13`, Debian 13, k3s v1.33.5+k3s1)
- **GPU Worker**: `codeai-fluxibriserver` (`192.168.1.215`, Ubuntu 24.04.3, AMD ROCm; allocates `amd.com/gpu=2`)
- **CPU Worker**: `codeai-thinkpad-x1-carbon-5th` (`192.168.1.37`, Ubuntu 24.04.3)
- **Auxiliary Worker**: `pi-worker-1` (`192.168.1.220`, Debian 13)

`sudo kubectl get nodes -o wide` (run on the coordinator) shows all four nodes in `Ready` state after a control-plane restart.

## Services & Workloads

- **KubeAI Operator** (`kubeai-…`) and Redis dependencies are healthy.
- **Model Pods**: `model-qwen2-5-0-5b-cpu` (vLLM CPU) and `model-qwen2-5-0-5b-ollama` are both `Running` after the Hugging Face secret rollout.
- **Open WebUI** now starts successfully on the laptop worker. The blocking PVC mount issue was resolved by pre-creating `/var/lib/rancher/k3s/storage` on the node (see Operational Notes).
- **Long-running Add-ons**: SearxNG, n8n/Postgres, splash-screen are stable; restart counts only reflect the recent k3s service restart.

## Operational Notes

- **GPU Availability**: The ROCm device plugin DaemonSet reports `allocatable amd.com/gpu=2` on `codeai-fluxibriserver`. Use the node selector `accelerator=amd-gpu` for GPU-bound workloads.
- **Open WebUI PVC**: K3s’s `local-path` provisioner expects `/var/lib/rancher/k3s/storage/` to exist on each worker. Run `./scripts/k3s/prepare_local_path_storage.sh` on every worker (with sudo privileges) right after joining:

  ```bash
  ./scripts/k3s/prepare_local_path_storage.sh
  ./scripts/k3s/prepare_local_path_storage.sh /var/lib/rancher/k3s/storage pvc-<uid>_kubeai-system_open-webui  # optional per-PVC fix
  ```

  The script sets the required permissions (`0755` on base paths, `0777` on the PVC directory) to prevent `MountVolume.NewMounter` errors.

- **Secrets**: Maintain the `kubeai-huggingface` secret on the coordinator (`kubeai-system` namespace) with both `hfToken` and `huggingfaceToken`. Recreate after every token rotation using `./scripts/k3s/apply_hf_secret.sh [namespace]` (defaults to `kubeai-system`).
- **Restart Procedure**: A simple `sudo systemctl restart k3s` on the coordinator followed by `sudo kubectl get nodes` is sufficient to verify recovery. All worker nodes rejoined automatically in the latest restart.

## Outstanding Tasks

- Migrate the manual Hugging Face secret workflow into IaC (sealed secret or Helm values).
- Add an automation step to create the local-path storage directory when bootstrapping new workers.
- Monitor Open WebUI upgrades; image `ghcr.io/open-webui/open-webui:0.6.33` pulls ~1.7 GB and takes ~4 minutes on Wi-Fi. Pre-pulling the image via `nerdctl pull` on the worker prevents long init times.
