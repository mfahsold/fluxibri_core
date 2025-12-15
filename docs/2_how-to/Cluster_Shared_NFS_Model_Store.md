---
title: "Cluster shared NFS model store"
summary: "Create/use a shared RWX PVC for models (NFS-backed) and prefetch large GGUF files once for the whole cluster."
updated: 2025-12-15
---

## Goal

Have a single shared place for large model files (GGUF/etc) that can be mounted by multiple pods (`ReadWriteMany`).

## Create the shared PVC (DRY)

This repo keeps NFS server details out of git. Configure locally, then render/apply.

```bash
cd deploy/k3s/core/storage/shared-models-cache
cp config.env.example config.env

# Edit with your preferred editor (example: nano)
nano config.env

# Alternative: create config.env without an editor
# cat > config.env <<'EOF'
# NFS_SERVER=192.168.1.16
# NFS_PATH=/mnt/nfs-models
# NAMESPACE=kubeai-system
# PV_NAME=nfs-models-pv
# PVC_NAME=shared-models-cache
# CAPACITY=500Gi
# NFS_VERS=4.1
# EOF

# requires: kubectl, envsubst (gettext-base)
./apply.sh
```

## Initialize directory layout

Prereqs (on every node that will mount the PVC):

- Install NFS mount helpers: `sudo apt install -y nfs-common`
- Ensure the node can reach `NFS_SERVER` on port `2049/tcp` (NFS):
  - `ping -c 2 <NFS_SERVER>`
  - `nc -zvw2 <NFS_SERVER> 2049`

```bash
# Jobs have an immutable pod template; if the YAML changes, re-running requires delete+recreate.
scripts/k3s/models/init_shared_model_dirs.sh

# If only some nodes can reach the NFS server, force scheduling onto those nodes:
# scripts/k3s/models/init_shared_model_dirs.sh --node-selector fluxibri.io/nfs-models=true

# (manual alternative)
# kubectl -n kubeai-system delete job model-storage-init --ignore-not-found
# kubectl apply -f deploy/k3s/apps/shared-storage/model-storage-setup.yaml
# kubectl -n kubeai-system logs -f job/model-storage-init
```

Notes on permissions:

- Some NFS exports enforce permissions strictly; if you see `Permission denied` during prefetch, re-run the init Job (it applies permissive permissions for `/models/gguf`).
- The prefetch helper runs the downloader container as `root` inside the pod to avoid common NFS permission mismatches.

## Pick a “heavy but feasible” GGUF for 32GB + Vulkan

Practical choices to stress 32GB RAM (UMA) while still being runnable:

- `Qwen2.5-32B-Instruct` in `Q4_K_M` (heavier) or `Q3_K_M` (safer)
- `Qwen2.5-14B-Instruct` in `Q5_K_M` (often faster/safer)

## Prefetch into the shared store

Use the Kubernetes job helper (downloads once into the RWX PVC):

```bash
scripts/k3s/models/prefetch_gguf_to_shared_models.sh \
  --url "<https://.../model.gguf>" \
  --dest "qwen2.5-32b-instruct/q4_k_m/model.gguf"

# If only some nodes can reach the NFS server:
#   --node-selector fluxibri.io/nfs-models=true
```

Verify download progress (file size on the PVC):

```bash
JOB='prefetch-gguf-...'
POD=$(kubectl -n kubeai-system get pod -l job-name="$JOB" -o jsonpath='{.items[0].metadata.name}')

kubectl -n kubeai-system exec "$POD" -- sh -lc 'ls -lh /models/gguf/llm/qwen2.5-32b-instruct/q4_k_m/'
```

The file ends up at:

- `/models/gguf/llm/qwen2.5-32b-instruct/q4_k_m/model.gguf` (inside pods that mount `shared-models-cache`)
