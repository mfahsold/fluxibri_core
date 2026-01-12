---
title: "Documentation Refactor Status"
summary: "Progress slate for onboarding/quickstart consolidation and doc de-duplication"
updated: 2026-01-12
---

# Documentation Refactor Progress (Onboarding & Quickstarts)

Goal: streamline developer onboarding docs, remove loops & duplication, and make a single fast path for new devs.

Status (2026-01-12):

- [x] Identify duplicate onboarding / quickstart docs (README, Developer_Onboarding, Complete_Setup_Guide, DX_Quick_Reference)
- [x] Create canonical developer Quickstart: `docs/2_how-to/dev/Developer_Quickstart.md`
- [x] Add Quickstart pointer at top of `Developer_Onboarding.md`
- [x] Add `scripts/registry-healthcheck.sh` and `scripts/ci/smoke-distributed-build.sh` and integrate into docs
- [x] Add `scripts/verify-multiarch.sh` and CI imagetools smoke check

Planned next steps:

1. Archive legacy onboarding content (create redirect notes under `docs/7_archive/`) — in progress
2. Update DX Quick Reference to remove duplicated quick commands and point to Quickstart — todo
3. Add a short "Developer Onboarding Checklist" (one page with one-liners) and wire it into README — todo
4. Run a documentation pass to remove circular links and ensure single source of truth for each topic — todo

Archived / Redirected Files (created):
- `docs/1_tutorials/Complete_Setup_Guide.md` — redirect to `Developer_Onboarding.md` (existing)

Notes: Please open issues for any remaining confusing or duplicated pages so we can triage priority.
