---
title: "Next Step: Archival Cleanup Sprint"
summary: "Plan for the first low-effort consolidation and archival iteration"
updated: "2025-10-28"
---

# 🎯 Objective

Establish a focused backlog of **low-effort cleanup tasks** that consolidate stale documentation and remove outdated binaries before tackling deeper refactors.

# 🧭 Guiding Principles

- Prefer moving or annotating artifacts over deleting them outright.
- Preserve historical context under `docs/general/archive/` with clear folder names (`phase1/`, `phase2/`, `sessions/`).
- Eliminate tracked build outputs and ensure `.gitignore` prevents reintroduction.
- Keep changes reversible and low-risk—no behavior-impacting Go code in this pass.

# ✅ Low-Hanging Targets (Iteration 1)

| Area | Action | Files / Paths | Effort | Notes |
|------|--------|---------------|--------|-------|
| **Sprint Docs** | Relocate phase-ending notes into archive (add YAML front matter if missing). | `PHASE1_TOMORROW_TASKS.md`, `PHASE1_COMPLETE.txt`, `PHASE2_EXECUTION_CHECKLIST.md`, `PHASE2_CLEANUP_COMPLETE.md` | 1-2h | Convert `.txt` to `.md` for consistency (`updated` = move date). |
| **Session Logs** | Move session summaries into `docs/general/archive/sessions/`. | `SESSION_COMPLETE_CASCADE_EXECUTION.txt`, `SESSION_SUMMARY_COMPLETE.md`, `SESSION_COMPLETE_PHASE1_READY.md`, `SESSION_COMPLETE_MULTINODE_BLUEPRINT.md` | 1h | Normalize filenames to lowercase with hyphens. |
| **Strategy Stubs** | Merge redundant strategy docs into a single index and archive originals. | `PHASE1_*` duplicates already archived; focus on `NEXT_STEPS_CASCADE_DEPLOYMENT.md`, `NEXT_STEPS_LOCALAI_WEB_UI.md`, `PHASE1_NEXT_STEPS.md` | 1h | Replace with pointer from new index if content still useful. |
| **Binary Artifacts** | Remove tracked build outputs; add to `.gitignore`. | `worker`, `worker_small`, `worker_big`, `worker_voice`, `worker_micro`, `worker_pico`, `orchestrator`, `api_server`, `embed_server_bin`, `fluxibri`, `fluxibri-test`, `hardware-monitor`, `search_endpoint`, `warp-mcp`, `orchestrator_bin` | 30m | Confirm no scripts rely on committed binaries. Clean via `git rm`, adjust `.gitignore`. |
| **Env Backups** | Archive or delete obsolete `.env.*` backups after inventory. | `.env.local.backup.20251019-170503`, `.env.local.backup.before_cleanup` | 15m | Option: move to `docs/general/archive/config_backups/` or drop if redundant. |
| **Root Reports** | Relocate older status/assessment summaries to archive folders. | `STATUS_REPORT_OCT27.md`, `ASSESSMENT_SUMMARY.md`, `CLEANUP_ITERATION_ANALYSIS.md`, `PHASE2_EXECUTION_CHECKLIST.md`, `V2_SUMMARY.txt` | 45m | Add index entry under `docs/general/archive/status/README.md`. |

# 🔁 Execution Flow

1. **Inventory & Label**  
   - For each target bucket above, confirm latest version lives elsewhere.  
   - Add TODO comments in this doc if blockers appear.

2. **Archive Docs (Day 1)**  
   - Create `docs/general/archive/{phase2,sessions,status}/` subfolders as needed.  
   - Move files, convert to Markdown with YAML front matter (`title`, `summary`, `updated`).  
   - Add stub pointers when removing from root (e.g., `PHASE2_EXECUTION_CHECKLIST.md` → archive + short README link).

3. **Purge Binaries (Day 1)**  
   - `git rm` the listed executables.  
   - Update `.gitignore` (if entries missing).  
   - Verify `make clean` or `scripts/quickstart/build.sh` regenerates as needed.

4. **Env Backups (Day 2)**  
   - Confirm snapshots captured in Git history.  
   - Archive under `docs/general/archive/config_backups/` with note or delete.

5. **Close Out**  
   - Update `CHANGELOG.md` `[Unreleased]` with archival summary and paths.  
   - Mention `AGENTS.md` compliance in PR body.

# 📌 Success Criteria

- Root directory contains only active documentation and source files (no binaries or stale sprint notes).
- Archived files have consistent YAML front matter and live under descriptive subfolders.
- `.gitignore` prevents reappearance of build outputs.
- CHANGELOG reflects archival pass.

# ✅ Progress Log

- **2025-10-28:** Archived `PHASE1_TOMORROW_TASKS.md`, `PHASE1_COMPLETE.txt`, `PHASE2_EXECUTION_CHECKLIST.md`, `PHASE2_CLEANUP_COMPLETE.md`, `STATUS_REPORT_OCT27.md`, `CLEANUP_ITERATION_ANALYSIS.md`, and `SESSION_COMPLETE_CASCADE_EXECUTION.txt` into `docs/general/archive/**`. Recorded updates in `INDEX.md`, `CHANGELOG.md`, and `docs/general/archive/README.md`.

# 🚧 Follow-Up Candidates (Not in this iteration)

- Consolidate `docs/v2.0/` with current architecture once archive is clean.
- Review deprecated CGO worker code for possible removal from history (already under `scripts/archive/`, but double-check references).
- Automate future archival via `scripts/archive/README.md` guidelines.
