---
title: Network Optimizations
summary: Trim latency across the local flock with a few configuration tweaks.
updated: 2025-07-08
---

*A nimble hum carries each packet across the canopy.*

This guide lists practical steps to keep Fluxibri responsive on a small LAN.

## Persistent gRPC channels

Workers connect to the orchestrator once and reuse the channel for registration and heartbeats on port `9000`. The Node Registry diagram shows how nodes share their address and stay alive:

```text
worker ── RegisterNode/Heartbeat ──▶ orchestrator
                               │
                               └─ writes infra/nodes.yaml
build host ── read nodes.yaml ─▶ buildx attach over 2375 ─▶ worker
build host ── push images 5000 ─▶ registry ── pull ─▶ worker
```

Keeping these connections open avoids repeated TCP handshakes, so TCP Fast Open provides little benefit.

## Edge caches

Set `MODEL_CACHE_SERVER=<host>:/srv/fluxshare/models` in your `.env` to mount a shared NFS volume. The local Docker registry listens on `${REGISTRY_PORT:-5000}` and stores all container layers. Together these caches act like a tiny CDN and remove most external traffic.

## When to consider HTTP/3

gRPC currently uses HTTP/2 over TCP. QUIC-based HTTP/3 could help on lossy WiFi links but remains experimental. Monitor upstream libraries and revisit once support stabilises.

## WiFi notes

Large model transfers work best on a quiet 5 GHz channel or wired Ethernet. Enable your router's QoS/WMM features so control messages don't compete with bulk downloads. [WiFi and NFS Monitoring](WiFi_NFS_Monitoring.md) covers packet loss checks and automatic remounts.

## Security

Enable TLS on the gRPC endpoints for production deployments. See [Security Best Practices](Security_Best_Practices.md#tls-and-mtls-setup) for certificate helpers.

## Takeaway

A small amount of local caching and a solid wireless setup keep the hummingbird fleet snappy. Stick with gRPC over HTTP/2 for now and keep an eye on QUIC improvements.

