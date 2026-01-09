---
title: "📘 Purpose"
updated: 2026-01-09
---

# 📘 Purpose

These principles translate the Fluxibri engineering philosophy---**Keep
It Simple, Ship (KISS)** and **Don't Repeat Yourself (DRY)**---into
documentation practice. Use them when adding, updating, or archiving
docs so we keep a single, accurate source of truth.

# 🧱 Core Principles

# # 1. Single Canonical Source

-   Each topic gets **one primary document**. Additional files should
    link back here instead of restating content.
-   For forks (architecture vs. operations vs. troubleshooting), point
    to the canonical doc and scope the fork to its audience.
-   Use short stubs with a prominent link when you must keep legacy
    filenames for tooling.

# # 2. Purpose-Driven Structure (Diátaxis-aligned)

-   Classify every document as **Guide** (how-to), **Reference**,
    **Explanation**, or **Tutorial/Checklist**.
-   Group documents in directory README files by purpose to make
    navigation obvious.
-   Avoid mixing styles in one document---split if necessary and
    cross-link.

# # 3. Minimal Surface Area

-   Prefer **indexes and tables** to long narrative duplicates.
-   Use bulleted callouts summarizing the canonical doc instead of
    copying sections.
-   When a concept evolves, update the primary doc and replace secondary
    mentions with a one-line summary + link.

# # 4. Consistent Metadata

-   All Markdown files must include front matter with `title`,
    `summary`, and `updated`.
-   Refresh the `updated` field when content (not typos) changes.
-   Summaries should fit in a search result (≤140 characters) and
    describe audience/takeaway.

# # 5. Archive Aggressively, Link Clearly

-   Move obsolete sprint notes, session logs, and experiment write-ups
    to `docs/general/archive/…`.
-   Add an index README per archive folder listing contents and dates.
-   Leave a short pointer or section in active docs explaining where the
    canonical history lives.

# 🛠 Workflow Checklist (Apply Before Committing)

1.  **Identify the doc type** (Guide / Reference / Explanation /
    Checklist).
2.  **Check for an existing canonical doc**---update instead of creating
    a new file.
3.  **Trim duplication**---replace repeated sections with a summary +
    link.
4.  **Verify metadata**---front matter present, `updated` refreshed,
    summary concise.
5.  **Cross-link** from indexes (e.g., `INDEX.md`, folder READMEs) and
    add the doc to the relevant table of contents.
6.  **Archive** superseded files instead of deleting, ensuring archive
    README tracks the move.

# 📂 Immediate Action Items

-   Apply these rules to the archival sprint (`NEXT_STEP.md`) when
    relocating phase docs.
-   Update `INDEX.md` and directory READMEs to highlight canonical
    documents per topic.
-   Convert root text or log files (`*.txt`) into Markdown with front
    matter before archiving.
-   Review `docs/2_how-to/guides/` for near-duplicate files;
    consolidate during subsequent passes.

# 🔗 Related Resources

-   [`Documentation_Structure.md`](Documentation_Structure.md) -- Folder
    layout and navigation tooling.
-   [`Documentation_Map.md`](Documentation_Map.md) -- Visual overview of
    current document clusters.
-   [`Documentation_Consolidation_Summary.md`](Documentation_Consolidation_Summary.md)
    -- Prior cleanup outcomes and lessons learned.
