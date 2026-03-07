---
title: "Hybrid Laptop Workflow"
summary: "Bridge page for hybrid workflow links; canonical runtime behavior and onboarding live in active references."
updated: 2026-03-07
---

# Hybrid Laptop Workflow

This page exists to preserve historical links.

## Canonical Sources

- [Supported Runtimes](../../3_reference/Supported_Runtimes.md)
- [DEVELOPER_QUICKSTART.md](../../../DEVELOPER_QUICKSTART.md)

## Recommended Workflow

1. Start local-first with Docker Compose using [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md#tldr---local-first-wenn-kein-cluster-verf%C3%BCgbar).
2. Switch to K3s for full-feature workloads using [Supported Runtimes](../../3_reference/Supported_Runtimes.md#k3s-cluster-mode-full-feature).
3. Keep configuration and endpoints aligned with:
   - [config-global.yaml](../../../deploy/k3s/config-global.yaml)
   - [CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md)
