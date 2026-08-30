---
title: "Phase 1 Execution Plan (Historical Bridge)"
summary: "Non-operational pointer for a retired March 2026 image and pre-pull proposal"
updated: 2026-08-30
status: historical
---

# Phase 1 Execution Plan (Historical Bridge)

> **Historical, non-operational document.** The former March 2026 plan mixed
> proposed image builds, machine-specific paths, unpinned tags, and Cluster
> assumptions that are not an approved or reproducible deployment procedure.
> Do not run commands from archived copies of that plan and do not use this
> page as evidence of a deployed image, pre-pull workload, or live Cluster
> state.

Fluxibri now has two runtime families with separate ownership. A local
workstation uses the native Pi plus loopback-only llama.cpp contract; Docker
Compose is a separate local application profile. Neither path is a shortcut to
shared Cluster deployment, image publication, or K3s reconciliation.

For the current, executable contract, use the appropriate owner document:

- [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md)
  for the native workstation status, model lock, and acceptance boundary.
- [Supported Runtimes](../../3_reference/Supported_Runtimes.md) for choosing
  between native workstation, Compose, and Cluster profiles.
- [Canonical Deployment Guide](../deploy/CANONICAL_DEPLOYMENT.md) for
  repository-supported Cluster deployment commands and preflight sequence.
- [Conceptual Architecture](../../4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md)
  for runtime ownership rather than live topology.
- [Cluster State](../../../deploy/k3s/CLUSTER_STATE.md) for the dated Cluster
  inventory and operator-owned live-state record.

New image changes, model changes, or scheduling work require a current issue,
an owned implementation and validation plan, and explicit operator approval.
This bridge intentionally preserves no shell commands, image tags, absolute
paths, or cleanup instructions from the retired proposal.
