---
title: Reuse vs Recompute
summary: Estimating energy savings when reusing text chunks instead of generating them anew.
updated: 2025-06-24
---

With a quick flutter between caches, our hummingbird avoids unneeded work.

Fluxi ReStruc stores earlier revisions in a memvid-powered graph. When a user requests changes, the orchestrator only regenerates the new or modified chunks and reuses everything else.

## Sample numbers

`Local_Hardware_Performance.md` notes roughly **0.03 kWh** to produce 100 tokens on a small CPU worker. If we can reuse 70 % of a 1000‑token document, only 300 tokens need new computation. That trims energy use from **0.3 kWh** down to **0.09 kWh**.

GPU workers draw more power, around **0.08 kWh** per 100 tokens in heavy mode. Reuse reduces this cost proportionally.

## Takeaway

Reusing chunks instead of recomputing them slashes inference time and keeps power draw low. The more often teams iterate on existing drafts, the greater the energy savings.

## Persistent graph memory

With a soft wingbeat every important prompt lands inside the memvid graph. Even
neutral feedback is logged so later sessions can reuse these snippets instead of
starting from scratch. When the energy manager reports plenty of solar or
battery power, Fluxibri rebuilds the index in the background. The strategies
stored there follow the Alpha Evolve ideas and adapt over time, meaning future
tasks on similar documents cost even less.

## Relationship insights

A narrow context can still sparkle when our graph highlights the right edges.
Each snippet is tagged with its topic and source document. Fluxibri links prompts
that touch the same themes so the orchestrator can fetch only the closest
neighbours. The resulting mini context keeps token use low while past sessions
offer richer guidance.

## Central graph store

Even a short rest powers our hummingbird for a long flight. All prompts, documents
and strategy hints flow into a single memvid graph so nothing scatters across
folders. The Energy Manager schedules heavy rebuilds when PV or battery levels
allow. In eco mode only small deltas are added, keeping the index lean while
preserving every relationship.
