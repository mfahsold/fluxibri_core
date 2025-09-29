---
title: "Phase A — Citations, Escalation, Focus Defaults"
summary: "Plan and minimal integration for citations, planner-driven escalation, and precision defaults."
updated: 2025-09-29
---

## Goals
- Enforce visible citations with stable formatting in Ask responses.
- Honor planner escalation for difficult prompts by routing to big/GPU tier.
- Recommend precision defaults (Focus Mode + reranker) using simple toggles.

## Current State
- Planner emits `coverage`, `confidence`, `escalate`, and `critic` notes; one critic retry is supported.
- Ask path appends a simple `Sources:` list from doc IDs; verification runs once post‑answer.
- Guardrails track allow/deny hits with Prometheus counters.

## Scope (Iteration 1)
- Citations: keep the simple `Sources: [id,…]` block; plan richer `title/url/date` formatting as a follow‑up.
- Escalation: when `plan.escalate == true`, route the job to `worker_big` (no other scheduler changes).
- Precision toggles: document recommended defaults `FOCUS_MODE_SENTENCES=1` and `RERANK_ENABLE=1`.

## Acceptance
- Ask responses always include a `Sources:` line when documents were used.
- Planner escalation reliably routes to `worker_big` and surfaces `planner_escalations_total`.
- Docs updated: API reference (env, behavior), toggles guide (recommended defaults), iteration log.

## Follow‑ups (Phase A+)
- Rich citations (title/url/date), evidence attribution per sentence.
- Escalation v2: prefer warm big nodes; tag user‑visible escalation reason.
- Toggle presets per profile (cheap/balanced/max) and CLI helpers.

