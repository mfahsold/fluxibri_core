---
title: Reuse vs Recompute
summary: Estimating energy savings when reusing text chunks instead of generating them anew.
updated: 2025-06-22
---

With a quick flutter between caches, our hummingbird avoids unneeded work.

Fluxi ReStruc stores earlier revisions in a memvid-powered graph. When a user requests changes, the orchestrator only regenerates the new or modified chunks and reuses everything else.

## Sample numbers

`Local_Hardware_Performance.md` notes roughly **0.03 kWh** to produce 100 tokens on a small CPU worker. If we can reuse 70 % of a 1000‑token document, only 300 tokens need new computation. That trims energy use from **0.3 kWh** down to **0.09 kWh**.

GPU workers draw more power, around **0.08 kWh** per 100 tokens in heavy mode. Reuse reduces this cost proportionally.

## Takeaway

Reusing chunks instead of recomputing them slashes inference time and keeps power draw low. The more often teams iterate on existing drafts, the greater the energy savings.
