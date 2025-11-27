# Junior Task A: Archive Root Documentation Files

**Difficulty**: LOW **Estimated Time**: 45 minutes **Prerequisites**:
Git, Markdown knowledge **Related**:
JUNIOR_SUBTASK_1_ARCHIVE_SESSION_DOCS.md (similar pattern)

------------------------------------------------------------------------

# # Context

The repository root has accumulated many legacy documentation files that
clutter the top-level directory. These should be moved to
`docs/archive/` to maintain a clean workspace while preserving
historical context.

**Why this matters**: - Clean repository root → easier navigation -
Historical docs preserved → traceable decisions - Archive structure →
organized reference

------------------------------------------------------------------------

# # Files to Archive

# ## Category 1: Strategic Planning (Legacy)

Move to `docs/archive/strategic/`:

``` bash
3_QUESTIONS_QUICK_REFERENCE.txt
3_STRATEGIC_QUESTIONS_LOW_HANGING_FRUITS.md
5_STRATEGIC_QUESTIONS_WITH_LLM_D_FOCUS.md
DECISION_MANIFEST_PHASE1_MVP.md
DECISIONS_2025-10-26.md
DELTA_ANALYSIS.md
RESEARCH_FINDINGS_LOW_HANGING_FRUITS.md
```

# ## Category 2: Documentation Index (Legacy)

Move to `docs/archive/documentation_indexes/`:

``` bash
DOCUMENTATION_INDEX_2025-10-26.md
DOCUMENT_INDEX_OPTIMIZATION_2025-10-28.txt
```

# ## Category 3: Quick Fixes (Historical)

Move to `docs/archive/quick_fixes/`:

``` bash
QUICK_FIXES_ELEGANCE_V2.0.md
QUICK_FIXES_V2.0_CLEAN.md
```

# ## Category 4: Implementation Summaries (Phase-Specific)

Move to `docs/archive/implementations/`:

``` bash
IMPLEMENTATION_ENERGY_SIGNALS_COMPLETE.md
IMPLEMENTATION_ROADMAP.md
PHASE1_IMPLEMENTATION_ROADMAP.md
PHASE2_EXECUTION_READY.txt
```

# ## Category 5: LLM8850/AX Specific (Hardware-Specific)

Move to `docs/archive/hardware/`:

``` bash
AX_LLM_READY_FOR_EXECUTION.md
LLM8850_ACTION_PLAN.txt
LLM8850_QUICK_COMMANDS.md
LLM8850_README.txt
RASPBERRY_PI_NPU_QUICKSTART.md
```

# ## Category 6: Status/Metrics (Point-in-Time)

Move to `docs/archive/status/`:

``` bash
ENERGY_ORCHESTRATION_STATUS.md
METRICS_AND_COMPLEXITY_ANALYSIS.txt
STATUS_OVERVIEW.md
TEST_RESULTS_2025_10_27.txt
```

# ## Files to KEEP in Root

**Do NOT move** these files (still actively used):

``` bash
AGENTS.md                    # Canonical AI agent rules (referenced in PRs)
CHANGELOG.md                 # Canonical changelog (standard location)
README.md                    # Project entry point (GitHub default)
LICENSE                      # License file (standard location)
NOTICE                       # Attribution file (standard location)
API_REFERENCE.md             # Active API documentation
ARCHITECTURE_CURRENT.md      # Current architecture (single source of truth)
INDEX.md                     # Current documentation index
NEXT_STEP.md                 # Active task tracker
HOW_TO_PROMPT.md             # Active guide for LLM interactions
LLM_D_COMPATIBILITY_GUIDELINES.md  # Active llm-d integration guide
QUICKSTART_OPEN_WEBUI.md     # Active quickstart guide
WARP_CORE_STEERING_VECTORS_INTEGRATION.md  # Active feature doc
```

------------------------------------------------------------------------

# # Step-by-Step Instructions

# ## Step 1: Create Archive Directories (5 min)

``` bash
cd /home/codeai/fluxibri_core

# Create archive subdirectories
mkdir -p docs/archive/strategic
mkdir -p docs/archive/documentation_indexes
mkdir -p docs/archive/quick_fixes
mkdir -p docs/archive/implementations
mkdir -p docs/archive/hardware
mkdir -p docs/archive/status

# Verify structure
tree docs/archive -L 1
```

**Expected Output**:

    docs/archive
    ├── documentation_indexes
    ├── hardware
    ├── implementations
    ├── optimization
    ├── outdated_guides
    ├── quick_fixes
    ├── sessions
    ├── status
    └── strategic

# ## Step 2: Move Strategic Planning Files (10 min)

``` bash
# Move strategic files
mv 3_QUESTIONS_QUICK_REFERENCE.txt docs/archive/strategic/
mv 3_STRATEGIC_QUESTIONS_LOW_HANGING_FRUITS.md docs/archive/strategic/
mv 5_STRATEGIC_QUESTIONS_WITH_LLM_D_FOCUS.md docs/archive/strategic/
mv DECISION_MANIFEST_PHASE1_MVP.md docs/archive/strategic/
mv DECISIONS_2025-10-26.md docs/archive/strategic/
mv DELTA_ANALYSIS.md docs/archive/strategic/
mv RESEARCH_FINDINGS_LOW_HANGING_FRUITS.md docs/archive/strategic/

# Verify
ls docs/archive/strategic/
# Expected: 7 files
```

# ## Step 3: Move Documentation Index Files (5 min)

``` bash
# Move documentation index files
mv DOCUMENTATION_INDEX_2025-10-26.md docs/archive/documentation_indexes/
mv DOCUMENT_INDEX_OPTIMIZATION_2025-10-28.txt docs/archive/documentation_indexes/

# Verify
ls docs/archive/documentation_indexes/
# Expected: 2 files
```

# ## Step 4: Move Quick Fixes Files (5 min)

``` bash
# Move quick fixes files
mv QUICK_FIXES_ELEGANCE_V2.0.md docs/archive/quick_fixes/
mv QUICK_FIXES_V2.0_CLEAN.md docs/archive/quick_fixes/

# Verify
ls docs/archive/quick_fixes/
# Expected: 2 files
```

# ## Step 5: Move Implementation Files (5 min)

``` bash
# Move implementation files
mv IMPLEMENTATION_ENERGY_SIGNALS_COMPLETE.md docs/archive/implementations/
mv IMPLEMENTATION_ROADMAP.md docs/archive/implementations/
mv PHASE1_IMPLEMENTATION_ROADMAP.md docs/archive/implementations/
mv PHASE2_EXECUTION_READY.txt docs/archive/implementations/

# Verify
ls docs/archive/implementations/
# Expected: 4 files
```

# ## Step 6: Move Hardware-Specific Files (5 min)

``` bash
# Move hardware files
mv AX_LLM_READY_FOR_EXECUTION.md docs/archive/hardware/
mv LLM8850_ACTION_PLAN.txt docs/archive/hardware/
mv LLM8850_QUICK_COMMANDS.md docs/archive/hardware/
mv LLM8850_README.txt docs/archive/hardware/
mv RASPBERRY_PI_NPU_QUICKSTART.md docs/archive/hardware/

# Verify
ls docs/archive/hardware/
# Expected: 5 files
```

# ## Step 7: Move Status/Metrics Files (5 min)

``` bash
# Move status files
mv ENERGY_ORCHESTRATION_STATUS.md docs/archive/status/
mv METRICS_AND_COMPLEXITY_ANALYSIS.txt docs/archive/status/
mv STATUS_OVERVIEW.md docs/archive/status/
mv TEST_RESULTS_2025_10_27.txt docs/archive/status/

# Verify
ls docs/archive/status/
# Expected: 4 files
```

# ## Step 8: Update References in Active Docs (5 min)

Search for references to moved files and update paths:

``` bash
# Find references to archived files
grep -r "3_QUESTIONS_QUICK_REFERENCE\|DOCUMENTATION_INDEX_2025-10-26\|QUICK_FIXES_ELEGANCE\|PHASE2_EXECUTION_READY" \
  README.md AGENTS.md INDEX.md CHANGELOG.md docs/DOCUMENTATION_INDEX.md 2>/dev/null

# Update paths manually (example)
# Old: See `PHASE2_EXECUTION_READY.txt`
# New: See `docs/archive/implementations/PHASE2_EXECUTION_READY.txt`
```

**Common References to Update**: - `README.md`: Update any links to
archived strategic docs - `INDEX.md`: Update documentation index paths -
`CHANGELOG.md`: Update references to implementation summaries

# ## Step 9: Create Archive README Files (5 min)

Create index files for each archive category:

``` bash
# Strategic archive README
cat > docs/archive/strategic/README.md <<'EOF'
---
title: "Strategic Planning Archive"
summary: Historical strategic planning documents and decision manifests
updated: 2025-10-27
---

# Strategic Planning Archive

This directory contains historical strategic planning documents that guided early development phases.

# # Files

- **3_QUESTIONS_QUICK_REFERENCE.txt**: Quick reference for strategic questions
- **3_STRATEGIC_QUESTIONS_LOW_HANGING_FRUITS.md**: Low-hanging fruit analysis
- **5_STRATEGIC_QUESTIONS_WITH_LLM_D_FOCUS.md**: llm-d integration strategy
- **DECISION_MANIFEST_PHASE1_MVP.md**: Phase 1 MVP decisions
- **DECISIONS_2025-10-26.md**: Phase 2 decisions (Oct 26, 2025)
- **DELTA_ANALYSIS.md**: Delta analysis between phases
- **RESEARCH_FINDINGS_LOW_HANGING_FRUITS.md**: Research findings

# # Archival Policy

These documents represent point-in-time strategic thinking. Current strategy is documented in:
- `docs/technical/architecture/` (architecture decisions)
- `AGENTS.md` (canonical agent guidelines)
- `CHANGELOG.md` (decision history)
EOF

# Documentation indexes README
cat > docs/archive/documentation_indexes/README.md <<'EOF'
---
title: "Documentation Index Archive"
summary: Historical documentation indexes and optimization notes
updated: 2025-10-27
---

# Documentation Index Archive

This directory contains historical documentation indexes that tracked documentation evolution.

# # Files

- **DOCUMENTATION_INDEX_2025-10-26.md**: Phase 2 documentation index
- **DOCUMENT_INDEX_OPTIMIZATION_2025-10-28.txt**: Documentation optimization notes

# # Current Documentation Index

See `docs/DOCUMENTATION_INDEX.md` for the current documentation structure.
EOF

# Quick fixes README
cat > docs/archive/quick_fixes/README.md <<'EOF'
---
title: "Quick Fixes Archive"
summary: Historical quick fix documentation (V2.0 era)
updated: 2025-10-27
---

# Quick Fixes Archive

This directory contains historical quick fix documentation from the V2.0 era.

# # Files

- **QUICK_FIXES_ELEGANCE_V2.0.md**: V2.0 elegance improvements
- **QUICK_FIXES_V2.0_CLEAN.md**: V2.0 clean version

# # Current Fixes

See `CHANGELOG.md` for current bug fixes and improvements.
EOF

# Implementations README
cat > docs/archive/implementations/README.md <<'EOF'
---
title: "Implementation Archive"
summary: Historical implementation summaries and roadmaps
updated: 2025-10-27
---

# Implementation Archive

This directory contains historical implementation summaries and phase-specific roadmaps.

# # Files

- **IMPLEMENTATION_ENERGY_SIGNALS_COMPLETE.md**: Energy signals implementation
- **IMPLEMENTATION_ROADMAP.md**: General implementation roadmap
- **PHASE1_IMPLEMENTATION_ROADMAP.md**: Phase 1 roadmap
- **PHASE2_EXECUTION_READY.txt**: Phase 2 execution summary

# # Current Roadmap

See `docs/technical/tasks/` for current implementation tasks.
EOF

# Hardware README
cat > docs/archive/hardware/README.md <<'EOF'
---
title: "Hardware-Specific Documentation Archive"
summary: Historical hardware-specific guides (LLM8850, Axera, Raspberry Pi)
updated: 2025-10-27
---

# Hardware-Specific Documentation Archive

This directory contains historical hardware-specific documentation for experimental NPU integrations.

# # Files

- **AX_LLM_READY_FOR_EXECUTION.md**: Axera NPU execution guide
- **LLM8850_ACTION_PLAN.txt**: LLM8850 action plan
- **LLM8850_QUICK_COMMANDS.md**: LLM8850 quick commands
- **LLM8850_README.txt**: LLM8850 README
- **RASPBERRY_PI_NPU_QUICKSTART.md**: Raspberry Pi NPU quickstart

# # Current Hardware Support

See `docs/technical/guides/` for current hardware support documentation.
EOF

# Status README
cat > docs/archive/status/README.md <<'EOF'
---
title: "Status Archive"
summary: Historical status reports and metrics
updated: 2025-10-27
---

# Status Archive

This directory contains historical status reports and point-in-time metrics.

# # Files

- **ENERGY_ORCHESTRATION_STATUS.md**: Energy orchestration status
- **METRICS_AND_COMPLEXITY_ANALYSIS.txt**: Metrics and complexity analysis
- **STATUS_OVERVIEW.md**: General status overview
- **TEST_RESULTS_2025_10_27.txt**: Test results (Oct 27, 2025)

# # Current Status

See `CHANGELOG.md` for current project status and recent changes.
EOF
```

# ## Step 10: Validation (5 min)

**Validation Checklist**:

-   [ ] All 24 files moved to correct archive subdirectories
-   [ ] Root directory only contains active files (see "Files to KEEP"
    list)
-   [ ] All archive directories have README.md files
-   [ ] No broken links in active documentation (README.md, INDEX.md,
    etc.)
-   [ ] `git status` shows all files as renamed (not deleted + added)

**Verify with commands**:

``` bash
# Count archived files
find docs/archive/strategic -type f | wc -l        # Expect: 7
find docs/archive/documentation_indexes -type f | wc -l  # Expect: 2
find docs/archive/quick_fixes -type f | wc -l      # Expect: 2
find docs/archive/implementations -type f | wc -l  # Expect: 4
find docs/archive/hardware -type f | wc -l         # Expect: 5
find docs/archive/status -type f | wc -l           # Expect: 4

# Total archived files (excluding READMEs): 24

# Verify no leftover files in root
ls -1 *.md *.txt 2>/dev/null | grep -E "3_QUESTIONS|DOCUMENTATION_INDEX|QUICK_FIXES|PHASE2_EXECUTION|LLM8850|ENERGY_ORCHESTRATION"
# Expect: No output (all files moved)

# Verify git sees renames (not deletes)
git status --short | grep -E "^R " | wc -l
# Expect: 24 (all renames detected)
```

# ## Step 11: Git Commit (5 min)

``` bash
# Stage all changes
git add -A

# Verify changes
git status

# Commit with descriptive message
git commit -m "refactor(docs): Archive legacy root documentation files

Moved 24 legacy documentation files from repository root to docs/archive/:

Strategic Planning (7 files):
- 3_QUESTIONS_QUICK_REFERENCE.txt
- 3_STRATEGIC_QUESTIONS_LOW_HANGING_FRUITS.md
- 5_STRATEGIC_QUESTIONS_WITH_LLM_D_FOCUS.md
- DECISION_MANIFEST_PHASE1_MVP.md
- DECISIONS_2025-10-26.md
- DELTA_ANALYSIS.md
- RESEARCH_FINDINGS_LOW_HANGING_FRUITS.md

Documentation Indexes (2 files):
- DOCUMENTATION_INDEX_2025-10-26.md
- DOCUMENT_INDEX_OPTIMIZATION_2025-10-28.txt

Quick Fixes (2 files):
- QUICK_FIXES_ELEGANCE_V2.0.md
- QUICK_FIXES_V2.0_CLEAN.md

Implementations (4 files):
- IMPLEMENTATION_ENERGY_SIGNALS_COMPLETE.md
- IMPLEMENTATION_ROADMAP.md
- PHASE1_IMPLEMENTATION_ROADMAP.md
- PHASE2_EXECUTION_READY.txt

Hardware-Specific (5 files):
- AX_LLM_READY_FOR_EXECUTION.md
- LLM8850_ACTION_PLAN.txt
- LLM8850_QUICK_COMMANDS.md
- LLM8850_README.txt
- RASPBERRY_PI_NPU_QUICKSTART.md

Status/Metrics (4 files):
- ENERGY_ORCHESTRATION_STATUS.md
- METRICS_AND_COMPLEXITY_ANALYSIS.txt
- STATUS_OVERVIEW.md
- TEST_RESULTS_2025_10_27.txt

Created archive README files for each category documenting archival policy.

Rationale:
- Clean repository root (24 fewer files)
- Preserve historical context (all files archived, not deleted)
- Organized structure (6 archive categories)
- Easier navigation (active vs historical docs separated)

Related: JUNIOR_SUBTASK_1_ARCHIVE_SESSION_DOCS.md (same pattern)
"
```

------------------------------------------------------------------------

# # Acceptance Criteria

-   ✅ All 24 legacy files moved to appropriate archive subdirectories
-   ✅ Repository root contains only active documentation
-   ✅ All archive categories have README.md files
-   ✅ No broken links in active documentation
-   ✅ Git commit shows renames (not deletes)
-   ✅ Archive structure matches specification

------------------------------------------------------------------------

# # Common Issues

**Issue**: Git shows files as deleted + added (not renamed)

**Solution**: Git auto-detects renames if \>50% similarity. Files should
be detected as renames automatically.

**Issue**: Broken links after moving files

**Solution**: Search for old paths and update references:

``` bash
grep -r "PHASE2_EXECUTION_READY.txt" docs/ README.md CHANGELOG.md
# Update paths to docs/archive/implementations/PHASE2_EXECUTION_READY.txt
```

**Issue**: Accidentally moved an active file

**Solution**: Move it back immediately:

``` bash
git mv docs/archive/strategic/AGENTS.md .
```

------------------------------------------------------------------------

# # Time Breakdown

  Step        Task                         Time
  ----------- ---------------------------- ------------
  1           Create archive directories   5 min
  2           Move strategic files         10 min
  3           Move documentation indexes   5 min
  4           Move quick fixes             5 min
  5           Move implementations         5 min
  6           Move hardware files          5 min
  7           Move status files            5 min
  8           Update references            5 min
  9           Create README files          5 min
  10          Validation                   5 min
  11          Git commit                   5 min
  **Total**                                **55 min**

------------------------------------------------------------------------

# # Status

**Task**: Not started **Assignee**: Junior Developer **Priority**:
Medium (non-blocking, but improves developer experience) **Related**:
JUNIOR_TASK_B_UPDATE_DOCUMENTATION_INDEX.md (must complete after this
task)
