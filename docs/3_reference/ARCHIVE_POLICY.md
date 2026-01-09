---
title: "Archive Policy"
summary: "Policy for archiving deprecated or superseded documentation"
updated: 2026-01-09
---

# Archive Policy

This file describes the canonical policy for archiving documentation so that the active docs remain DRY and easy to maintain.

## When to archive
- The document is superseded by a canonical reference in `docs/` (e.g., detailed guides moved to `3_reference` or `2_how-to`).
- The document documents a historical state (dated cluster/phase snapshot).
- The document is out-of-date and not worth updating (low value, high cost to maintain).

## Archive rules
1. Move the file into `docs/7_archive/` with a clear suffix: `NAME_archived_YYYY_MM_DD.md`.
2. Add a one-line redirect or pointer at the original path to the canonical doc or to the archive entry (see examples below).
3. Do NOT attempt to keep every archived file link-correct; archived content is a historical snapshot and may contain broken links. Mark this explicitly in the front matter.

## Examples
- Archiving `CLUSTER_STATUS_2026_01_05.md`:
  - Move to `docs/7_archive/CLUSTER_STATUS_2026_01_05_archived_2026_01_09.md`
  - Create a stub at the original location with a short note and link to the archive.

## Maintenance
- Once per quarter: review `docs/7_archive/` and prune anything older than 2 years unless a legal/traceability requirement exists.
- Archive operations must be recorded in `CHANGELOG.md` and referenced in `DOCUMENTATION_CONSOLIDATION_PLAN.md`.

## Rationale
- Keeps active docs small, focused, and DRY ✅
- Preserves historical artifacts for audits or rollbacks ✅
- Allows maintainers to accept broken archive links without harming active documentation UX ✅

## Calling out expectations
- **Archived files may contain broken links.** This is acceptable; archived material is a historical snapshot.
- **Active docs must not contain links to archived files** unless the link is explicitly meant to show historical context.

---

If you'd like, I can now:  
- Move a selected set of obsolete files into `docs/7_archive/` (I recommend starting with the top referenced missing files), or  
- Generate a short PR summary listing candidate files for archival and the proposed canonical destination for each.
