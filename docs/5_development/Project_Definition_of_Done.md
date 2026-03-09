---
title: "Project Definition of Done"
summary: "Cross-functional Definition of Done for Fluxibri across code, operations, documentation, and user impact"
updated: 2026-03-09
---

# Project Definition of Done

This document defines when work in Fluxibri is considered truly done.
It is intentionally strict and role-aware so quality remains high while delivery stays predictable.

## Scope

Applies to:
- code changes (Go, Python, shell)
- deployment/runtime changes (Compose, K3s, LiteLLM, Open WebUI, Cognee)
- documentation changes
- incident fixes and operational mitigations

## Global Quality Gates (Must Pass)

A change is **Done** only if all relevant gates below pass:

1. **Build & Runtime Integrity**
   - Build/test commands for touched components succeed.
   - Services start cleanly in target environment (Compose and/or K3s).
   - No new critical startup errors in logs.

2. **Functional Correctness**
   - Intended behavior is verified with at least one realistic end-to-end scenario.
   - Edge/error path for the changed area is validated (happy path alone is insufficient).

3. **Code Quality**
   - Root-cause fix, no workaround-only patch unless explicitly documented.
   - No hardcoded IPs, credentials, or environment-specific constants.
   - Naming, structure, and patterns stay consistent with existing codebase.
   - Comments exist where intent is non-obvious (why, not what).

4. **Observability & Operability**
   - Relevant logs are understandable and actionable.
   - Health/readiness checks remain valid.
   - Operational runbook is updated when behavior or troubleshooting changes.
   - Known-benign warnings are explicitly documented with owner and rationale.
   - Cluster baseline remains reproducible through the canonical reconcile/preflight path when K3s behavior is changed.

5. **Documentation Quality**
   - Documentation reflects current behavior (not previous behavior).
   - Docs are understandable for target persona(s): beginner, developer, operator.
   - Examples are copy-pasteable and verified.

6. **Safety & Regression Control**
   - No unrelated files are modified without reason.
   - Risks/trade-offs are documented.
   - Rollback path is available for non-trivial runtime changes.

## Persona-Specific Done Criteria

## 1) Beginner / End User

Done means:
- User can follow the guide without internal architecture knowledge.
- Primary flow works with default values.
- Error messages include clear next action.

Required artifacts:
- one short “quick path” section
- one troubleshooting hint for common failure

## 2) Developer

Done means:
- Change is reproducible from repository state and documented commands.
- API/config references are explicit and accurate.
- Performance or behavior changes are quantified where relevant.

Required artifacts:
- technical verification commands
- code-level rationale for non-obvious decisions

## 3) Operator / SRE

Done means:
- Service lifecycle is stable (start, restart, health).
- Log signals are known (expected warnings vs actionable errors).
- Runtime config update process is explicit (including restart/reload requirements).
- Baseline drift is either eliminated or promoted to an explicit tracked migration item.

Required artifacts:
- post-deploy validation checklist
- rollback procedure or fallback mode
- reconcile/preflight impact note when cluster-side scheduling, labels, or control-plane behavior changes

## 4) Product / Stakeholder

Done means:
- User-visible impact is clear (what improved, what changed, what did not).
- Trade-offs (latency, memory, cost, power) are documented.
- Acceptance is tied to measurable outcomes.

Required artifacts:
- concise impact summary
- measurable success criteria

## Deliverable Types and Required Evidence

## A) Feature / Enhancement
- Acceptance criteria met
- Performance and quality impact measured
- User/docs updated

## B) Bug Fix / Incident Mitigation
- Root cause identified and documented
- Mitigation validated in runtime
- Permanent prevention step added (config, test, runbook, guardrail, or baseline/preflight hardening)

## C) Documentation-only change
- Technical accuracy validated against current runtime/config
- Persona readability pass completed
- Broken links/commands checked

## Standard Verification Checklist

Use this checklist before merge/release:

- [ ] Relevant tests/build checks pass.
- [ ] Services restart successfully in target runtime.
- [ ] Endpoint/health checks return expected status.
- [ ] Logs reviewed for new critical errors.
- [ ] Remaining warnings are classified (`actionable` vs `known-benign`) and documented.
- [ ] Docs updated for changed behavior.
- [ ] Persona readability verified (beginner/developer/operator as applicable).
- [ ] Rollback path documented (if runtime-impacting).
- [ ] For K3s-impacting work, `make -C deploy/k3s reconcile-config` or equivalent baseline check is green.
- [ ] Changelog updated under `Unreleased`.

## Minimal Commands (Compose Runtime)

```bash
# Recreate full local stack
docker compose -f deploy/compose/docker-compose.yml --profile ui --profile cognee up -d --force-recreate

# Verify service states
docker compose -f deploy/compose/docker-compose.yml --profile ui --profile cognee ps

# Verify key endpoints
for endpoint in \
  http://localhost:4000/health \
  http://localhost:8080/health \
  http://localhost:3000 \
  http://localhost:8090/api/ingest/status \
  http://localhost:8888; do
  curl -s -o /dev/null -w "%{http_code} $endpoint\n" "$endpoint"
done

# Fast log scan
for svc in $(docker compose -f deploy/compose/docker-compose.yml --profile ui --profile cognee config --services); do
  echo "===== $svc ====="
  docker compose -f deploy/compose/docker-compose.yml --profile ui --profile cognee logs --since 10m --tail=120 "$svc" \
    | grep -Ei "error|warn|exception|traceback|failed|fatal|429|404" || true
done
```

## Ownership and Escalation

If any gate cannot be satisfied:
- document blocker and impact explicitly
- define temporary acceptance with expiration date
- create follow-up task with owner

A change without clear owner for unresolved risk is **not Done**.

## Known-Benign Warning Policy

Warnings are acceptable only if all conditions are met:
- The warning is non-blocking for core user paths.
- Root cause is understood and documented.
- Mitigation options are known (even if deferred).
- Owner + review date are recorded.

If any of the above is missing, the warning is treated as actionable and blocks Done.
