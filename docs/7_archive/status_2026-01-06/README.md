---
title: "Archived Status Documents (2024-2025)"
summary: "Historical cluster status and analysis - superseded by AGENTS.md"
updated: 2026-01-06
---

# Archived Status Documents

## Reason for Archival

These documents contained **point-in-time** status and analysis from 2024-2025 that is now outdated. They have been replaced by:

- **Current Status:** [AGENTS.md](../../../AGENTS.md) - Living document, always up-to-date
- **Architecture:** [docs/4_explanation/architecture/](../../4_explanation/architecture/)
- **Operational Guides:** [docs/2_how-to/](../../2_how-to/)

## Archived Files

### 1. Worker_Architecture_Status.md
- **Original Date:** 2024-Q3
- **Content:** Worker node architecture analysis (CGO, llama.cpp, bitnet)
- **Superseded By:** Exo P2P inference (deployed 2026-01-05)
- **Reason:** CGO workers deprecated, replaced by Exo distributed architecture

### 2. Container_Registry_Architecture_Decision.md
- **Original Date:** 2024-Q4
- **Content:** Registry selection decision (Harbor vs Docker Registry)
- **Superseded By:** Docker Registry deployed at `192.168.1.12:5000` with TLS
- **Reason:** Decision implemented, no longer a comparison document

### 3. SOTA_GAP_ANALYSIS_2025.md
- **Original Date:** 2025-Q1
- **Content:** Gap analysis comparing Fluxibri to SOTA practices (KubeAI, vLLM, Ollama)
- **Superseded By:** Current implementation uses Exo + Kepler + MCP (SOTA 2026)
- **Reason:** Stack changed significantly (KubeAI/vLLM/Ollama removed, Exo deployed)

## Migration Notes

**If you need historical context:**
- **Worker architecture evolution:** See [ARCHIVE_EXECUTION_SUMMARY.md](../../../ARCHIVE_EXECUTION_SUMMARY.md)
- **Registry implementation:** See [deploy/k3s/base/registry.yaml](../../../deploy/k3s/base/registry.yaml)
- **Current SOTA practices:** See [AGENTS.md Core Principles](../../../AGENTS.md#-core-principles-sota-2026)

**For current cluster state:**
- **Operational Status:** [AGENTS.md § Operational Baseline](../../../AGENTS.md#-operational-baseline-january-2026)
- **Architecture:** [AGENTS.md § Architecture](../../../AGENTS.md#-architecture-current-state---january-2026)
- **Performance:** [BENCHMARK_POSTCLEANUP_ANALYSIS.md](../../../BENCHMARK_POSTCLEANUP_ANALYSIS.md)

## Lessons Learned

- **Don't maintain status docs separately** - Use living documents (AGENTS.md)
- **Archive point-in-time analysis** - Useful for history, not operations
- **Single source of truth** - AGENTS.md is canonical, other docs reference it
- **Date-stamp archives** - Clear what's historical vs current

## Date Archived

2026-01-06
