---
title: "DRY Guidelines (Don't Repeat Yourself)"
summary: "Concrete rules, checks and examples to avoid duplication in code and documentation"
updated: 2026-01-22
---

Purpose

- Make DRY a verifiable, low-friction developer habit: prefer a single source of truth, extract templates/helpers, and avoid duplicated docs or configs.

When to apply

- Config values (registry URLs, ports, credentials): centralize in `deploy/k3s/config-global.yaml` or `.env`.
- Kubernetes manifests: use Kustomize bases + overlays (do not copy/paste manifests between overlays).
- Common code & tests: extract helpers/packages under `pkg/` and share (avoid per-service copies).
- Documentation: keep a single canonical doc; reference it from other pages rather than duplicating text.

Concrete rules (short)

1. Single Source of Truth (SST): every value (registry, ports, tiers) must have exactly one canonical location. If you add a duplicate, update the SST and reference it instead.
2. No hardcoded environment specifics in checked-in manifests (IPs, localhost:5000 in non-dev overlays): use kustomize `images:` or `config-global.yaml`.
3. Documentation DRY: if you copy a how‑to into another doc, replace the copy with a short pointer + example snippet (≤5 lines).
4. Tests: prefer table-driven tests and shared test utilities in `testhelpers/` or `pkg/testutils`.

Agent & CI enforcement

- Pre-commit: run `make precommit` (hooks flag common duplication patterns).
- PR checks: `check-no-hardcoded-registries.yml` and `check-doc-duplicates` (future) will flag common DRY violations.
- Reviewer checklist: require `SST` changes (if any) and a small note in the PR describing where duplication was removed.

How to fix common DRY violations

- Duplicate k8s fields across overlays → extract to `deploy/k3s/base/` and reference via `kustomization.yaml`.
- Two docs with same instructions → pick canonical doc, add a cross-link, and keep a 3–5 line example in the secondary doc.
- Repeated shell snippets in scripts → factor into `scripts/lib/*.sh` and source them.

Quick commands

- Find likely duplicates (simple):
  - git grep -n "localhost:5000" | sed -n '1,80p'
  - git grep -n "COPY .*templates" | less
- Replace repeated k8s values with kustomize images:
  - sed -n '1,200p' deploy/k3s/config-global.yaml

Acceptance criteria (for PRs that remove duplication)

- Tests still pass (unit + quick smoke)
- `make kustomize-lint` and `make check-no-localhost-registries` pass
- CHANGELOG or PR description documents the removed duplication and the new SST location

Examples

- GOOD: one `deploy/k3s/config-global.yaml` entry for `registry.url` and all overlays reference it.
- BAD: three overlays hardcode `registry: localhost:5000` (causes worker ImagePullBackOff on multi-node clusters).
