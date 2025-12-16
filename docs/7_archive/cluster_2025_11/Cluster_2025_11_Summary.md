---
title: "Cluster 2025-11 Archive Summary"
summary: Consolidated snapshot of the November 2025 cluster state and cleanup notes.
updated: 2025-12-16
---

# Cluster 2025-11 Archive Summary

- Captures post-Axera baseline for K3s + KubeAI (Open WebUI, n8n, searxng, Postgres) reported as healthy after Axera removal.
- Model catalog at the time: `llmd-micro/small/big`, `llama3-2-3b`, legacy Qwen variants; Axera CRDs removed.
- Observed issues then: direct `/v1` via raw KubeAI service returned 404 (expected API server front), some monitoring/node-exporter pods pending/ImagePullBackOff, disk pressure on `codeai-worker-amd64` with evicted node-exporter.
- Deployment/infra artifacts (install plans, quick refs, hardware inventory) have been consolidated here; see git history for full tables and runbooks.

Use this single file as the entry point for the November 2025 cluster archive. Add any future retrospectives for that window here instead of creating new per-file snapshots.
