---
title: "Phase 2 Cleanup Execution Checklist"
summary: Archived checklist outlining the Phase 2 cleanup execution steps.
updated: 2025-10-28
---

> Archived on 2025-10-28. Checklist retained for historical reference.

# ✅ PHASE 2 CLEANUP EXECUTION CHECKLIST

**Status**: Ready to Execute **Estimated Duration**: 35-45 minutes
**Risk Level**: 🟢 LOW **Complexity**: 🟢 LOW (file moves only, no code
changes)

------------------------------------------------------------------------

# # 🎯 PHASE 2A: CONSOLIDATE V2.0 DOCS (8 files)

# ## Pre-flight

-   [ ] Current working directory: `/home/codeai/fluxibri_core`
-   [ ] Branch: `main` (verify with `git status`)
-   [ ] No uncommitted changes (verify with `git status`)

# ## Execution

-   [ ] `mkdir -p docs/v2.0`
-   [ ] `git mv V2_START_HERE.md docs/v2.0/index.md`
-   [ ] `git mv V2_QUICK_REFERENCE.md docs/v2.0/quick-ref.md`
-   [ ] `git mv V2_WEEK1_ACTION_PLAN.md docs/v2.0/week1-plan.md`
-   [ ] `git mv V2_STATUS_DASHBOARD.md docs/v2.0/status.md`
-   [ ]
    `git mv ARCHITECTURE_V2_MIGRATION_STRATEGY.md docs/v2.0/architecture.md`
-   [ ] `git mv ALIGNMENT_REVIEW_OCT25.md docs/v2.0/alignment.md`
-   [ ] `git mv PHASE1_PROGRESS.md docs/v2.0/progress.md`

# ## Create New Index

-   [ ] Create `docs/v2.0/README.md` with:
    - Navigation to all docs
    - Quick start section
    - "What is v2.0?" summary
    - Recommended reading order
    - Links to all consolidat docs

# ## Verification

-   [ ] All files moved: `ls docs/v2.0/` shows 8+ files
-   [ ] Verify git status: `git status | grep 'renamed:'`
-   [ ] Check links in README: All references valid

# ## Commit

-   [ ] `git add docs/v2.0/`
-   [ ] `git commit -m "docs: consolidate v2.0 into unified index"`

------------------------------------------------------------------------

# # 🎯 PHASE 2B: ARCHIVE IMPLEMENTATION CHECKLISTS (5 files)

# ## Pre-flight

-   [ ] Git status clean (last commit successful)
-   [ ] No uncommitted changes

# ## Execution

-   [ ] `mkdir -p docs/checklists`
-   [ ] `git mv CLI_IMPLEMENTATION_CHECKLIST.md docs/checklists/cli.md`
-   [ ]
    `git mv CLI_INTEGRATION_GUIDE.md docs/checklists/cli-integration.md`
-   [ ]
    `git mv CASCADE_TESTING_EXECUTION_READY.md docs/checklists/testing.md`
-   [ ] `git mv TESTING_QUICK_START.md docs/checklists/testing-quick.md`
-   [ ] `git mv TESTING_STATUS.md docs/checklists/testing-status.md`

# ## Create Index

-   [ ] Create `docs/checklists/README.md` with:
    - "Which checklist should I use?"
    - Table of all checklists
    - Description of each
    - Link to v2.0 week1-plan for primary guide

# ## Verification

-   [ ] All files moved: `ls docs/checklists/` shows 6 files

# ## Commit

-   [ ] `git add docs/checklists/`
-   [ ] `git commit -m "docs: archive implementation checklists"`

------------------------------------------------------------------------

# # 🎯 PHASE 2C: ARCHIVE STRATEGIC DECISION DOCS (4 files)

# ## Pre-flight

-   [ ] Git status clean
-   [ ] No uncommitted changes

# ## Execution

-   [ ] `mkdir -p docs/archive/strategy`
-   [ ] `mkdir -p docs/archive/deployment`
-   [ ] `git mv EXECUTIVE_MEMO_V2_DECISION.md docs/archive/strategy/`
-   [ ] `git mv SESSION_SUMMARY.md docs/archive/strategy/`
-   [ ] `git mv MULTINODE_COMPLETION_STATUS.md docs/archive/deployment/`
-   [ ]
    `git mv MULTINODE_LOCAL_NETWORK_GUIDE.md docs/archive/deployment/`

# ## Verification

-   [ ] Files in docs/archive/strategy/: `ls docs/archive/strategy/`
-   [ ] Files in docs/archive/deployment/: `ls docs/archive/deployment/`

# ## Commit

-   [ ] `git add docs/archive/`
-   [ ] `git commit -m "docs: archive strategic and deployment guides"`

------------------------------------------------------------------------

# # 🎯 PHASE 2D: ARCHIVE MISC DOCS (2 files)

# ## Pre-flight

-   [ ] Git status clean
-   [ ] No uncommitted changes

# ## Execution

-   [ ] `mkdir -p docs/archive/internal`
-   [ ] `git mv TERMINAL_CLINE_READY.md docs/archive/internal/`
-   [ ] `git mv CLAUDE.md docs/archive/internal/`

# ## Verify NOT Moved (Keep in Root)

-   [ ] `ls -la INDEX.md` (should exist in root)
-   [ ] `ls -la PHASE1_TOMORROW_TASKS.md` (should exist in root)

# ## Commit

-   [ ] `git add docs/archive/internal/`
-   [ ] `git commit -m "docs: archive internal setup notes"`

------------------------------------------------------------------------

# # 🎯 PHASE 2E: REORGANIZE BUILD CONFIGS (3 files)

# ## Pre-flight

-   [ ] Git status clean
-   [ ] No uncommitted changes

# ## Analysis

-   [ ] `diff ko.yaml .ko.yaml` (verify they're different)
-   [ ] Confirm: ko.yaml is old format, .ko.yaml is new format

# ## Execution

-   [ ] `mkdir -p deploy/config`
-   [ ] `git mv docker-bake.hcl deploy/config/`
-   [ ] `git mv docker-compose.registry.yml deploy/config/`
-   [ ] `rm ko.yaml` (delete obsolete file, NOT git rm - we keep
    history)
-   [ ] `git add ko.yaml` (stage the deletion)

# ## Create README

-   [ ] Create `deploy/config/README.md` with:
    - What is docker-bake.hcl?
    - What is docker-compose.registry.yml?
    - How to use each
    - Testing instructions

# ## Verification (CRITICAL)

-   [ ] `go build ./cmd/orchestrator` (should succeed)
-   [ ] `go build ./cmd/api_server` (should succeed)
-   [ ] `docker-compose config > /dev/null` (should succeed)
-   [ ] Verify .ko.yaml still in root: `ls -la .ko.yaml`
-   [ ] Verify ko.yaml is gone:
    `ls -la ko.yaml 2>&1 | grep "cannot access"`

# ## Commit

-   [ ] `git add deploy/config/`
-   [ ]
    `git commit -m "chore: organize build configs and remove obsolete ko.yaml"`

------------------------------------------------------------------------

# # 🎯 PHASE 2F: FINAL VERIFICATION & DOCUMENTATION

# ## Run All Tests

-   [ ] `make test-quick` (all tests pass)
-   [ ] `go build ./cmd/orchestrator` (compiles)
-   [ ] `go build ./cmd/api_server` (compiles)
-   [ ] `docker-compose config` (valid config)

# ## Verify Structure

-   [ ] Root files reduced: `find . -maxdepth 1 -type f | wc -l` (should
    be \~50)
-   [ ] docs/v2.0/ has 9 files: `ls -1 docs/v2.0/ | wc -l`
-   [ ] docs/checklists/ has 6 files: `ls -1 docs/checklists/ | wc -l`
-   [ ] deploy/config/ has 3 files: `ls -1 deploy/config/ | wc -l`

# ## Update Documentation

-   [ ] Open `docs/CLEANUP_LOG.md`
-   [ ] Add new section: "\## Phase 2 Summary (Oct 25, 2025)"
-   [ ] Document all moves (20+ git mv operations)
-   [ ] Add before/after statistics
-   [ ] Add new structure diagram
-   [ ] Save file

# ## Final Commit

-   [ ] `git add docs/CLEANUP_LOG.md`

-   [ ]
    `git commit -m "chore: phase 2 cleanup - consolidate docs and configs"`

-   [ ] Detailed commit message:

        chore: phase 2 cleanup - consolidate docs and configs

        - Consolidate 8 v2.0 docs into docs/v2.0/ with unified index
        - Move 5 implementation checklists to docs/checklists/
        - Archive 4 strategic decision docs to docs/archive/
        - Archive 2 internal setup notes to docs/archive/internal/
        - Move build configs to deploy/config/
        - Delete obsolete ko.yaml (keep .ko.yaml v0.12+ format)

        Root directory: 88 → ~50 files (43% reduction overall)

        New Information Architecture:
        ├─ docs/v2.0/ - Central v2.0 documentation index
        ├─ docs/checklists/ - Implementation references
        ├─ docs/archive/ - Strategic decisions & deployment guides
        └─ deploy/config/ - Build system configuration

        All files preserved in git history; no data loss.
        Reference: docs/CLEANUP_LOG.md (updated with Phase 2)

# ## Final Verification

-   [ ] `git log --oneline | head -7` shows 6+ new commits
-   [ ] `git status` is clean (no uncommitted changes)
-   [ ] All tests still pass: `make test-quick`

------------------------------------------------------------------------

# # 📊 POST-CLEANUP VERIFICATION

# ## Structure Check

``` bash
# Should show consolidated structure
ls -la docs/v2.0/
ls -la docs/checklists/
ls -la deploy/config/

# Root should have <60 files
find . -maxdepth 1 -type f | wc -l
```

# ## Git History Check

``` bash
# Should show Phase 2 commits
git log --oneline | grep -E "consolidate|archive|organize" | head -6

# Should be able to access old files
git show HEAD~5:V2_START_HERE.md | head -20
```

# ## Build Verification

``` bash
# All should succeed
go build ./cmd/orchestrator
go build ./cmd/api_server
docker-compose config
```

------------------------------------------------------------------------

# # 🎯 SUCCESS CRITERIA

After completing all 6 phases:

# ## File Organization

-   ✅ Root directory: \~50 files (from 88)
-   ✅ docs/v2.0/: 9 files with central README
-   ✅ docs/checklists/: 6 files with index
-   ✅ deploy/config/: 3 files with README
-   ✅ ko.yaml deleted (obsolete)

# ## Functionality

-   ✅ All tests pass: `make test-quick`
-   ✅ Code builds: `go build ./cmd/...`
-   ✅ Docker works: `docker-compose config`
-   ✅ Git history preserved

# ## Documentation

-   ✅ docs/v2.0/README.md is single source of truth
-   ✅ docs/CLEANUP_LOG.md updated with Phase 2
-   ✅ All new README files created and complete
-   ✅ Git commits document all changes

# ## Developer Experience

-   ✅ New developer onboarding: "Go to docs/v2.0/README.md"
-   ✅ Clear information architecture
-   ✅ Easy navigation between all documents
-   ✅ Historical decisions preserved in docs/archive/

------------------------------------------------------------------------

# # ⏱️ TIME LOG

Fill in as you execute:

-   Phase 2A Start: \_\_\_\_\_ End: \_\_\_\_\_ Duration: \_\_\_\_\_ min
-   Phase 2B Start: \_\_\_\_\_ End: \_\_\_\_\_ Duration: \_\_\_\_\_ min
-   Phase 2C Start: \_\_\_\_\_ End: \_\_\_\_\_ Duration: \_\_\_\_\_ min
-   Phase 2D Start: \_\_\_\_\_ End: \_\_\_\_\_ Duration: \_\_\_\_\_ min
-   Phase 2E Start: \_\_\_\_\_ End: \_\_\_\_\_ Duration: \_\_\_\_\_ min
-   Phase 2F Start: \_\_\_\_\_ End: \_\_\_\_\_ Duration: \_\_\_\_\_ min

**Total Duration**: \_\_\_\_\_ minutes (target: 35-45 min)

------------------------------------------------------------------------

# # 🚀 NEXT PHASE

After Phase 2 Cleanup Complete:

**PHASE 1.4 - Configuration System Implementation** - Start: Monday (Oct
27) - Duration: 2-3 hours - Goal: Implement pkg/config/ for v2.0 -
Files: pkg/config/v2_defaults.go, cmd/orchestrator/main.go

------------------------------------------------------------------------

# # 📝 NOTES

-   All changes use `git mv` to preserve git history
-   No files are deleted, only ko.yaml (which was obsolete anyway)
-   All historical content accessible via `git log --follow`
-   Easy to revert any change: `git show HEAD~N:FILENAME.md`
