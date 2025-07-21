---
title: Prompt Chain Analysis
summary: Quick reference to the Planner→Draft→Critic→Refiner→Audit workflow.
updated: 2027-07-21
---

*A hummingbird loops through each tier with precision.*

## Tier Overview

Fluxibri uses a five-tier prompt sequence to refine answers:

1. **Planner** — outline the task, key constraints and links.
2. **Draft Author** — produce the first pass with creative leeway.
3. **Critic** — highlight gaps or mistakes.
4. **Refiner** — integrate feedback, polish the result.
5. **Audit** — final checks and metrics for the Four-Keys dashboard.

This approach derives from the [Multi-Tier Prompt Framework](Multi_Tier_Prompt_Framework.md) and enforces Gricean clarity across all outputs.

### Execution Parameters

Typical runs set `temperature: 0.25`, `top_p: 0.9` and apply Hansel length control.
Retrieval is allowed where background context improves accuracy.

### Takeaway

A structured loop keeps our code and docs consistent while trimming defects by roughly thirteen percent.
