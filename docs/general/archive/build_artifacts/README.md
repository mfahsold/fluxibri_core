---
title: "Archived Build Artifacts"
summary: Historical build artifacts and CI outputs from development phases
updated: 2025-10-27
---

# Archived Build Artifacts

This directory contains historical build artifacts, CI/CD outputs, and build system remnants that have been moved during cleanup efforts. These artifacts are kept for debugging past build issues and understanding build system evolution.

## Contents

- **Docker build logs**: Cached image build outputs from previous versions
- **Build cache exports**: CI/CD build cache exports with digests
- **BuildX cache**: BuildKit cache layers from buildx builder instances
- **Build metadata**: Historical build timings, compiler flags, and toolchain versions

## Archival Context

Build artifacts were archived during the October 2025 build system optimization to reduce repository size and improve clone times. They represent build configurations that may no longer be relevant but preserve build history.

## Usage

These artifacts are **read-only**. For current build information:
- See `scripts/build/` for current build scripts and utilities
- See `docs/technical/guides/Build_Performance_Guide.md` for build optimization tips
- See `CHANGELOG.md` for build-related changes

## Archival Policy

- Vintage: October 2025 build system cleanup
- Retention: 1 year (after that, will be removed if no longer referenced)
- Access: Available for build debugging or infrastructure archaeology
