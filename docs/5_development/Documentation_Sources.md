---
title: "Canonical Documentation Sources"
summary: "Single source of truth for operational and status docs; archiving policy for ad-hoc markdown and scripts."
updated: 2026-01-05
---

## Canonical sources (use these first)
- AGENTS.md — cluster architecture, workflows, agent rules, baseline ops/perf state.
- CHANGELOG.md — shipped changes.
- docs/index.md — navigation root for Diátaxis docs.
- docs/5_development/* — active developer guides (e.g., Vault/ESO, build, IaC).

## Rules
- Do not create new status markdown files outside these canonicals. Extend the canonical doc that matches the topic instead.
- For temporary runbooks or status dumps, move them to docs/7_archive/ with a date suffix once the work completes (e.g., docs/7_archive/status/README_STATUS_2026-01-07.md).
- Keep status pointers minimal: use README_STATUS.md only as a redirect to AGENTS.md + docs/index.md; archive any detailed snapshot.
- Prefer a single living doc per topic (e.g., monitoring, secrets, build). Fold duplicates back into the canonical.
- Shell scripts: keep only supported IaC/ops scripts in scripts/ or deploy/k3s/. Remove or archive one-off helpers once replaced.

## Archiving procedure
- Move obsolete markdown to docs/7_archive/<name>_YYYY-MM-DD.md.
- Note the replacement canonical doc inside the archived file’s header.
- Delete superseded one-off scripts after confirming replacements are documented.

## Open items (to triage)
- If new ad-hoc status docs appear, archive with a date suffix and fold essentials into AGENTS and the relevant how-to/reference doc.
- Verify monitoring/grafana notes live under docs/2_how-to/ or docs/3_reference/ and archive older copies.

## Historical archives
- Status snapshots: docs/7_archive/status/* (keep for history; living content already merged into AGENTS and guides).
