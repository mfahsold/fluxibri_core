---
title: "Documentation Consolidation Plan (DRY)"
summary: "Identify and resolve duplication across 6 build/dev documentation files"
updated: 2026-01-07
---

# Documentation Consolidation Plan (DRY Principle)

## Overview

**Goal:** Consolidate 6 build/dev documentation files per DRY principle, eliminating duplication while maintaining accessibility.

**Scope:** 
- `docs/2_how-to/dev/` (4 files)
- `docs/2_how-to/build/` (2 files)

**Estimated Impact:** 
- Reduce 6 files → 3-4 focused files
- Single source of truth for each topic
- Faster maintenance and updates

---

## Current State Analysis

### Development (docs/2_how-to/dev/)

#### 1. **DX_Quick_Reference.md** (Primary)
- **Purpose:** Quick command reference for developers and LLMs
- **Scope:** 5 core DX patterns (kubectl access, deploy, build, monitor, debug)
- **Style:** Copy-paste patterns, minimal explanation
- **Audience:** Developers, AI agents (fast lookup)
- **Status:** ✅ GOOD (recently updated with registry section 3b)
- **Duplication Risk:** LOW (reference style is unique)

#### 2. **Developer_Onboarding.md** (Secondary)
- **Purpose:** Step-by-step setup for new developers
- **Scope:** 6 sections (repo access, auth, kubeconfig, registry CA, BuildKit, builds)
- **Style:** Detailed explanations, one step per section
- **Audience:** New developers (comprehensive walkthrough)
- **Status:** ⚠️ OVERLAPS with #1
- **Duplication Found:**
  - Section 3: "Cluster Access (kubeconfig)" duplicates DX_Quick_Reference section 1
  - Section 5: "Distributed BuildKit" duplicates DX_Quick_Reference section 3
  - Section 4: "Secure Registry Trust (TLS CA)" duplicates Developer_Onboarding approach
- **Action:** CONSOLIDATE — Keep as step-by-step, link to DX_Quick_Reference for quick patterns

#### 3. **HYBRID_LAPTOP_WORKFLOW.md** (Specialized)
- **Purpose:** Dual-mode development (cluster worker vs local master)
- **Scope:** Mode switching, configuration, troubleshooting
- **Style:** Specialized workflow documentation
- **Audience:** Multi-machine developers
- **Status:** ✅ GOOD (no overlap, specific use case)
- **Action:** KEEP AS-IS (specialized, not duplicate)

#### 4. [Potential] Other dev docs?
- Checked: HYBRID_LAPTOP_WORKFLOW.md (specialized)
- No other major files in dev/ subdirectory

---

### Build (docs/2_how-to/build/)

#### 1. **README.md** (Primary)
- **Purpose:** Single entry point for build documentation
- **Scope:** Quick 3-minute start, common mistakes, help resources
- **Style:** Quick reference with links
- **Audience:** Developers wanting quick start
- **Status:** ✅ GOOD (adequate entry point)
- **Duplication Risk:** LOW (high-level only)

#### 2. **Distributed_Build_Deploy_Guide.md** (Secondary)
- **Purpose:** Complete guide for multi-arch builds and deployment
- **Scope:** Architecture, registry, build process, deploy process, troubleshooting, workflows
- **Style:** Detailed, comprehensive
- **Audience:** Developers and DevOps engineers
- **Status:** ⚠️ LIKELY DUPLICATES build/README.md at high level
- **Duplication Found:**
  - Quick start section duplicates README.md approach
  - Architecture section could be referenced from README.md
- **Action:** CONSOLIDATE — Keep as comprehensive reference, README.md links to it

#### 3. **NextJS_Distributed_Build_Troubleshooting.md** (Specialized)
- **Purpose:** Next.js-specific build issues (cache importer, next-intl)
- **Scope:** BuildKit registry caching, next-intl instrumentation
- **Style:** Problem-solution pairs
- **Audience:** Next.js developers
- **Status:** ✅ GOOD (specialized, no general duplication)
- **Action:** KEEP AS-IS (specialized for pxltshirt issue #3264)

---

## Duplication Matrix

| Topic | DX_Quick_Ref | Dev_Onboarding | Distributed_Build | Build_README | NextJS |
|-------|--------------|-----------------|-------------------|--------------|--------|
| kubeconfig setup | ✅ | ✅ DUPLICATE | - | - | - |
| docker buildx | ✅ | ✅ DUPLICATE | ✅ DUPLICATE | - | ✅ related |
| registry config | ✅ | ✅ (CA section) | ✅ | - | ✅ |
| multi-arch patterns | ✅ | ✅ | ✅ | - | - |
| deploy workflow | ✅ | - | ✅ | - | - |
| cluster topology | - | - | ✅ | - | - |
| troubleshooting | ✅ | - | ✅ | - | ✅ |

---

## Consolidation Strategy

### Phase 1: Documentation Hierarchy (Clear)

**Tier 1 — Entry Points:**
- `docs/2_how-to/dev/DX_Quick_Reference.md` (quick patterns, all developers)
- `docs/2_how-to/build/README.md` (build entry point)

**Tier 2 — Step-by-Step:**
- `docs/2_how-to/dev/Developer_Onboarding.md` (full setup walkthrough)
- `docs/2_how-to/build/Distributed_Build_Deploy_Guide.md` (full build guide)

**Tier 3 — Specialized:**
- `docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md` (dual-mode development)
- `docs/2_how-to/build/NextJS_Distributed_Build_Troubleshooting.md` (Next.js builds)

### Phase 2: Refactor Tier 2 Files

**Developer_Onboarding.md Changes:**
1. Keep section structure (1-6 sequential steps)
2. For sections overlapping DX_Quick_Reference (3, 5):
   - Replace detailed code with: "See [DX_Quick_Reference section X](DX_Quick_Reference.md#X) for pattern"
   - Keep explanation of *why* and *when* to use
3. Example refactor (Section 3 — Cluster Access):
   ```markdown
   ## 3) Cluster Access (kubeconfig) — The Canonical Way
   
   **Problem & Solution:** See [DX_Quick_Reference section 1](DX_Quick_Reference.md#1-kubectl-access-any-node--cluster)
   
   **Why this matters for onboarding:**
   - [explanation of importance]
   - [mention cluster-wide setup if relevant]
   - Link to: [update-kubeconfig-all-nodes.sh](...)
   ```

**Distributed_Build_Deploy_Guide.md Changes:**
1. Reduce "Quick Start" section (link to README.md instead)
2. Keep comprehensive sections (Architecture, Registry Config, Build/Deploy Process, Workflows)
3. Add at top: "Quick start? See [build/README.md](README.md)"

### Phase 3: Update README.md Files

**build/README.md Improvements:**
1. Add explicit links to:
   - DX_Quick_Reference (build patterns)
   - Distributed_Build_Deploy_Guide (comprehensive)
   - NextJS_Distributed_Build_Troubleshooting (Next.js specific)
2. Expand "help resources" section

**dev/README.md (Create if missing):**
1. Similar structure to build/README.md
2. Link to:
   - DX_Quick_Reference (patterns)
   - Developer_Onboarding (full setup)
   - HYBRID_LAPTOP_WORKFLOW (multi-machine)

---

## Implementation Plan

### Step 1: Refactor Developer_Onboarding.md
**Objective:** Reduce duplication with DX_Quick_Reference

**Changes:**
- Section 3 (kubeconfig): Replace detailed code with link to DX_Quick_Reference
- Section 5 (BuildKit): Replace quick commands with link to DX_Quick_Reference
- Keep: Problem statement, why it matters, onboarding-specific context
- Add: Clear links with context ("For quick reference, see...")

**Time estimate:** 30 minutes

### Step 2: Improve build/README.md
**Objective:** Better entry point with clear links

**Changes:**
- Add "What's your use case?" decision tree
- Link to Distributed_Build_Deploy_Guide (comprehensive)
- Link to NextJS_Distributed_Build_Troubleshooting (Next.js)
- Keep quick start, add links to full guides

**Time estimate:** 20 minutes

### Step 3: Update Distributed_Build_Deploy_Guide.md
**Objective:** Reduce quick-start duplication

**Changes:**
- Reduce "Quick Start" section to 3 lines
- Add link: "For 5-minute quick start, see [README.md](README.md)"
- Keep all comprehensive sections

**Time estimate:** 15 minutes

### Step 4: Create dev/README.md (if missing)
**Objective:** Entry point for development docs

**Changes:**
- Create file with similar structure to build/README.md
- Link to DX_Quick_Reference, Developer_Onboarding, HYBRID_LAPTOP_WORKFLOW
- Add decision tree ("Are you a new developer?" "Do you work on multiple machines?")

**Time estimate:** 20 minutes

### Step 5: Validation
**Objective:** Ensure no regressions

**Tasks:**
- Verify all links work (relative paths correct)
- Spot-check that refactored sections still make sense
- Confirm no important content lost in consolidation

**Time estimate:** 15 minutes

---

## Expected Outcomes

### Before Consolidation
- 6 files with overlapping content
- 50-100 lines of duplicate kubeconfig setup instructions
- 30-50 lines of duplicate docker buildx patterns
- Developers uncertain which doc to consult
- LLMs may cite conflicting instructions

### After Consolidation
- 6 files with clear roles (no overlap)
- Single source of truth: DX_Quick_Reference
- Onboarding file links to patterns, not duplicates them
- Build guide links to README entry point
- Clear hierarchy: entry points → comprehensive → specialized
- Faster maintenance (one place to update each pattern)

---

## Success Criteria

✅ Completed when:
1. Developer_Onboarding.md refactored (duplication removed, links added)
2. build/README.md improved (links added, decision tree)
3. Distributed_Build_Deploy_Guide.md updated (quick-start reduced)
4. dev/README.md created (if missing)
5. All links verified working
6. No content lost (only reorganized)
7. Front matter updated (summary, updated date)

---

## Notes

- **Not in scope:** AGENTS_V2.md, copilot-instructions.md (these are archival/reference, intentional duplication is okay for these)
- **Special case:** NextJS_Distributed_Build_Troubleshooting.md is specialized, keep separate
- **Future:** Consider converting build/README.md to `docs/index.md` style (single source for all build docs)
- **Links:** Use relative paths `[text](file.md#section)` for cross-repo linking

---

**Status:** Ready for implementation  
**Owner:** AI Agent  
**Updated:** 2026-01-07
