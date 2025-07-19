---
title: Multi-Arch Build
summary: Build Fluxibri images for AMD64 and ARM64.
updated: 2026-12-30
---

*A swift hummingbird beats its wings across architectures.*

# Multi-Arch Build

This guide outlines the minimal steps to build Fluxibri for both **amd64** and **arm64**. Use the `fluxibri build` helper on each platform and verify your environment before cross-compiling.

## 1. Verify Tools

Check that the cross compiler is available on x86 hosts:

```bash
aarch64-linux-gnu-gcc -v
```

Ensure Buildx is recent enough for multi-platform builds:

```bash
docker buildx version
```

> **Note**: Buildx ≥0.20 needs filesystem entitlements for cache mounts.
> Set `BUILDX_BAKE_ENTITLEMENTS_FS=0` or run
> `docker buildx bake --allow=fs=<path>`. Read more in
> [Buildx cache troubleshooting](Troubleshooting.md#buildx-cache-troubleshooting).

Install `gcc-aarch64-linux-gnu` when the compiler is missing.

## 2. Build per Architecture

Run the helper for each target:

```bash
fluxibri build --platform linux/amd64
fluxibri build --platform linux/arm64
```

The command pushes the resulting images to the registry configured via `KO_DOCKER_REPO`.

## Takeaway

Run `fluxibri build` with the desired platform flag after confirming `aarch64-linux-gnu-gcc` and an up-to-date Buildx.
