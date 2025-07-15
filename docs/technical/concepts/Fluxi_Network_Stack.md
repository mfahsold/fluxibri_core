---
title: Fluxi Network Stack
summary: Overview of gRPC, SMB/NFS and Buildx builder in Fluxibri.
updated: 2026-12-12
---

*A shimmering thread of packets ties our flock together.*

Fluxibri relies on a few simple protocols so each node shares models and builds without heavy infrastructure.

## gRPC services

The orchestrator exposes gRPC endpoints on `ORCHESTRATOR_GRPC_PORT` (default `9000`). Workers register via `RegisterNode`, send heartbeats and stream generated tokens back. Smoke tests run `grpcurl` to verify the health endpoint. The NodeRegistry service is covered by integration tests in `pkg/noderegistry`.

## Shared model cache

Models live on a dedicated share reachable via NFS or SMB. We call this volume **FluxShare**. `MODEL_CACHE_SERVER` points to the location and `scripts/mount_model_cache.sh` mounts it at boot. [Raspberry Pi Share](Raspberry_Pi_Share.md) and [Samba Share Setup](../guides/Samba_Share_Setup.md) describe both options. This setup is stable; the smoke tests mount the share when available but skip gracefully if missing.
The same share often hosts a `logs` directory so all services can store output in one place. Configuration is covered under [Shared Log Storage](../guides/Logging.md#shared-log-storage).

## Distributed builds with Buildx

`fluxibri builder setup` attaches remote Docker daemons over TCP port `2375`. Buildx then spreads work across the nodes to build multi-arch images. The helper checks the Buildx version and prints each attached node. CI runs `scripts/check_buildx_node.sh` against every worker and aborts when a node fails. The process is mature but requires manual SSH keys for now.

## Local registry

All images are pushed to the registry container listening on port `5000`. Workers pull from there to keep versions in sync. Tests start a local registry and run `docker buildx bake` to confirm connectivity. The registry setup is considered stable for single-LAN deployments.

## Testing & maturity

Integration tests cover the NodeRegistry gRPC service and the local registry. Buildx scripts and share mounting rely on smoke tests. Samba/NFS setups vary across installations, so automated tests only check for mount availability. Overall the stack is production-ready on a local network but lacks end-to-end tests for WAN scenarios.

## Takeaway

A light set of protocols keeps the hummingbirds in tune: gRPC for control, a shared cache via NFS or SMB, and Buildx to compile images across the flock. These pieces form a robust base for local deployments.
