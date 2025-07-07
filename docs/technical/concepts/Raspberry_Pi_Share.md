---
title: Raspberry Pi Share
summary: Central store for model weights and configs on a Pi 5.
updated: 2026-07-11
---

# Raspberry Pi Share Architecture

*Tiny wings gather around a single feeder, sipping the same nectar together.*

This concept describes how a Raspberry Pi 5 hosts all Fluxibri models, container images and configuration files. Workers mount the share to reuse weights and logs.

## Overview

```
+-----------+       +------------+
| Raspi 5   |<----->|  Workers   |
| NFS/SMB   |       |  (many)    |
+-----------+       +------------+
```

The Pi exports `/srv/fluxshare` via NFS or SMB. Each worker mounts it as `/mnt/fluxibri-models`. Subfolders keep models, container images, logs and configs.

- `/srv/fluxshare/models` – GGUF and ONNX weights
- `/srv/fluxshare/images` – optional OCI layers
- `/srv/fluxshare/logs` – shared logs
- `/srv/fluxshare/config` – `.env` and `nodes.yaml`

## Pseudocode: Sync and Verification

```bash
# On each worker
if [ -n "$MODEL_CACHE_SERVER" ]; then
  mkdir -p "$MODEL_CACHE"
  mount "$MODEL_CACHE_SERVER" "$MODEL_CACHE"
fi

# periodic sync and verification
scripts/raspi_sync.sh
```

## Orchestrator Integration

- `nodes.yaml` lives on the share; workers read it at start.
- The orchestrator monitors `MODEL_CACHE` and triggers downloads when new versions appear.
- Logs collected under `logs/` simplify debugging across nodes.

## Task List

1. Install Raspberry Pi OS and update packages.
2. Create `/srv/fluxshare` with model, log and config subfolders.
3. Configure NFS or SMB exports with read/write access.
4. Add a simple HTTP server if using `MODEL_REGISTRY`.
5. Set `MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models` on each worker.
6. Mount the share via `scripts/mount_model_cache.sh` during boot.
7. Use `fluxibri model env` or `fluxibri pull` to populate the cache.
8. Store `nodes.yaml` and `.env` in `/srv/fluxshare/config`.
9. Enable a cron job with `rsync` as fallback backup or call `scripts/raspi_sync.sh`.
10. Verify models with `go run ./cmd/verify_models` after each sync (included in `raspi_sync.sh`).

### Permissions

*Even the busiest feeder needs the right welcome.*

When the share uses `root_squash` the Pi maps UID 0 to `nfsnobody`.
Grant execute rights or ACLs on `/srv/fluxshare/models` so unprivileged
users can list directories. The `lost+found` folder keeps its
`700` permissions.

## Takeaway

A single Raspberry Pi becomes the shared heart of the cluster, serving every worker the same models and configuration files. Automated mounts and simple sync scripts keep the flock in tune.
