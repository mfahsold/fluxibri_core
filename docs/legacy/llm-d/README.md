---
title: "Legacy llm-d Documentation Index"
summary: Catalog of archived llm-d design and testing docs that remain for reference while KubeAI + Petals power the active stack.
updated: 2025-11-11
---

Fluxibri now ships with the **KubeAI gateway** (production) and the
**Petals swarm** (experimental). All llm-d materials are retained only to
explain historical decisions or unblock archaeology work. Use this index
to find those files quickly and fall back to the new guides when you need
current behavior.

| Legacy doc | Scope | Replacement / Active doc |
| ---------- | ----- | ------------------------ |
| `docs/3_reference/llm-d_compatibility.md` | Contract rules for mirroring upstream llm-d types, errors, and workers | `docs/technical/guides/HTTP_BACKEND_ORCHESTRATION_STRATEGY.md` + `docs/how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md` |
| `docs/technical/architecture/ORCHESTRATOR_LLMD_INTEGRATION_DESIGN.md` | Dual-mode orchestrator plan (HTTP vs llm-d gateway) | `docs/technical/guides/HTTP_BACKEND_ORCHESTRATION_STRATEGY.md` |
| `docs/testing/LLM_D_ORCHESTRATION_TEST_GUIDE.md` | Manual test matrix for the llm-d gateway | `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md#43-verify-kubeai-distributed-orchestration` |
| `docs/technical/guides/LLM_D_Integration_Guide.md` | Steps to embed llm-d gateway into services | `docs/how-to/deploy/KubeAI_Quick_Reference.md` |
| `docs/technical/guides/LLM_D_ENDPOINT_GUIDE.md` | Endpoint wiring + env vars for llm-d tiers | `docs/technical/guides/HTTP_BACKEND_ORCHESTRATION_STRATEGY.md` + `docs/technical/guides/Model_Name_Mapping.md` |
| `docs/how-to/deploy/Multinode_Deployment_Strategy.md` | Phase plan for bringing up llm-d + GPU workers | `docs/how-to/deploy/K3s_Worker_Node_Setup.md` + `docs/how-to/deploy/KubeAI_CPU_Worker_Setup.md` |

> **How to use this index:** When you encounter an llm-d reference,
> confirm whether it is already flagged with a legacy notice. If not,
> add one referencing this page and point readers to the matching KubeAI
> doc from the rightmost column.

**Contribution reminders**

1. Do **not** copy instructions from these files into new guides.
2. Keep hyperlinks alive—if you move a file, update this table.
3. Mention `AGENTS.md` in PR descriptions and note when a change only
   touches legacy material.

For active workflows see the docs listed in the replacement column or
run `rg -n "KubeAI" docs/how-to` to find the latest guides.
