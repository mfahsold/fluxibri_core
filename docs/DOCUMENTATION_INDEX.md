---
title: "Fluxibri Documentation Index"
summary: Central navigation hub for active and archived Fluxibri documentation.
updated: 2025-10-31
---

# Fluxibri Documentation Index

**Purpose**: Central navigation for all Fluxibri documentation

**Last Updated**: 2025-10-31

**Quick Links**: - [Architecture](#architecture) - [Implementation
Tasks](#implementation-tasks) - [Guides](#guides) -
[Archives](#archives)

------------------------------------------------------------------------

# # 1. Core Documentation (Active)

# ## Essential Reading (Start Here)

  -------------------------------------------------------------------------------------------------------
  Document                                                Purpose                Audience
  ------------------------------------------------------- ---------------------- ------------------------
  [README.md](../README.md)                               Project overview,      All users
                                                          quickstart             

  [AGENTS.md](../AGENTS.md)                               AI agent guidelines    AI contributors
                                                          (canonical)            

  [CHANGELOG.md](../CHANGELOG.md)                         Release notes,         All developers
                                                          decision history       

  [ARCHITECTURE_CURRENT.md](../ARCHITECTURE_CURRENT.md)   Current architecture   Developers
                                                          (single source)        

  [API_REFERENCE.md](../API_REFERENCE.md)                 API documentation      API consumers
  -------------------------------------------------------------------------------------------------------

# ## Active Guides

  --------------------------------------------------------------------------------------------------------------------------------------------
  Guide                                                                                       Topic                  Status
  ------------------------------------------------------------------------------------------- ---------------------- -------------------------
  [HOW_TO_PROMPT.md](../HOW_TO_PROMPT.md)                                                     LLM interaction guide  Active

  [LLM_D_COMPATIBILITY_GUIDELINES.md](../LLM_D_COMPATIBILITY_GUIDELINES.md)                   llm-d integration      Active

  [COMPLETE_SETUP_GUIDE.md](how-to/quickstart/COMPLETE_SETUP_GUIDE.md)                        Full stack setup       Active

  [QUICKSTART_OPEN_WEBUI.md](../QUICKSTART_OPEN_WEBUI.md)                                     Open WebUI setup       Active

  [WARP_CORE_STEERING_VECTORS_INTEGRATION.md](../WARP_CORE_STEERING_VECTORS_INTEGRATION.md)   Steering vectors       Active
  --------------------------------------------------------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # 2. Architecture Documentation

# ## High-Level Architecture

  ---------------------------------------------------------------------------------------------------------------------------
  Document                                                                          Focus                Lines
  --------------------------------------------------------------------------------- -------------------- --------------------
  [ARCHITECTURE_CURRENT.md](../ARCHITECTURE_CURRENT.md)                             Current system       TBD
                                                                                    design               

  [Multi_Backend_Strategy.md](technical/architecture/Multi_Backend_Strategy.md)     Backend selection    600+

  [Kubernetes_Architecture.md](technical/architecture/Kubernetes_Architecture.md)   K8s deployment       340
  ---------------------------------------------------------------------------------------------------------------------------

# ## Phase 3 Architecture (llm-d Integration)

  -------------------------------------------------------------------------------------------------------------------------------------------------------------
  Document                                                                                                    Focus           Lines           Status
  ----------------------------------------------------------------------------------------------------------- --------------- --------------- -----------------
  [PHASE3_RESEARCH_NOTES.md](technical/architecture/PHASE3_RESEARCH_NOTES.md)                                 Research        900+            ✅ Complete
                                                                                                              findings                        

  [LLMD_CLIENT_API_CONTRACT.md](technical/architecture/LLMD_CLIENT_API_CONTRACT.md)                           API design      800+            ✅ Complete

  [ORCHESTRATOR_LLMD_INTEGRATION_DESIGN.md](technical/architecture/ORCHESTRATOR_LLMD_INTEGRATION_DESIGN.md)   Integration     1100+           ✅ Complete
                                                                                                              design                          

  [PHASE3_RISK_ASSESSMENT.md](technical/architecture/PHASE3_RISK_ASSESSMENT.md)                               Risk analysis   1300+           ✅ Complete
  -------------------------------------------------------------------------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # 3. Implementation Tasks

# ## Phase 3: llm-d Integration (Current)

**Senior Tasks** (6-8 hours total):

  Task      Focus                            Time   Status
  --------- -------------------------------- ------ -------------
  Task 5    Research & Planning              2-3h   ✅ Complete
  Task 6    Orchestrator Helm Template Fix   1-2h   ⏸️ Ready
  Task 7    pkg/llmd/ HTTP Client            2-3h   ⏸️ Pending
  Task 8    Orchestrator Integration         2-3h   ⏸️ Pending
  Task 9    kind Cluster Deployment          1h     ⏸️ Pending
  Task 10   E2E Validation                   1h     ⏸️ Pending

**Details**:
[PHASE3_ORCHESTRATOR_LLMD_WIRING.md](technical/tasks/PHASE3_ORCHESTRATOR_LLMD_WIRING.md)

**Junior Tasks** (3-4 hours total):

  Task        Focus                        Time     Status
  ----------- ---------------------------- -------- -------------
  Task A      Archive Root Docs            55 min   ✅ Complete
  Task B      Update Documentation Index   1h       ✅ Complete
  Subtask 1   Archive Session Docs         45 min   ✅ Complete

**Details**: -
[JUNIOR_TASK_A_ARCHIVE_ROOT_DOCS.md](technical/tasks/JUNIOR_TASK_A_ARCHIVE_ROOT_DOCS.md) -
[JUNIOR_TASK_B_UPDATE_DOCUMENTATION_INDEX.md](technical/tasks/JUNIOR_TASK_B_UPDATE_DOCUMENTATION_INDEX.md) -
[JUNIOR_SUBTASK_1_ARCHIVE_SESSION_DOCS.md](technical/tasks/JUNIOR_SUBTASK_1_ARCHIVE_SESSION_DOCS.md)

------------------------------------------------------------------------

# # 4. Technical Guides

# ## Configuration & Setup

  ----------------------------------------------------------------------------------------------------------------------------------
  Guide                                                                           Topic                Audience
  ------------------------------------------------------------------------------- -------------------- -----------------------------
  [Config_Pattern_Comparison.md](technical/guides/Config_Pattern_Comparison.md)   Viper config         Developers
                                                                                  patterns             

  [Build_Configuration.md](technical/guides/Build_Configuration.md)               Build parallelism    Developers

  [Docker_Compose_Migration.md](technical/guides/Docker_Compose_Migration.md)     Compose patterns     DevOps

  [Script_Atlas.md](technical/guides/Script_Atlas.md)                             Script reference     All
  ----------------------------------------------------------------------------------------------------------------------------------

# ## Testing & Quality

  --------------------------------------------------------------------------------------------------------------------------------
  Guide                                                                         Topic                Audience
  ----------------------------------------------------------------------------- -------------------- -----------------------------
  [Testing_Enhanced_Cascade.md](technical/guides/Testing_Enhanced_Cascade.md)   Cascade testing      QA

  [Writing_Style_Guide.md](technical/guides/Writing_Style_Guide.md)             Documentation style  Writers
  --------------------------------------------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # 5. Archives

# ## Session Archives

**Location**: `docs/general/archive/sessions/`

**Contents**: Historical session summaries and implementation notes

  -----------------------------------------------------------------------------------------
  File                                    Date                   Topic
  --------------------------------------- ---------------------- --------------------------
  SESSION_SUMMARY_2025-10-26.md           2025-10-26             Phase 2 llm-d integration

  IMPLEMENTATION_SUMMARY_2025-10-26.txt   2025-10-26             Phase 2 metrics
  -----------------------------------------------------------------------------------------

**Index**: [sessions/README.md](general/archive/sessions/README.md)

# ## Strategic Planning Archives

**Location**: `docs/general/archive/strategic/`

**Contents**: Historical strategic planning documents (7 files)

**Index**: [strategic/README.md](general/archive/strategic/README.md)

# ## Documentation Index Archives

**Location**: `docs/general/archive/documentation_indexes/`

**Contents**: Historical documentation indexes (2 files)

**Index**:
[documentation_indexes/README.md](general/archive/documentation_indexes/README.md)

# ## Implementation Archives

**Location**: `docs/general/archive/implementations/`

**Contents**: Historical implementation summaries and roadmaps (4 files)

**Index**:
[implementations/README.md](general/archive/implementations/README.md)

# ## Hardware-Specific Archives

**Location**: `docs/general/archive/hardware/`

**Contents**: Historical hardware guides (LLM8850, Axera, Raspberry Pi -
5 files)

**Index**: [hardware/README.md](archive/hardware/README.md)

# ## Status/Metrics Archives

-   **Monthly status snapshots**:
    - `docs/general/archive/status/` — older consolidated reports
    - `docs/general/archive/status_october_2025/` — October 2025
    - `docs/general/archive/status_september_2025/` — September 2025
    - `docs/general/archive/status_july_2025/` — July 2025
-   **Live status landing page**: `docs/general/status/README.md`

# ## Optimization Archives

**Location**: `docs/general/archive/optimization/`

**Contents**: Historical optimization notes (3 files)

**Index**: [optimization/README.md](archive/optimization/README.md)

# ## Phase 1 Archive

**Location**: `docs/general/archive/phase1/`

**Contents**: Phase 1 execution reports, checklists, plans, and test assets (25 files)

**Index**: [phase1/README.md](general/archive/phase1/README.md)

# ## Phase 2 Archive

**Location**: `docs/general/archive/phase2_implementation/`

**Contents**: Phase 2 cleanup checklists, completion reports, and planning notes (5 files)

**Index**: [phase2_implementation/PHASE2_DOCUMENTATION_INDEX.md](general/archive/phase2_implementation/PHASE2_DOCUMENTATION_INDEX.md)

# ## Cascade Execution Archive

**Location**: `docs/general/archive/cascade/`

**Contents**: Cascade execution validation reports and session transcripts (10 files)

**Index**: [cascade/README.md](general/archive/cascade/README.md)

------------------------------------------------------------------------

# # 6. Navigation Guide

# ## For New Developers

**First 30 minutes**: 1. Read [README.md](../README.md) (10 min) -
Project overview 2. Read [AGENTS.md](../AGENTS.md) (10 min) -
Contribution guidelines 3. Skim
[ARCHITECTURE_CURRENT.md](../ARCHITECTURE_CURRENT.md) (10 min) - System
design

**First day**: 1. Run quickstart: `./scripts/quickstart.sh` (see [COMPLETE_SETUP_GUIDE.md](how-to/quickstart/COMPLETE_SETUP_GUIDE.md)) 2. Read
current task docs (Phase 3 implementation tasks) 3. Check
[CHANGELOG.md](../CHANGELOG.md) for recent changes

# ## For AI Agents

**Mandatory reading**: 1. [AGENTS.md](../AGENTS.md) - Canonical agent
rules 2. [CHANGELOG.md](../CHANGELOG.md) - Decision history 3. Current
task specification (e.g., PHASE3_ORCHESTRATOR_LLMD_WIRING.md)

**Before making changes**: 1. Check
[ARCHITECTURE_CURRENT.md](../ARCHITECTURE_CURRENT.md) - Current design
2. Check
[Config_Pattern_Comparison.md](technical/guides/Config_Pattern_Comparison.md) -
Config patterns 3. Check
[Script_Atlas.md](technical/guides/Script_Atlas.md) - Build scripts

# ## For Product Managers

**Quick status check**: 1. [CHANGELOG.md](../CHANGELOG.md) - Recent
changes 2. [NEXT_STEP.md](../NEXT_STEP.md) - Current priorities 3. Phase
3 tasks - Implementation progress

# ## For Troubleshooting

**Common issues**: 1. Build failures →
[Build_Configuration.md](technical/guides/Build_Configuration.md) 2.
Config issues →
[Config_Pattern_Comparison.md](technical/guides/Config_Pattern_Comparison.md)
3. Test failures →
[Testing_Enhanced_Cascade.md](technical/guides/Testing_Enhanced_Cascade.md)
4. Docker issues →
[Docker_Compose_Migration.md](technical/guides/Docker_Compose_Migration.md)

------------------------------------------------------------------------

# # 7. Document Lifecycle

# ## Active Documents

**Location**: Root directory or `docs/technical/`

**Criteria**: - Referenced in current codebase - Updated in last 3
months - Describes current architecture/implementation

**Examples**: README.md, AGENTS.md, ARCHITECTURE_CURRENT.md

# ## Archived Documents

**Location**: `docs/general/archive/<category>/`

**Criteria**: - Historical context only - Superseded by newer docs -
Point-in-time snapshots (session summaries, status reports)

**Examples**: docs/general/archive/implementations/PHASE2_EXECUTION_READY.txt,
SESSION_SUMMARY_2025-10-26.md

# ## Archival Process

1.  Identify candidates (outdated, historical, point-in-time)
2.  Move to appropriate archive category
3.  Create/update archive README.md
4.  Update references in active docs
5.  Git commit with descriptive message

------------------------------------------------------------------------

# # 8. Maintenance

# ## Update Frequency

**Weekly**: - Add new task docs to "Implementation Tasks" section -
Update task status (✅ Complete, ⏸️ Ready, 🚧 In Progress)

**Monthly**: - Review active docs for archival candidates - Verify no
broken links - Update "Last Updated" date

# ## Link Validation

``` bash
# Check for broken links
cd /home/codeai/fluxibri_core
find docs -name "*.md" -exec grep -l "](/" {} \; | while read file; do
  echo "Checking $file"
  grep -oP '\]\(\K[^)]+' "$file" | while read link; do
    if [[ ! -f "${link#/home/codeai/fluxibri_core/}" ]]; then
      echo "  ❌ Broken: $link"
    fi
  done
done
```

------------------------------------------------------------------------

# # Status

**Index Version**: 2.0 **Last Updated**: 2025-10-31 **Maintainer**:
Development Team **Review Cycle**: Monthly

**Recent Changes**:
- 2025-10-31: Structured Phase 2 archive and updated status archive pointers.
- 2025-10-30: Linked consolidated quickstart guide and refreshed Phase 1/Cascade archives.
- 2025-10-27: Added Phase 3 architecture docs (4 files).
- 2025-10-27: Added archive navigation (6 categories).
- 2025-10-27: Restructured for active vs archived separation.
