---
title: "Distributed Cluster Quickstart"
updated: 2026-01-09
---

# Distributed Cluster Quickstart

This guide shows how to run Fluxibri across multiple machines using the
built‑in role profiles and a simple discovery baseline.

# # Prerequisites

-   Two or more hosts (laptop/server + optional Raspberry Pi). Install
    Docker and Go.
-   Overlay network strongly recommended so nodes can reach each other
    when NAT or guest Wi-Fi is involved. Follow [Overlay Network
    Quickstart](Overlay_Network_Quickstart.md) for Tailscale/WireGuard
    recipes.
-   A shared model cache directory improves first‑run times (see
    `docs/snippets/fluxshare_network.md`).

# # Step 1 --- Controller

On the controller host:

``` bash
# Ensure models (optional but recommended)
./fluxibri model ensure --verify-header

# Start controller services (Redis, llama_server, orchestrator, API)
./fluxibri up --role controller -v
```

Note the controller's reachable IP (overlay IP when using
Tailscale/WireGuard). Export it for worker nodes:

``` bash
export CTL_IP=100.64.0.10   # example Tailscale IP
```

# # Step 2 --- Worker nodes

On each worker host, point to the controller and start the worker
profile:

``` bash
# Environment overrides for remote controller
export REDIS_URL=redis://$CTL_IP:6379/0
export LLAMA_SERVER_ENDPOINT=http://$CTL_IP:8080

# Launch workers; choose tier binaries as needed
./fluxibri up --role workers --controller $CTL_IP -v
```

Workers automatically: - Dial the orchestrator with gRPC keepalive +
reconnect backoff. - Register themselves in the NodeRegistry (with retry
backoff) and send heartbeats. - Advertise scheduling metadata via
`NODE_TIER`, `NODE_MODELS`, and `NODE_WARM_CACHE` so the orchestrator
can route jobs to the right tier. - Publish hardware info once at
startup and then periodically.

# # Memvid & Warp-Core artefacts

-   Place `CTX_PERSIST_PATH`, the generated `*.warp.gob` metadata, and
    the Memvid MP4 directory on storage that every node can reach
    (FluxShare, NFS, SMB, etc.). Shared paths avoid rebuilding the index
    on each worker and keep retrieval consistent with the controller's
    state.
-   Set `MEMVID_PREVIEW=1` (or `MEMVID_PREVIEW_PATH`) when you want a
    playback-friendly copy (`*.preview.mp4`) for quick VLC inspections.
    The original `*.warp.mp4` remains lossless for Warp-Core while the
    preview helps validate that documents propagated correctly across
    the cluster.
-   The CLI automatically compiles services with the `warp_core` build
    tag when `CTX_STORE=warp`. Use `WARP_CORE_FORCE=1` to override
    profiles temporarily or `WARP_CORE_DISABLE=1` to debug legacy
    fallbacks.

# # Step 3 --- Verify

On the controller, list registered nodes and their metadata:

``` bash
./fluxibri nodes list
```

Add `--active 2m` to focus on nodes that have sent a heartbeat in the
last two minutes or `--json` for machine-readable output.

Prefer raw gRPC calls? The registry exposes the same data via
`ActiveSince`:

``` bash
grpcurl -plaintext -d '{"seconds": 120}' $CTL_IP:9000 fluxibri.orchestrator.NodeRegistry/ActiveSince
```

Or check the condensed TUI monitor:

``` bash
./fluxibri monitor
```

# # Troubleshooting

-   Registration retries: workers keep retrying `RegisterNode` with
    exponential backoff (base 500 ms, max 30 s).
-   TLS: set `GRPC_CERT_FILE`/`GRPC_KEY_FILE` on the controller and
    `GRPC_CA_FILE` (or `CA_CERT`) on workers to enable TLS.
-   Redis auth: set `REDIS_PASSWORD` consistently; the compose health
    checks and services honor it.
-   Mixed roles on one host: set a unique `NODE_IP` per process (e.g.,
    127.0.0.2/127.0.0.3) and mirror them in `infra/nodes.yaml`.

# # Next steps

-   For a deeper look at the registry internals, see
    [NodeRegistry](NodeRegistry.md).
-   To adopt an overlay network and richer discovery, see the
    architecture notes under
    `docs/4_explanation/architecture/Build_And_Distribution_Architecture.md`.

Takeaway: With controller/worker roles and the registry's heartbeats in
place, you can scale out across a few machines today and evolve to
discovery on an overlay later.
