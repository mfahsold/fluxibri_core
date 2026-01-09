---
title: "Changelog (moved)"
summary: "This page was moved to docs/7_archive/CHANGELOG_archived_2026_01_09.md for historical reference"
updated: 2026-01-09
---

# Changelog

*Feathered scribes track each shimmer of progress.*

All notable changes to this project will be documented in this file.

<!-- markdownlint-disable MD007 MD025 MD030 -->

# Unreleased

## [2026-01-09-VI] - Cluster Stabilization + Exo-Only Inference

### Changed
- **Node baseline DaemonSet** installs missing packages via host chroot (adds `nfs-common`) and uses higher resource limits for apt operations
- **Monitoring stack** consolidated to the `monitoring` Helm release; operator affinity removed to allow scheduling on non-GPU nodes
- **Cleanup CronJob** now uses local registry image `192.168.1.12:5000/fluxibri/kubectl:v1.31.1` (config-global updated)
- **n8n scheduling** pinned to non-GPU nodes (`fluxibri.ai/gpu-enabled=false`) and labels aligned with the existing selector set
- **Exo-only inference** cleanup: removed Ollama CPU deployment + test script; updated Exo kustomization/docs and app configs to target `exo-api.exo-system:52415`
- **Montage AI** now points to Exo OpenAI-compatible API and drops legacy Ollama env var

### Impact
- ✅ Shared NFS storage mounts reliably (model storage init completes)
- ✅ Monitoring + Prometheus schedule cleanly on non-GPU nodes
- ✅ Single inference endpoint aligned to Exo across active configs

<!-- Truncated for brevity in this file; full changelog previously archived -->
