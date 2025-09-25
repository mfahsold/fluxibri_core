---
title: FluxShare Network Storage
summary: Shared model storage setup via NFS or Samba for multi-node dev.
updated: 2025-09-26
---

## FluxShare network storage

*One feeder keeps every model within reach.*

The shared volume **FluxShare** lives under `/srv/fluxshare` and is exported via NFS or Samba.
Mount it on each node as `/mnt/fluxibri-models` and set `MODEL_CACHE_SERVER` accordingly.
Samba users expose the share as `[FluxShare]` in `smb.conf`.

Takeaway: ensure FluxShare is online before running `fluxibri devstack`.

`fluxibri devstack` now waits until the Redis container reports a `healthy`
status. Set `REDIS_CONTAINER_NAME` when your container isn't named
`redis-stack`.
