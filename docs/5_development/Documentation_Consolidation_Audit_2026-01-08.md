---
title: "Documentation Consolidation Audit"
summary: "Full audit of documentation duplication, obsolete docs, and missing structure"
updated: 2026-01-08
---

# Documentation Consolidation Audit (2026-01-08)

## 🚨 Critical Finding

**Root directory contains 22 Markdown files** — 80% are status/planning docs that should be archived or consolidated.

This causes:
- ❌ "Where do I START?" confusion (addressed in Issue #3270)
- ❌ 30+ minutes wasted navigating wrong docs
- ❌ Duplicate information across `docs/` and root
- ❌ Old planning docs blocking visibility of canonical references

---

## 📊 Current Root Documentation Structure

### CATEGORY A: Canonical References (KEEP in root, with disclaimers)
| File | Purpose | Keep? | Notes |
|------|---------|-------|-------|
| **AGENTS_V2.md** | Agent guidelines (LLM-specific) | ✅ YES | Canonical; link from docs/README.md |
| **CHANGELOG.md** | Version history | ✅ YES | Auto-generated; use gitlog instead |
| **README.md** | Project overview | ✅ YES | Keep minimal; link to docs/ |
| **ARCHITECTURE.md** | System design | ⚠️ MAYBE | Duplicate of AGENTS_V2.md? Check |
| **FEATURES.md** | Feature list | ✅ YES | Keep; make pretty |

### CATEGORY B: Planning/Status Documents (ARCHIVE to docs/7_archive/)
| File | Date | Status | Action |
|------|------|--------|--------|
| DOCUMENTATION_CONSOLIDATION_PLAN.md | 2026-01-06 | Superseded | → 7_archive/DOCUMENTATION_CONSOLIDATION_PLAN_2026-01-06.md |
| DOCUMENTATION_CONSOLIDATION_COMPLETE.md | 2026-01-07 | Partial | → 7_archive/DOCUMENTATION_CONSOLIDATION_COMPLETE_2026-01-07.md |
| FULL_STACK_DEPLOYMENT_PLAN.md | 2026-01-07 | Active | Keep in root (deployment roadmap) OR move to docs/deployment/ |
| NEXT_STEPS_CHECKLIST.md | 2026-01-07 | Active | Keep; consolidate with TODO list |
| PRIORITY_2_COMPLETION_SUMMARY.md | 2026-01-07 | Closed | → 7_archive/ |
| SESSION_2026_01_07_SUMMARY.md | 2026-01-07 | Historical | → 7_archive/ |
| DEVELOPER_FEEDBACK_RESOLUTION_2026-01-07.md | 2026-01-07 | Historical | → 7_archive/ |
| PHASE_2B_IMPLEMENTATION_COMPLETE.md | 2026-01-07 | Closed | → 7_archive/ |
| MCP_SEARXNG_INTEGRATION_SUCCESS.md | 2026-01-06 | Closed | → 7_archive/ |
| MCP_SEARXNG_NAMESPACE_MIGRATION_SUCCESS.md | 2026-01-07 | Closed | → 7_archive/ |
| SECRETS_CLEANUP_ACTION_PLAN.md | 2026-01-07 | Closed | → 7_archive/ |

### CATEGORY C: Index/Reference Documents (INCOMPLETE)
| File | Purpose | Status |
|------|---------|--------|
| QUICK_REFERENCE.md | Quick command reference | ⚠️ Incomplete |
| BARE_METAL_OPTIMIZATION_FILE_INDEX.md | Optimization docs index | ⚠️ Stale |
| DETAILED_DISK_WASTE_ANALYSIS.md | Old analysis | ❌ Archived |
| GIT_COMMIT_MESSAGE.md | Commit guide | ❌ Unused |
| README_STATUS.md | Status page | ❌ Unused |

---

## 🎯 Documentation Structure Issues (from GitHub #3270)

### Problem 1: No Entry Point
```
User has a question: "How do I deploy to K3s?"
Looks at: README.md → vague
Looks at: docs/2_how-to/ → 12 subdirs, 100+ files
Question: "WHERE DO I START?"
Result: 30 minutes lost navigating wrong docs
```

**Solution:** Create `docs/README.md` with:
- Navigation hierarchy
- "Getting Started" path (sequential)
- "By Use Case" index (problem-driven)
- Link all Category A root docs

### Problem 2: Status Docs Clutter

**Current:** 22 root .md files = too many to scan  
**Solution:** Separate concerns
- Canonical docs (AGENTS_V2.md, README.md, FEATURES.md) → **Root**
- Planning/roadmaps (FULL_STACK_DEPLOYMENT_PLAN.md) → **docs/planning/**
- Historical status → **docs/7_archive/** (with date suffix)

### Problem 3: Duplicate Information

**Example:** vLLM deployment docs
- `docs/2_how-to/exo/vLLM_Distributed_Sharding_Deployment.md` (detailed)
- `PHASE_2B_IMPLEMENTATION_COMPLETE.md` (summary, obsolete)
- `FULL_STACK_DEPLOYMENT_PLAN.md` (overview)

**Action needed:** Single source of truth per topic

### Problem 4: Missing Critical Docs

From GitHub issues:
- ❌ #3269: Master Ops Runbook Index (`docs/2_how-to/ops/README.md`)
- ❌ #3268: Container Registry Auth Guide
- ❌ #3267: PV Energy Integration Rollout Strategy
- ❌ #3266: SSH Troubleshooting Quick Reference

---

## 📋 Recommended Consolidation Plan (Priority Order)

### Phase 1: Immediate Cleanup (1 hour)
1. **Create `docs/README.md`** with navigation index
   - Link to all major sections
   - "Getting Started" sequential path
   - "By Use Case" problem-driven index
   - Clear instructions for where to find answers

2. **Archive obsole root docs** to `docs/7_archive/` (with dates)
   - DOCUMENTATION_CONSOLIDATION_*.md
   - PRIORITY_2_COMPLETION_SUMMARY.md
   - SESSION_2026_01_07_SUMMARY.md
   - DEVELOPER_FEEDBACK_RESOLUTION_*.md
   - PHASE_2B_IMPLEMENTATION_COMPLETE.md
   - MCP_SEARXNG_*_SUCCESS.md
   - SECRETS_CLEANUP_ACTION_PLAN.md
   - README_STATUS.md
   - DETAILED_DISK_WASTE_ANALYSIS.md

3. **Keep in Root** (clean set)
   - README.md (project intro)
   - AGENTS_V2.md (for LLM agents)
   - CHANGELOG.md (version history)
   - FEATURES.md (feature list)
   - FULL_STACK_DEPLOYMENT_PLAN.md (active roadmap)
   - NEXT_STEPS_CHECKLIST.md (sprint tracking)

### Phase 2: Documentation Structure (2 hours)
1. Create `docs/2_how-to/ops/README.md` (Runbook index, fixes #3269)
2. Create `docs/2_how-to/setup/Private_Registry_Configuration.md` (fixes #3268)
3. Create `docs/2_how-to/ops/SSH_Troubleshooting_Quick_Reference.md` (fixes #3266)
4. Create `docs/2_how-to/ops/PV_Energy_Integration_Rollout.md` (fixes #3267)

### Phase 3: De-duplication (1-2 hours)
1. **vLLM docs:** Keep only `docs/2_how-to/exo/vLLM_Distributed_Sharding_Deployment.md` as canonical
2. **Exo docs:** Remove status summaries, keep deployment guides
3. **Monitoring:** Consolidate Prometheus/Grafana/Kepler docs into one guide

### Phase 4: Index Management (1 hour)
1. Update `BARE_METAL_OPTIMIZATION_FILE_INDEX.md` → link to docs/ structure
2. Verify all cross-references work
3. Test navigation paths from README.md

---

## 📊 Impact Assessment

### Before Consolidation
```
Root: 22 .md files (confusing, unnavigable)
docs/: 100+ scattered files (no index)
Users: 30min lost finding answers
```

### After Consolidation
```
Root: 5 .md files (clean, purposeful)
docs/README.md: Single entry point
docs/: Organized by Diátaxis + use case
Users: <5min to find answer
```

---

## 🚀 Implementation Timeline

- **Day 1 (now):** Create docs/README.md + archive root docs
- **Day 2:** Add missing guides (#3268-3270)
- **Day 3:** De-duplication + index updates
- **Day 4:** Final validation + link verification

---

## Checklist for Implementation

- [ ] Create `docs/README.md` with full navigation
- [ ] Create `docs/planning/` directory for roadmaps
- [ ] Move to `docs/7_archive/` (with date suffixes):
  - [ ] DOCUMENTATION_CONSOLIDATION_PLAN.md → DOCUMENTATION_CONSOLIDATION_PLAN_2026-01-06.md
  - [ ] DOCUMENTATION_CONSOLIDATION_COMPLETE.md → 2026-01-07 version
  - [ ] PRIORITY_2_COMPLETION_SUMMARY.md
  - [ ] SESSION_2026_01_07_SUMMARY.md
  - [ ] DEVELOPER_FEEDBACK_RESOLUTION_2026-01-07.md
  - [ ] PHASE_2B_IMPLEMENTATION_COMPLETE.md
  - [ ] MCP_SEARXNG_*.md (both files)
  - [ ] SECRETS_CLEANUP_ACTION_PLAN.md
  - [ ] README_STATUS.md
  - [ ] DETAILED_DISK_WASTE_ANALYSIS.md
  - [ ] GIT_COMMIT_MESSAGE.md (unused)
- [ ] Keep clean root set (5 files only)
- [ ] Create missing guide docs:
  - [ ] docs/2_how-to/ops/README.md (runbook index)
  - [ ] docs/2_how-to/setup/Private_Registry_Configuration.md
  - [ ] docs/2_how-to/ops/SSH_Troubleshooting_Quick_Reference.md
  - [ ] docs/2_how-to/ops/PV_Energy_Integration_Rollout.md
- [ ] De-duplicate vLLM docs
- [ ] Verify all cross-references
- [ ] Update CHANGELOG.md with consolidation summary
- [ ] Commit: "docs: Consolidate documentation structure, archive status docs (fixes #3270)"

---

## 🔗 Related GitHub Issues

- #3270: Documentation Entry Point Missing (CRITICAL)
- #3269: Create Master Operations Runbook Index
- #3268: Missing Container Registry Authentication Guide
- #3267: Document PV Energy Integration Rollout Strategy
- #3266: Add Quick Reference for SSH Access Troubleshooting

**All issues resolved by this consolidation plan.**

---

**Status:** Plan created  
**Next:** Execute Phase 1 & 2 immediately  
**Estimated effort:** 4-5 hours for full consolidation
