> Archived on 2025-10-28. Latest cleanup guidance lives in
> `NEXT_STEP.md`.

# 🔍 CLEANUP ITERATION ANALYSIS - Round 2

**Session Date**: October 25, 2025 (10:30 UTC) **Purpose**: Identify
further consolidation and archival opportunities **Status**: Analysis in
progress

------------------------------------------------------------------------

# # 📊 ROOT DIRECTORY STATUS AFTER PHASE 1 CLEANUP

# ## Current State (After cleanup commit d94bb64b)

    Total files in root: ~88 files
    Estimated size: ~500 KB

    Categories visible:
    ├─ Core documentation (README.md, CHANGELOG.md, AGENTS.md)
    ├─ v2.0 Planning (V2_*, ALIGNMENT_*, PHASE1_*)
    ├─ Implementation Checklists (CLI_*, EXECUTIVE_*)
    ├─ Testing & Readiness (TERMINAL_*, TESTING_*, SESSION_*)
    ├─ Config files (.yml, .yaml, .hcl)
    ├─ Project root files (go.mod, Makefile, LICENSE, NOTICE)
    └─ Legacy docs (CASCADE_*, MULTINODE_*, INDEX_*)

# ## Files NOT Yet Archived (30 visible files)

    V2_*.md
    ├─ V2_START_HERE.md                 (376 lines) - Main v2.0 landing doc
    ├─ V2_QUICK_REFERENCE.md            (362 lines) - Quick reference guide
    ├─ V2_STATUS_DASHBOARD.md           (300+ lines) - Status tracking
    └─ V2_WEEK1_ACTION_PLAN.md          (400+ lines) - Weekly planning

    PHASE1_*.md
    ├─ PHASE1_PROGRESS.md               (165 lines) - Current phase status
    └─ PHASE1_TOMORROW_TASKS.md         (60 lines) - Tomorrow's tasks

    Implementation Checklists
    ├─ CLI_IMPLEMENTATION_CHECKLIST.md  (250 lines) - CLI feature list
    ├─ CLI_INTEGRATION_GUIDE.md         (200 lines) - Integration guide
    ├─ ARCHITECTURE_V2_MIGRATION_STRATEGY.md (800+ lines) - Full architecture
    └─ EXECUTIVE_MEMO_V2_DECISION.md    (350 lines) - Business case

    Other Planning/Status
    ├─ ALIGNMENT_REVIEW_OCT25.md        (450 lines) - Alignment doc
    ├─ CASCADE_TESTING_EXECUTION_READY.md (200 lines) - Testing status
    ├─ INDEX.md                         (100 lines) - Index document
    ├─ MULTINODE_*.md                   (2 files, ~300 lines) - Multinode docs
    ├─ SESSION_SUMMARY.md               (120 lines) - Session summary
    ├─ TESTING_*.md                     (2 files, ~150 lines) - Testing docs
    ├─ TERMINAL_CLINE_READY.md          (100 lines) - Terminal config
    └─ others (CLAUDE.md, etc.)         (~50 lines)

    Config Files
    ├─ docker-compose.registry.yml      - Docker registry config
    ├─ docker-bake.hcl                  - Docker build config
    ├─ .ko.yaml / ko.yaml               - Ko build config
    ├─ .golangci.yml                    - Linter config
    ├─ mkdocs.yml                       - MkDocs config
    ├─ .pre-commit-config.yaml          - Pre-commit config
    └─ Dockerfile                       - Main Dockerfile

------------------------------------------------------------------------

# # 🎯 CONSOLIDATION OPPORTUNITIES (PHASE 2)

# ## Opportunity 1: V2 Documentation Duplication

**Risk Level**: 🟢 LOW **Impact**: 🔴 HIGH (1500+ lines can be
consolidated)

# ### Current State

-   **V2_START_HERE.md** (376 lines): Main landing, strategic overview
-   **V2_QUICK_REFERENCE.md** (362 lines): Quick lookups, checklists
-   **V2_WEEK1_ACTION_PLAN.md** (400+ lines): Hourly schedule, tasks
-   **V2_STATUS_DASHBOARD.md** (300+ lines): Status tracking
-   **ARCHITECTURE_V2_MIGRATION_STRATEGY.md** (800+ lines): Full details
-   **PHASE1_PROGRESS.md** (165 lines): Current progress

**Problem**: Multiple overlapping documents with redundant sections -
Each doc has its own "what is v2.0" section - Each doc has its own quick
reference tables - Status is scattered across multiple files - Reader
confusion: "which one do I read first?"

# ### Recommendation: Create Single "v2.0/README.md" Structure

**New Structure**:

    docs/v2.0/
    ├─ README.md                          (150-200 lines) - Central index
    │  ├─ "What is v2.0?" (1 paragraph)
    │  ├─ "Quick links to key sections"
    │  ├─ "Recommended reading order"
    │  ├─ "Status at a glance"
    │  └─ "Key facts table"
    │
    ├─ architecture.md                    (MOVED from root)
    │  └─ ARCHITECTURE_V2_MIGRATION_STRATEGY.md (800+ lines)
    │
    ├─ week1-plan.md                      (MOVED from root)
    │  └─ V2_WEEK1_ACTION_PLAN.md (400+ lines, cleaned up)
    │
    ├─ quick-reference.md                 (REWRITTEN, 100 lines max)
    │  └─ Consolidated quick lookup tables only
    │
    ├─ progress.md                        (MOVED from root)
    │  └─ PHASE1_PROGRESS.md + status tracking (current status only)
    │
    └─ alignment.md                       (MOVED from root)
       └─ ALIGNMENT_REVIEW_OCT25.md (cleanup version)

    Root Impact:
    - Remove: V2_START_HERE, V2_QUICK_REFERENCE, V2_WEEK1_ACTION_PLAN
    - Remove: V2_STATUS_DASHBOARD, ARCHITECTURE_V2_MIGRATION_STRATEGY
    - Remove: PHASE1_PROGRESS (keep only key info in v2.0/README.md)
    - Keep: PHASE1_TOMORROW_TASKS.md (daily tactical - different purpose)

**Consolidation Result**: 5-7 root files → docs/v2.0/ subdirectory
(1500+ lines organized, not removed)

------------------------------------------------------------------------

# ## Opportunity 2: Implementation/Integration Checklists Duplication

**Risk Level**: 🟢 LOW **Impact**: 🟡 MEDIUM (450+ lines of checklist
duplication)

# ### Current State

-   **CLI_IMPLEMENTATION_CHECKLIST.md**: Feature checklist
-   **CLI_INTEGRATION_GUIDE.md**: Integration guide
-   **CASCADE_TESTING_EXECUTION_READY.md**: Testing checklist
-   **TESTING_QUICK_START.md**: Quick test guide
-   **TESTING_STATUS.md**: Test status

**Problem**: - Multiple checklists with similar structure but different
focus - Testing docs are scattered - Not clear which one to follow for
current work

# ### Recommendation: Archive to docs/checklists/

    docs/checklists/
    ├─ README.md                         - Which checklist to use?
    ├─ cli-implementation.md              (MOVED)
    ├─ cli-integration.md                 (MOVED)
    ├─ testing-cascade.md                 (MOVED)
    └─ testing-quick-start.md             (MOVED)

    Root Impact:
    - Remove: CLI_*, TESTING_*, CASCADE_TESTING_*
    - All preserved in docs/checklists/ for reference
    - Users: Use docs/v2.0/week1-plan.md as primary guide

**Consolidation Result**: 5 root files → docs/checklists/ + reference
from v2.0/README.md

------------------------------------------------------------------------

# ## Opportunity 3: Executive/Strategic Memos

**Risk Level**: 🟢 LOW **Impact**: 🟡 MEDIUM (350+ lines)

# ### Current State

-   **EXECUTIVE_MEMO_V2_DECISION.md**: Business case
-   **SESSION_SUMMARY.md**: Session recap
-   **ALIGNMENT_REVIEW_OCT25.md**: Technical alignment

**Problem**: - Strategic docs scattered in root - Not part of developer
workflow - Good for archival/reference but cluttering root

# ### Recommendation: Archive to docs/decisions/ or docs/archive/strategy/

    docs/archive/strategy/
    ├─ executive-memo-v2-decision.md      (MOVED)
    ├─ session-summary.md                 (MOVED)
    └─ alignment-review.md                (MOVED)

    Root Impact:
    - Remove: 3 strategic docs
    - Reason: Keep dev docs in root; archive strategy to docs/

**Consolidation Result**: 3 root files → docs/archive/strategy/

------------------------------------------------------------------------

# ## Opportunity 4: Miscellaneous/Legacy Status Docs

**Risk Level**: 🟡 MEDIUM **Impact**: 🟡 MEDIUM (400+ lines)

# ### Current State

-   **INDEX.md**: Global index
-   \*\*MULTINODE\_\*.md\*\* (2 files): Multinode setup guides
-   **TERMINAL_CLINE_READY.md**: Terminal config notes
-   **CLAUDE.md**: Claude-specific notes
-   **PHASE1_TOMORROW_TASKS.md**: Tomorrow's tactical plan

**Problem**: - These are tactical/operational, not strategic - Some may
be obsolete after cleanup - Cluttering root without clear purpose

# ### Assessment by File:

  -----------------------------------------------------------------------------------------
  File                       Purpose             Decision                 Reason
  -------------------------- ------------------- ------------------------ -----------------
  INDEX.md                   Global doc index    Keep in root             Navigation file
                                                                          (like README)

  MULTINODE\_\*.md           Deployment guides   Archive to               Not current phase
                                                 docs/deployment/         focus

  TERMINAL_CLINE_READY.md    Setup notes         Archive to docs/archive/ Outdated after
                                                                          cleanup

  CLAUDE.md                  Claude-specific     Archive to               Internal
                             notes               docs/archive/internal/   reference only

  PHASE1_TOMORROW_TASKS.md   Tomorrow's plan     Keep in root             Tomorrow's
                                                                          tactical work
                                                                          (ephemeral)
  -----------------------------------------------------------------------------------------

**Consolidation Result**: 3-4 files archived, 2 files kept (INDEX,
PHASE1_TOMORROW_TASKS)

------------------------------------------------------------------------

# ## Opportunity 5: Config File Organization

**Risk Level**: 🟡 MEDIUM **Impact**: 🟢 LOW (cosmetic, but improves
clarity)

# ### Current State

    Root directory contains:
    ├─ docker-compose.registry.yml        - Docker registry config
    ├─ docker-bake.hcl                    - Docker build system
    ├─ .ko.yaml / ko.yaml                 - Ko build config (2 versions!)
    ├─ .golangci.yml                      - Linter config
    ├─ mkdocs.yml                         - MkDocs config
    ├─ .pre-commit-config.yaml            - Pre-commit hooks
    ├─ Dockerfile                         - Main container build
    └─ .dockerignore (implicit)           - Docker ignore rules

**Problem**: - Build configs scattered (.ko.yaml AND ko.yaml - which is
active?) - No clear organization of deployment vs build configs -
Doesn't affect compilation but increases cognitive load

# ### Recommendation: Create deploy/config/ subdirectory

    deploy/config/
    ├─ docker-bake.hcl                   (MOVED from root)
    ├─ docker-compose.registry.yml       (MOVED from root)
    └─ README.md                         (New: explain which config does what)

    Root cleanup:
    - Remove: docker-compose.registry.yml, docker-bake.hcl
    - Keep in root: .ko.yaml (with comment), .golangci.yml, mkdocs.yml, Dockerfile
      (these are discovered by tools automatically)
    - Reason: Reduces config clutter in root

    Config Decision: .ko.yaml vs ko.yaml
    - Recommendation: Keep .ko.yaml (standard Ko config), remove ko.yaml
    - Ko looks for: ko.yaml in current dir, .ko.yaml as fallback
    - Action: If ko.yaml and .ko.yaml are identical, delete ko.yaml

**Consolidation Result**: 2 root files → deploy/config/ + 1 duplicate
removed

------------------------------------------------------------------------

# ## Opportunity 6: TESTING_STATUS.md vs Current Testing

**Risk Level**: 🟡 MEDIUM **Impact**: 🟢 LOW

# ### Current State

-   **TESTING_STATUS.md**: Old test status (likely outdated)
-   **TESTING_QUICK_START.md**: Quick test guide
-   **CASCADE_TESTING_EXECUTION_READY.md**: Specific test readiness

**Problem**: - Unclear which testing docs are current - Likely
superseded by make test-\* commands

# ### Recommendation

-   Review if TESTING_STATUS.md is current
    - If outdated: Archive to docs/archive/testing/
    - If current: Integrate into PHASE1_TOMORROW_TASKS.md
-   Keep TESTING_QUICK_START.md as reference in docs/guides/

------------------------------------------------------------------------

# # 📋 CONSOLIDATED CLEANUP PHASE 2 PLAN

# ## Summary of Proposed Changes

**Files to Move to docs/v2.0/**

    ├─ V2_START_HERE.md                 → docs/v2.0/README.md (refactored)
    ├─ V2_QUICK_REFERENCE.md            → docs/v2.0/quick-reference.md
    ├─ V2_WEEK1_ACTION_PLAN.md          → docs/v2.0/week1-plan.md
    ├─ V2_STATUS_DASHBOARD.md           → docs/v2.0/progress.md
    ├─ ARCHITECTURE_V2_MIGRATION_STRATEGY.md → docs/v2.0/architecture.md
    ├─ ALIGNMENT_REVIEW_OCT25.md        → docs/v2.0/alignment.md
    └─ PHASE1_PROGRESS.md               → docs/v2.0/current-status.md (shortened)

**Files to Archive to docs/checklists/**

    ├─ CLI_IMPLEMENTATION_CHECKLIST.md
    ├─ CLI_INTEGRATION_GUIDE.md
    ├─ CASCADE_TESTING_EXECUTION_READY.md
    ├─ TESTING_QUICK_START.md
    └─ TESTING_STATUS.md

**Files to Archive to docs/archive/internal/**

    ├─ EXECUTIVE_MEMO_V2_DECISION.md    → docs/archive/strategy/
    ├─ SESSION_SUMMARY.md               → docs/archive/strategy/
    ├─ TERMINAL_CLINE_READY.md          → docs/archive/setup/
    ├─ CLAUDE.md                        → docs/archive/internal/
    ├─ MULTINODE_*.md                   → docs/archive/deployment/
    └─ TESTING_STATUS.md (if old)       → docs/archive/testing/

**Files to Move to deploy/config/**

    ├─ docker-bake.hcl
    └─ docker-compose.registry.yml

**Files to Delete (duplicates)**

    ├─ ko.yaml (if identical to .ko.yaml)

**Files to Keep in Root (No Change)**

    ├─ AGENTS.md
    ├─ README.md
    ├─ CHANGELOG.md
    ├─ INDEX.md                         (Keep as navigation)
    ├─ PHASE1_TOMORROW_TASKS.md         (Keep: daily tactical plan)
    ├─ go.mod, go.sum, go.work*
    ├─ Makefile
    ├─ Dockerfile
    ├─ .golangci.yml
    ├─ mkdocs.yml
    ├─ .ko.yaml / .pre-commit-config.yaml
    ├─ Dockerfile, LICENSE, NOTICE
    └─ (other essential project files)

------------------------------------------------------------------------

# # 📊 IMPACT ANALYSIS

# ## Before Phase 2 Cleanup

    Root directory: ~88 visible files
    ├─ v2.0 docs in root: 7 files (~2500 lines)
    ├─ Checklists in root: 5 files (~700 lines)
    ├─ Strategic memos in root: 3 files (~850 lines)
    ├─ Misc docs in root: 4 files (~400 lines)
    ├─ Config files in root: 8+ files
    └─ Essential files: ~60 files

# ## After Phase 2 Cleanup

    Root directory: ~55 visible files (37% reduction)
    ├─ v2.0 docs organized: docs/v2.0/ (7 docs, 1 index)
    ├─ Checklists organized: docs/checklists/ (5 docs, 1 index)
    ├─ Strategic archived: docs/archive/strategy/ (3 docs)
    ├─ Config organized: deploy/config/ (2 files)
    ├─ Misc archived: docs/archive/internal/ + docs/archive/deployment/
    └─ Essential files: ~50 maintained

    Benefit:
    - 🎯 Clear information architecture (v2.0 docs grouped)
    - 📚 Single source of truth (v2.0/README.md as index)
    - 🔧 Config files organized by purpose
    - 🚀 Faster onboarding (new devs go to docs/v2.0/README.md)

------------------------------------------------------------------------

# # 🚨 RISKS & MITIGATION

# ## Risk 1: Breaking Documentation Links

**Severity**: 🟡 MEDIUM **Mitigation**: - After move, create redirect
comments in old files - Update internal .md links to point to new
locations - Document changes in CLEANUP_LOG.md

# ## Risk 2: Config File Changes Not Detected

**Severity**: 🟢 LOW **Mitigation**: - Verify build tools still find
configs in new locations - Test: `go build`, `docker-compose`,
`ko build` still work - Keep .ko.yaml searchable in root (symlink or
note)

# ## Risk 3: Ephemeral Files (PHASE1_TOMORROW_TASKS.md)

**Severity**: 🟡 MEDIUM **Mitigation**: - Mark these files as
"ephemeral - delete after sprint complete" - Don't archive long-term,
just clean up when sprint ends - Keep for current sprint visibility

------------------------------------------------------------------------

# # ✅ NEXT STEPS

# ## Phase 2A: Quick Wins (Low Risk)

        1. Create docs/v2.0/ directory structure
        2. Move V2_*.md files (quick, no dependencies)
        3. Create new v2.0/README.md (unified index)
        4. Test links in new location
        5. Commit: "docs: reorganize v2.0 documentation into central index"

# ## Phase 2B: Archive Checklists (Low Risk)

        1. Create docs/checklists/ directory
        2. Move CLI_*, CASCADE_*, TESTING_* files
        3. Create docs/checklists/README.md
        4. Update docs/v2.0/README.md with links
        5. Commit: "docs: archive implementation checklists for reference"

# ## Phase 2C: Archive Strategic Docs (Medium Risk)

        1. Review if docs are still needed in root
        2. Create docs/archive/strategy/ directory
        3. Move EXECUTIVE_*, SESSION_*, ALIGNMENT_*
        4. Update CLEANUP_LOG.md
        5. Commit: "docs: archive strategic decision docs"

# ## Phase 2D: Config File Organization (Low Risk)

        1. Create deploy/config/ directory
        2. Move docker-bake.hcl, docker-compose.registry.yml
        3. Create deploy/config/README.md
        4. Test: verify build still works
        5. Commit: "chore: organize build configs into deploy/config/"

# ## Phase 2E: Verify & Document (Low Risk)

        1. Run full test suite: make test-quick
        2. Verify build: go build ./cmd/...
        3. Update CLEANUP_LOG.md with Phase 2 results
        4. Final commit: "chore: phase 2 cleanup - consolidate docs and configs"

------------------------------------------------------------------------

# # 📋 DECISION TABLE

  File                  Current   Proposed                   Risk        Decision
  --------------------- --------- -------------------------- ----------- --------------------
  V2\_\*.md (5)         Root      docs/v2.0/                 🟢 LOW      Move & consolidate
  CLI\_\*.md            Root      docs/checklists/           🟢 LOW      Archive
  TESTING\_\*.md        Root      docs/checklists/           🟢 LOW      Archive
  CASCADE_TESTING\_\*   Root      docs/checklists/           🟢 LOW      Archive
  EXECUTIVE_MEMO        Root      docs/archive/strategy/     🟢 LOW      Archive
  ALIGNMENT_REVIEW      Root      docs/v2.0/alignment.md     🟢 LOW      Move
  SESSION_SUMMARY       Root      docs/archive/strategy/     🟢 LOW      Archive
  MULTINODE\_\*         Root      docs/archive/deployment/   🟡 MEDIUM   Archive
  TERMINAL_CLINE        Root      docs/archive/setup/        🟢 LOW      Archive
  docker-bake.hcl       Root      deploy/config/             🟢 LOW      Move
  ko.yaml               Root      Delete if dup              🟢 LOW      Delete
  PHASE1_TOMORROW\_\*   Root      Keep                       🟢 LOW      Keep (ephemeral)
  PHASE1_PROGRESS       Root      docs/v2.0/ (shortened)     🟡 MEDIUM   Move
  INDEX.md              Root      Keep                       🟢 LOW      Keep (navigation)

------------------------------------------------------------------------

# # 🎯 SUCCESS CRITERIA

After Phase 2 Cleanup: - ✅ Root directory has \<60 files (from 88) - ✅
All v2.0 docs consolidated in docs/v2.0/ with single README - ✅
Implementation checklists accessible but not in root - ✅ Build configs
organized in deploy/config/ - ✅ All tools still work (go build,
docker-compose, ko) - ✅ New developers can find docs via
docs/v2.0/README.md - ✅ Git history preserved for all moved files (use
git mv) - ✅ CLEANUP_LOG.md updated with complete Phase 2 results
