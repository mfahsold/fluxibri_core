---
title: "Distributed Setup"
updated: 2026-01-09
---

# Distributed Setup

*A nimble hummingbird flits between machines, eager to share its cache.*

This guide installs a small systemd unit so every node mounts the shared
model directory on boot.

``` bash
sudo cp infra/systemd/mount-fluxshare.service /etc/systemd/system/
sudo cp infra/systemd/mount-fluxshare.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now mount-fluxshare.timer
```

The service calls `scripts/mount_model_cache.sh` and writes logs to
`/srv/fluxshare/logs/mount_cache.log`. Set `MODEL_CACHE_SERVER` in
`.env` to your NFS or SMB path so the script knows what to mount.

------------------------------------------------------------------------

Takeaway: once enabled, the timer keeps the model cache mounted and
records each attempt for easy debugging.
