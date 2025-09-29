---
title: "Planner Iteration Log"
summary: "Track the orchestrator planner rollout, metrics, and follow-on steps."
updated: 2025-09-29
---

## Iteration 1 — Keyword Planner with Preview Metrics (2025-09-29)
- Turned the existing keyword preprocessor into a proper planner component that now reports per-request telemetry (`planner_steps_total`, `planner_hints_total`, `planner_duration_seconds`, `planner_preview_docs`, `planner_coverage_ratio`, `planner_confidence_ratio`, `planner_escalations_total`, `planner_errors_total`).
- Added a retriever preview pass (default `PLANNER_PREVIEW_TOPK=3`) to seed retrieval hints with real documents; hints are deduplicated and capped (`plannerPreviewLimit=6`) so prompts stay compact (addresses “lost in the middle” issues from [Lost in the Middle][focus-mode]).
- Introduced coverage/confidence scoring with configurable stop/escalation thresholds so the planner can halt early or request stronger backends when evidence is thin.
- Hooked the guardrail policy (allow/deny lists + optional evaluation hooks) into preview selection; violations raise `guardrail_violations_total`, append critic notes, and mark the plan for escalation.
- Planner drafts now flow through `assemblePrompt`, feeding Focus Mode, reranker, and the self-verifier without extra orchestration code changes, while the critic can trigger exactly one guarded retry (recorded via `planner_critic_revisions_total`).
- Logged planner traces at `DEBUG` to unblock rapid tuning while we gather baselines for the agent harness (ties back to `AGNT-01`).

### Observations
- On local quickstart queries (`science` persona), preview hints reduced empty retrieval loops and stayed under the five-second latency target; histogram buckets give us early anomaly detection and highlight low-coverage prompts.
- Guardrail counters fire as expected when deny-listed domains appear; plans mark `escalate: true` and bubble critic notes for the executor/monitoring UIs.
- Critics now perform a single retry; subsequent verification attempts short-circuit, avoiding the previous requeue loop.

## Iteration 2 – Planned Scope
1. **Confidence Calibration & Dashboarding** (`AGNT-08` follow-up)
   - Tune thresholds using evaluation harness data; expose coverage/confidence overlays in Grafana and surface guidance to the prompt tuner.
2. **Self-RAG Loop Enhancements** (`AGNT-09` follow-up)
   - Add evidence attribution + critic reason logging, bubble escalation events to the CLI/TUI, and auto-append “needs-more-evidence” statuses when retries fail.
3. **Quality Tier Awareness** (`WEB-04` alignment)
   - Let planner request `web.research` or higher-cost rerankers only when hints stay under the coverage threshold; record the chosen tier for energy accounting.
4. **Guardrail Evaluation Hooks**
   - Pipe guardrail hits into the WASP/WebArena runs so risky domains/scripts automatically generate regression cases.

## Exit Criteria for Iteration 2
- Planner exposes `confidence` / `coverage` fields in the plan block appended to prompts.
- Telemetry dashboards show planner confidence vs. critic outcomes for at least 50 evaluation runs (WebArena seed tasks).
- All planner-triggered re-runs log a single revision with clear escalation when evidence stays thin.

Takeaway: Iteration 1 gives us measurable planner behaviour; Iteration 2 focuses on making those metrics actionable in the full Plan→Execute→Critic loop while keeping web-search/SLM guardrails aligned with research-backed best practices.

[focus-mode]: https://cs.stanford.edu/~nfliu/papers/lost-in-the-middle.arxiv2023.pdf?utm_source=chatgpt.com
[react]: https://arxiv.org/abs/2210.03629?utm_source=chatgpt.com
