---
title: "Agent Evaluation Harness Plan"
summary: "Outline the WebArena-based evaluation harness for planner→critic agent flows."
updated: 2025-09-29
---

## Purpose

Fluxibri needs a reproducible evaluation harness to measure orchestrated agent behaviour across planning, retrieval, execution, and verification. This plan scopes the initial deliverable described in backlog item `AGNT-01` and aligns it with the PRD’s accuracy and energy KPIs.

## Scope & Deliverables

- **Local WebArena / VisualWebArena mirror** with seeded content and deterministic resets so evaluations stay offline and reproducible.
- **Scenario runner** that replays scripted tasks via the orchestrator’s Planner→Executor→Critic loop and collects metrics per run.
- **Metric emitters** writing JSONL rows under `metrics/agents/` capturing:
  - task id, scenario family, success flag
  - steps taken, tool invocations, retries
  - p95 / per-run latency, Joules per token
  - citation coverage and hallucination rate from the critic
- **Baseline dashboard** summarising the first full run before the critic loop is enabled, stored as `metrics/agents/baseline_YYYYMMDD.json`.

## Milestones

1. **Environment setup**: package the WebArena datasets and Docker images; add a `make agents-eval-env` target that seeds data locally.
2. **Runner skeleton**: CLI command `fluxibri eval agents --plan webarena` orchestrates a batch of scripted tasks and writes raw traces.
3. **Metric pipeline**: convert raw traces to the JSONL schema, compute aggregates (success rate, average steps, p95 latency, hallucination rate, citation coverage).
4. **Baseline publication**: commit the first baseline results and document acceptance thresholds in the PRD appendix.

## Open Questions

- How many scenarios per domain (shopping, docs, forms) give statistically useful signals without inflating runtime?
- Should failure categorisation mirror WASP severities to keep security and reliability aligned?
- Which energy probes (NVML vs. RAPL) are available across CI agents to ensure Joules/token metrics remain comparable?

## Immediate Next Steps

1. Inventory existing WebArena assets under `third_party` and confirm licensing for redistribution.
2. Draft the JSONL schema and minimal runner interface so orchestrator engineers can emit traces incrementally.
3. Prepare a short README for `metrics/agents/` to document file formats and retention expectations.

Takeaway: shipping the harness lets us prove that the critic loop and guardrails improve quality without hiding latency or hallucination regressions.
