---
title: "API Plan — Escalation Metadata"
summary: "Expose planner/critic escalation reason and target node to UI clients via gRPC and REST without breaking existing callers."
updated: 2025-09-29
---

## Goals
- Surface a clear escalation signal to UI clients: why the request escalated (e.g., low coverage, guardrail), and where it was routed (target node/tier).
- Keep the change backward‑compatible and small (KISS): optional fields only; existing clients continue to work.
- DRY: reuse existing status data where possible; keep proto/REST shapes consistent.

## Proposed gRPC Shape (backward‑compatible)

Proto additions (planned):

```proto
message EscalationMeta {
  // reason is a short machine‑readable code; UI can map to human text
  string reason = 1;          // e.g. "coverage_low", "guardrail_violation", "critic_feedback"
  string target_node = 2;     // selected worker name (e.g. "worker_big")
  string target_tier = 3;     // optional: "big", "small" (derived from NodeRegistry)
  string policy = 4;          // optional: "planner", "guardrails", "critic"
  float  coverage = 5;        // optional: planner coverage ratio [0..1]
  float  confidence = 6;      // optional: planner confidence ratio [0..1]
}

message QueryResponse {
  string answer_text = 1;
  repeated Document retrieved_docs = 2;
  string session_id = 3;
  EscalationMeta escalation = 4; // optional, omitted when no escalation occurred
}
```

Compatibility:
- Field `escalation` is optional; older clients ignore it transparently.
- No change to existing fields or wire semantics.

Population:
- When the planner sets `plan.Escalate == true` the orchestrator fills `escalation.reason` using the plan’s stop reason (e.g., "coverage_low", "guardrail_violation").
- `target_node`/`target_tier` mirror the actual routed worker after escalation (warm big when available).
- `coverage` and `confidence` are copied from the planner draft for UI telemetry.

## REST Shape (OpenAI‑compatible server)

- Add a response header `X-Fluxibri-Escalation: reason=coverage_low;target=worker_big;tier=big` for light‑touch integrations.
- For JSON responses that carry a Fluxibri body (Ask endpoint), embed:

```json
{
  "answer_text": "…",
  "retrieved_docs": [ … ],
  "session_id": "…",
  "escalation": {
    "reason": "coverage_low",
    "target_node": "worker_big",
    "target_tier": "big",
    "policy": "planner",
    "coverage": 0.21,
    "confidence": 0.34
  }
}
```

## UI Usage
- Display a subtle banner or line in the HUD/UX when `escalation` is present: “Escalated to big (coverage low)”.
- Record the fields in client analytics to correlate user‑perceived quality with planner metrics.

## Rollout Plan
1) Proto update + server population (orchestrator Ask path). Keep gated behind `EXPOSE_ESCALATION_META=1` initially.
2) REST header and JSON embedding in `api_server` for the Ask endpoint.
3) CLI/TUI: show escalation short line (already present for HUD via status events); add optional verbose JSON dump `--debug-meta`.
4) Docs update and examples; add one integration test that asserts presence/absence of `escalation` when gated on/off.

## Open Questions
- Should we include an `escalated_at` timestamp? (Header already conveys timing implicitly.)
- Do we also surface energy‑mode at escalation time (eco/balanced/performance)?

Takeaway: a single optional `escalation` block + REST header gives UIs a clean signal with minimal surface area and no breaking changes.

