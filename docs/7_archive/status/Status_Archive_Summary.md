---
title: "Status Archive Summary"
summary: Consolidated pointers for archived status snapshots (latest: 2026-01-07) without sensitive details.
updated: 2026-01-07
---

# Status Archive Summary

## Where to find historical status

- January 2026: [docs/7_archive/status/README_STATUS_2026-01-07.md](README_STATUS_2026-01-07.md) (Fluxibri Quick Start snapshot; replaced by AGENTS.md + docs/index.md)
- October 2025: `docs/general/archive/status_october_2025/README.md`
- September 2025: `docs/general/archive/status_september_2025/README.md`
- July 2025: `docs/general/archive/status_july_2025/README.md`
- Legacy summaries and metrics: `docs/general/archive/status/README.md`

## Snapshot (Nov 17–22, 2025)

- Core services: KubeAI proxy, Open WebUI, n8n, Postgres, searxng reported healthy post-Axera cleanup.
- Models: `llmd-micro/small/big`, `llama3-2-3b`, plus legacy Qwen entries; Axera CRDs removed.
- Issues noted: direct `/v1` path via raw KubeAI service returned 404 (expected to front via API server); some monitoring/node-exporter pods pending; disk pressure on `codeai-worker-amd64` (98% full) evicted `node-exporter`.
- Access notes sanitized: DNS worked for Grafana/Prometheus on LAN and nip.io fallbacks; credentials removed in this summary.
- Cluster details (plans, hardware inventory, quick refs) for this window are consolidated in `docs/7_archive/cluster_2025_11/Cluster_2025_11_Summary.md`; see git history for the full per-file content.
- Older per-day status snapshots have been removed; use this summary as the only entry point for November 2025 archives.

Use this file as the single entry point for archived status logs; add new archived snapshots here instead of creating additional single-purpose files. For living status, update AGENTS.md and the docs index instead of creating new root-level status files.
