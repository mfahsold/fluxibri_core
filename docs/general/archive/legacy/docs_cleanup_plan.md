# Docs Cleanup Plan

This plan outlines the steps to further clean up and organize the `/docs` directory.

## Phase 1: Reorganize `docs` root

The root of the `/docs` directory contains many markdown files that should be categorized into the Diátaxis framework.

- [ ] Move `docs/API_REFERENCE.md` to `docs/3_reference/`
- [ ] Move `docs/ARCHITECTURE_CURRENT.md` to `docs/4_explanation/`
- [ ] Move `docs/USER_GUIDE.md` to `docs/1_tutorials/`
- [ ] Move test-related files (`TEST_RESULTS_*.md`, `TIMEOUT_AUDIT.md`, `VALIDATION_EXPECTED_BEHAVIOR.md`) to `docs/archive/test_results`
- [ ] Move `WARP_*.md` files to `docs/technical/warp_core/`
- [ ] Move other stray markdown files to appropriate subdirectories.

## Phase 2: Consolidate Archives

The `docs/general/archive` directory is very deep and contains many subfolders.

- [ ] Flatten the archive structure by moving content into a single `docs/archive/legacy` directory.

## Phase 3: Review other `docs` subdirectories

- [ ] Review `docs/technical`, `docs/testing`, `docs/how-to` for any stray files or opportunities for consolidation.

## Phase 4: Update `index.md`

- [ ] After all files are moved, update `docs/index.md` to reflect the new, cleaner structure and ensure all important documents are still easily accessible.
