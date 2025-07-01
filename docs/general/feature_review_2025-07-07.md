---
title: Feature Review 2025-07-07
summary: Consolidation check for overlapping or creeping features in Fluxibri.
updated: 2025-07-07
---

# Feature Creep and Duplicate Review

Recent planning added several experimental ideas. This short note cross-checks them with the current code base and roadmap.

## Findings


- **gRPC backchannel** – already implemented under `pkg/backchannel` and documented in [Backchannel How-To](../technical/concepts/Backchannel.md). The backlog entry CTX-18 now folds in cross-encoder scoring from CTX-16 so results refine themselves. No duplicate work detected.
- **Ragnarök benchmark** – only a minimal stub exists in `pkg/ragnarok`. It aligns with roadmap item CTX-11. Future work should focus on a single evaluation package to avoid parallel efforts.
- **Memvid store** – the Go stub (`pkg/memvid`) overlaps with experimental Rust bindings. Consolidate progress under CTX-19 and reference [memvid-rs](https://github.com/AllenDang/memvid-rs) once the FFI wrapper starts. The redundant CTX-19a entry in the roadmap was removed to avoid clutter.
- **Micro worker** – a new `cmd/worker_micro` binary exists. It should reuse the small worker logic where possible to limit maintenance overhead.
- **Chaos-Monkey cron** – appears in several guides and the backlog. Keep the implementation in `tests/README.md` as the single source and link to it from other documents.

Overall no immediate feature creep, but multiple documents reference the same tasks. Consolidating explanations under one guide per topic will keep the project clearer.
