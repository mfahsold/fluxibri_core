---
title: "Project Definition of Done"
summary: "Evidence, safety, documentation, and rollback gates for every Fluxibri runtime profile"
updated: 2026-08-30
---

# Project Definition of Done

A change is done only for the runtime profiles it actually verifies. A green Compose check does not prove native Pi or K3s behavior; a design or command surface does not prove an installation.

## Universal gates

- Intended behavior and at least one relevant failure path have automated tests.
- The observed failing test preceded behavior implementation.
- Component build, static checks, and targeted tests pass.
- No credentials, generated host state, machine paths, or copied dynamic topology enter Git.
- Configuration ownership, permissions, network boundary, and failure diagnostics are explicit.
- Operational changes include status/health evidence and a bounded rollback.
- Documentation distinguishes implemented, verified, pending, experimental, and historical states.
- Changelog and GitHub issue state match the delivered scope.
- The final diff contains no unrelated changes or stale parallel path.

## Runtime gates

### Native workstation

- Asset and operator fixture tests pass.
- The router is loopback-only, offline, single-model, and bound to the pinned artifact.
- Cold start, model/context identity, inference, tool calls, memory/swap limits, and service hardening pass.
- `pi-local` trust is documented; `pi-safe` remains closed without exact external receipt and escape-test evidence.
- Install, enable, start, retirement, and rollback semantics are independently verified.

Until all runtime gates exist, report the feature as partial.

### Compose applications

- `docker compose ... config --quiet` passes for every changed profile.
- Base, `ui`, and `cognee` capabilities are not conflated.
- Enabled service health, data persistence, and non-destructive rollback are verified.

### K3s cluster

- Current kube-context and dynamic state were inspected.
- `make -C deploy/k3s validate` and `make -C deploy/k3s diff` pass or are compared to a sealed baseline with no new fingerprint.
- Placement, security, storage, rollout, health, and rollback are verified for affected resources.
- Dynamic node/IP/endpoint/status facts remain in `CLUSTER_STATE.md`.

## Documentation-only changes

- Claims were checked against configuration, code, and current status sources.
- Repository-relative links and command scopes were checked.
- Static documentation contract and `git diff --check` pass.
- Strict MkDocs introduces no new navigation, link, or warning class.
- Canonical ownership is clearer and no active duplicate was added.

## Required evidence by persona

| Persona | Evidence |
|---|---|
| End user | short path, expected outcome, common failure action |
| Developer | reproducible command, contract/config owner, targeted test |
| Operator | preflight/status, mutation boundary, post-check, rollback |
| Stakeholder | delivered outcome, explicit non-goals/pending work, measurable acceptance |

## Merge checklist

- [ ] Relevant tests and rendered-config checks pass.
- [ ] New warnings are classified and owned.
- [ ] Runtime status claims match fresh evidence.
- [ ] Canonical documentation and changelog are updated.
- [ ] Rollback is tested or explicitly bounded.
- [ ] Review findings are resolved and re-reviewed.
- [ ] Git status and staged file list match the intended scope.

An unresolved blocker needs an owner and issue. It must not be hidden behind a “done” label.
