---
title: "Documentation DRY Consolidation Plan"
summary: "Critical analysis and action plan to eliminate 50%+ documentation redundancy"
updated: 2026-01-07
---

# Documentation DRY Consolidation Plan

## Executive Summary

**Current State:** 490 active docs, **massive duplication detected**

**Problem Areas:**
- 34 "*Guide*.md" files in docs/2_how-to/ (should be in tutorials or reference)
- 30+ "Quick Start" guides (should be 1 per major category)
- Registry URL hardcoded in 95+ places
- Multiple README.md files without clear hierarchy

**Target:** Reduce by 40% through consolidation, maintain quality

---

## Critical Redundancies Identified

### 1. Build Documentation (PARTIALLY FIXED ✅)

**Status:** 80% consolidated (5 → 2 files)

**Remaining:**
- ❌ `docs/2_how-to/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md` (826 lines) - ROOT LEVEL (wrong location)
- ✅ `docs/2_how-to/build/README.md` (150 lines) - DRY entry point
- ✅ `docs/2_how-to/build/Distributed_Build_Deploy_Guide.md` (650 lines) - Deep dive

**Action Required:**
```bash
# Move root-level build guide to proper location
mv docs/2_how-to/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md \
   docs/2_how-to/build/Advanced_Multi_Arch_Build_Reference.md

# Update docs/2_how-to/build/README.md to link to it
# Archive if content overlaps with Distributed_Build_Deploy_Guide.md
```

---

### 2. Quick Start Proliferation (CRITICAL ❌)

**Found:** 30+ "Quick Start" documents across categories

**Examples:**
- `docs/2_how-to/Bare_Metal_Optimization_Quick_Start.md` (444 lines)
- `docs/2_how-to/deploy/AX8850_NPU_QUICK_START.md`
- `docs/2_how-to/deploy/External_Storage_Quick_Start.md`
- `docs/2_how-to/deploy/K3s_Worker_Quick_Start.md`
- `docs/2_how-to/deploy/SearxNG_Quick_Start.md`
- `docs/2_how-to/hardware/JETSON_QUICK_START.md`
- `docs/2_how-to/quickstart/ARM64_QuickStart.md`
- `docs/1_tutorials/quickstart_tldr.md`

**DRY Violation:** Each guide duplicates:
- Prerequisite checks
- Registry setup
- kubectl commands
- Common troubleshooting

**DRY Solution:**

```
docs/1_tutorials/
├── README.md (Single entry point - "Start Here")
│   ├── Quick Start (3-minute universal workflow)
│   ├── Prerequisites (link to reference)
│   └── Next Steps (links to specific guides)
│
├── Bare_Metal_Optimization_Quick_Start.md (keep - unique hardware focus)
└── ARM64_QuickStart.md (merge into README.md)

docs/2_how-to/
└── [Specific task guides, NOT quick starts]
```

**Action:**
1. Create ONE universal quick start in `docs/1_tutorials/README.md`
2. Move hardware-specific quick starts to `docs/2_how-to/hardware/`
3. Archive generic quick starts that duplicate README content

---

### 3. Deployment Guides Explosion (CRITICAL ❌)

**Found:** 34 "*Guide*.md" files in `docs/2_how-to/`

**Problem:** Guides belong in tutorials (learning) or reference (lookup), NOT how-to (tasks)

**Examples:**
- `Application_Deployment_Guide.md` (1032 lines) - Too large, should be reference
- `Developer_Deployment_Guide.md` (1032 lines) - Duplicate content
- `K3s_Production_Deployment_Guide.md` (800+ lines)
- `External_App_Integration_Guide.md`
- `Exo_Deployment_Guide.md`
- `MCP_SERVERS_DEPLOYMENT_GUIDE.md` (501 lines)

**DRY Solution:**

```
docs/2_how-to/deploy/
├── README.md (Single entry point)
│   ├── Quick Deploy (copy-paste commands)
│   ├── Common Tasks (specific how-tos)
│   └── Full Guides (links to tutorials or reference)
│
└── [Specific task files, NOT comprehensive guides]
    ├── Deploy_Single_App.md
    ├── Scale_Deployment.md
    ├── Update_Image.md
    └── Rollback_Deployment.md

docs/1_tutorials/
└── Complete_Deployment_Tutorial.md (learning path)

docs/3_reference/
└── Deployment_Reference.md (all options, flags, configs)
```

**Action:**
1. Consolidate 3-4 major deployment guides into ONE reference
2. Extract specific tasks into how-to snippets
3. Move learning content to tutorials

---

### 4. Registry URL Hardcoding (MODERATE ❌)

**Found:** 95+ occurrences of `192.168.1.12:5000` across docs

**DRY Violation:** Any registry change requires 95+ manual edits

**Current State:**
- ✅ Build scripts validate registry URL (scripts/build-example-multiarch.sh)
- ❌ Documentation still hardcodes everywhere

**DRY Solution:**

```yaml
# docs/_config.yaml (NEW - single source of truth)
cluster:
  registry:
    url: "192.168.1.12:5000"
    protocol: "http"
  
# Then reference in docs:
export REGISTRY={{ cluster.registry.url }}
```

**Alternative (simpler):**
```markdown
<!-- In every doc, use variable reference -->
Registry: `$REGISTRY` (default: `192.168.1.12:5000`)

<!-- Reader knows to check config-global.yaml if needed -->
```

**Action:**
1. Create `docs/_includes/registry-url.md` with single definition
2. Replace all hardcoded instances with `{% include registry-url.md %}`
3. Or use environment variable pattern everywhere

---

### 5. Multiple Entry Points (MODERATE ❌)

**Found:** 21 README.md files without clear hierarchy

**Problem:** No clear starting point for new users/AI agents

**Current Structure:**
```
docs/README.md (main entry)
docs/1_tutorials/README.md (tutorials entry)
docs/2_how-to/README.md (how-to entry)
docs/2_how-to/build/README.md (build entry) ✅ DRY
docs/2_how-to/deploy/README.md (deploy entry)
docs/2_how-to/guides/README.md (guides entry - redundant with 2_how-to)
docs/3_reference/README.md (reference entry)
docs/4_explanation/README.md (explanation entry)
... (13 more READMEs)
```

**DRY Solution:**

```
docs/
├── README.md (ONLY master entry point)
│   ├── 🎯 Quick Start (3 minutes)
│   ├── 📚 Tutorials (learning paths)
│   ├── 🛠️ How-To (specific tasks)
│   ├── 📖 Reference (lookup tables)
│   └── 💡 Explanation (concepts)
│
├── 1_tutorials/README.md (tutorials index ONLY)
├── 2_how-to/README.md (tasks index ONLY)
├── 3_reference/README.md (reference index ONLY)
└── 4_explanation/README.md (concepts index ONLY)

# Delete all sub-directory READMEs (build, deploy, guides, etc.)
# Use category index instead
```

**Action:**
1. Enhance `docs/README.md` as THE universal entry point
2. Keep only category-level READMEs (1_tutorials, 2_how-to, etc.)
3. Delete sub-category READMEs (build, deploy, guides)
4. Update all internal links

---

### 6. Misplaced Reference Content (MODERATE ❌)

**Found:** Large files (1000+ lines) in wrong categories

**Examples:**
- `docs/2_how-to/guides/Environment.md` (1643 lines) → Should be `docs/3_reference/`
- `docs/2_how-to/guides/Ask_UX_User_Experience_Flows.md` (1268 lines) → Should be `docs/4_explanation/`
- `docs/4_explanation/architecture/Retrieval_System_Architecture.md` (1230 lines) → Correct location ✅

**Diátaxis Rule:**
- **Tutorials:** Learning-oriented (step-by-step)
- **How-To:** Problem-oriented (solve X)
- **Reference:** Information-oriented (lookup)
- **Explanation:** Understanding-oriented (concepts)

**Action:**
1. Move `Environment.md` to `docs/3_reference/Environment_Variables_Complete.md`
2. Move `Ask_UX_User_Experience_Flows.md` to `docs/4_explanation/ux/User_Flows.md`
3. Audit all files >400 lines for correct category

---

### 7. Duplicate Setup/Configuration Docs (CRITICAL ❌)

**Found:** Multiple setup guides for same topics

**Examples:**
```
# MCP Setup (3 versions!)
docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md (557 lines)
docs/2_how-to/MCP_SERVERS_DEPLOYMENT_GUIDE.md (501 lines)
docs/7_archive/MCP_SOTA_Open_Source_Deployment_2026-01-05.md (557 lines) ✅ Archived

# Registry Setup (2 versions)
docs/2_how-to/setup/Registry_TLS_Complete_Setup.md
docs/2_how-to/deploy/Registry_TLS_Distributed_Build_Guide.md

# K3s Setup (multiple)
docs/2_how-to/deploy/K3s_Production_Deployment_Guide.md
docs/2_how-to/deploy/K3s_Best_Practices.md
docs/2_how-to/deploy/K3s_Worker_Node_Setup.md
docs/2_how-to/deploy/K3s_Worker_Quick_Start.md
```

**DRY Solution:**

```
docs/2_how-to/setup/
├── README.md (setup index)
├── MCP_Servers.md (ONE comprehensive guide)
├── Registry_TLS.md (ONE comprehensive guide)
└── K3s_Cluster.md (ONE comprehensive guide)

# Delete:
- Duplicate MCP guides
- Duplicate Registry guides
- K3s "Best Practices" (merge into main guide)
- K3s "Worker Quick Start" (merge into main guide)
```

**Action:**
1. Merge MCP guides into ONE canonical doc
2. Merge Registry guides into ONE canonical doc
3. Create K3s master guide, delete fragments
4. Update all links

---

## Consolidation Metrics

### Before Consolidation:
- **Total Docs:** 490 active (536 with archive)
- **2_how-to:** 313 files (64% of all docs)
- **Guides in how-to:** 34 files (wrong category)
- **Quick Starts:** 30+ files (should be <5)
- **README files:** 21 (too many entry points)
- **Largest files:** 15 files >1000 lines (reference-quality content in wrong category)

### After Consolidation (Target):
- **Total Docs:** ~300 active (40% reduction)
- **2_how-to:** ~180 files (focused on tasks only)
- **Guides in how-to:** 0 files (moved to tutorials/reference)
- **Quick Starts:** 5 files (one per major category)
- **README files:** 6 (master + 5 categories)
- **Largest files:** All files <800 lines (split if needed)

---

## Action Plan (Prioritized)

### Phase 1: Critical Redundancies (Today)

**1.1 Move Root-Level Build Guide**
```bash
mv docs/2_how-to/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md \
   docs/3_reference/Multi_Arch_Build_Complete_Reference.md
```

**1.2 Consolidate MCP Guides**
```bash
# Keep: docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md (newer)
# Delete: docs/2_how-to/MCP_SERVERS_DEPLOYMENT_GUIDE.md (merge content)
# Archive: already archived (2026-01-05 version)
```

**1.3 Delete Sub-Category READMEs**
```bash
rm docs/2_how-to/build/README.md  # Content moved to category README
rm docs/2_how-to/guides/README.md  # Redundant
rm docs/2_how-to/scale/README.md   # Redundant
```

**Wait - build/README.md was just fixed!** 
- Actually KEEP `docs/2_how-to/build/README.md` (it's the DRY entry point we just created)
- Delete only truly redundant READMEs (guides, scale)

---

### Phase 2: Category Cleanup (This Week)

**2.1 Move Misplaced Reference Docs**
```bash
mv docs/2_how-to/guides/Environment.md \
   docs/3_reference/Environment_Variables_Complete.md

mv docs/2_how-to/guides/Ask_UX_User_Experience_Flows.md \
   docs/4_explanation/ux/User_Experience_Flows.md
```

**2.2 Consolidate Quick Starts**
```bash
# Enhance docs/1_tutorials/README.md as universal quick start
# Archive generic quick starts
# Keep hardware-specific: Bare_Metal, Jetson, AX8850
```

**2.3 Consolidate Deployment Guides**
```bash
# Create docs/3_reference/Deployment_Complete_Reference.md
# Merge: Application_Deployment_Guide + Developer_Deployment_Guide + K3s_Production_Deployment_Guide
# Keep only task-specific files in docs/2_how-to/deploy/
```

---

### Phase 3: Deep Cleanup (Next Week)

**3.1 Fix Registry URL Hardcoding**
- Create `docs/_includes/registry-url.md`
- Replace all 95+ hardcoded instances

**3.2 Audit Archive Ratio**
- Target: 15% archived (currently 8.5%)
- Aggressively archive outdated content

**3.3 Update Internal Links**
- Automated script to find broken links
- Update references to moved/deleted files

---

## Success Metrics

| Metric | Before | Target | Measurement |
| --- | --- | --- | --- |
| Total Active Docs | 490 | 300 | 40% reduction |
| Guides in how-to | 34 | 0 | Category correctness |
| Quick Starts | 30+ | 5 | Focus & clarity |
| README Entry Points | 21 | 6 | Navigation simplicity |
| Registry Hardcodings | 95+ | 5 | DRY compliance |
| Archive Ratio | 8.5% | 15% | Content freshness |
| Duplicate Topics | ~50 | <10 | Topic uniqueness |

---

## Implementation Notes

**Guiding Principles:**
1. **DRY:** One source of truth per topic
2. **KISS:** Simpler navigation, fewer files
3. **SOTA:** Follow Diátaxis framework strictly
4. **Sustainability:** Automated link checking, clear ownership

**Tools:**
- `grep -r` for finding duplicates
- `wc -l` for finding large files
- `find` for structural analysis
- Markdown linters for quality
- Automated link checkers (TODO)

**Risks:**
- Breaking existing links (mitigate with redirects)
- Confusion during transition (communicate clearly)
- Over-consolidation (keep balance)

---

## Next Actions

**Immediate (Today):**
1. ✅ Create this consolidation plan
2. ⏳ Move root-level build guide to reference
3. ⏳ Consolidate MCP guides (2 → 1)
4. ⏳ Delete redundant sub-category READMEs

**Short-term (This Week):**
5. ⏳ Move misplaced reference docs
6. ⏳ Consolidate quick starts
7. ⏳ Create deployment master reference

**Long-term (Next Week):**
8. ⏳ Fix registry URL hardcoding
9. ⏳ Archive outdated content (target 15%)
10. ⏳ Update all internal links

---

**Status:** DRAFT - Ready for review and execution  
**Owner:** AI Agent (Copilot)  
**Last Updated:** 2026-01-07
