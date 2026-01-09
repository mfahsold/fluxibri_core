---
title: "Documentation Refactoring Plan - DRY/KISS Edition"
summary: "Radikale Vereinfachung der Developer-Docs (595 → ~50 Dateien)"
updated: 2026-01-09
status: "Proposed - Needs Review"
---

# Documentation Refactoring Plan

## 🎯 Ziel

**Von:** 595 Markdown-Dateien, 3 Index-Dateien, unklare Entry Points  
**Nach:** ~50 essenzielle Docs, 1 klarer Entry Point, DRY-konform

**Philosophie:** Ein neuer Dev sollte in **5 Minuten produktiv** sein, nicht nach 2 Stunden Dokumentations-Archäologie.

---

## 📊 Problem-Analyse

### Quantitative Probleme
- **595 Dateien** in `docs/` (zu viele)
- **12 Top-Level MDs** im Root (zu viele Entry Points)
- **4+ Quickstart Guides** (Redundanz)
- **3 Developer Onboarding Docs** (Verwirrung)
- **20+ "Complete" Guides** (zu detailliert für Einstieg)

### Qualitative Probleme
1. **Zirkelbezüge:** README → AGENTS → DX_Quick → Developer_Onboarding → DX_Quick (Loop!)
2. **Dokumentations-Inflation:** Jede neue Feature = neues 200-Zeilen-Dokument
3. **No Single Source of Truth:** 3 verschiedene Erklärungen für Kubeconfig Setup
4. **Fehlende Hierarchie:** Alles ist "wichtig" (nichts ist wichtig)

---

## ✅ Solution: 3-Tier Documentation System

### Tier 1: Entry Point (1 File) ✨

**File:** `README.md` (Root)

**Inhalt:**
```markdown
# Fluxibri - Sovereign AI Infrastructure

## 🚀 Quick Start (< 5 Minutes)

**New Developer?** Run this:
```bash
git clone git@github.com:mfahsold/fluxibri_core.git
cd fluxibri_core
bash scripts/onboard.sh  # Automated setup
```

**Deploying?** See [DEPLOY.md](docs/DEPLOY.md)  
**Developing?** See [DEVELOP.md](docs/DEVELOP.md)  
**Operating?** See [OPERATE.md](docs/OPERATE.md)

**Architecture & Concepts:** [ARCHITECTURE.md](ARCHITECTURE.md)  
**AI Agents (Copilot/Claude):** [AGENTS_V2.md](../AGENTS_V2.md) ✅ CANONICAL

---

## 📚 Full Documentation

Browse by use case: [docs/index.md](docs/index.md)
```

**Changes:**
- ✅ COMPLETED: `AGENTS.md` archived (AGENTS_V2.md is canonical)
- ❌ DELETE: `docs/README.md` (redundant with docs/index.md)
- ✅ KEEP: Clear 3-verb structure (Deploy, Develop, Operate)

---

### Tier 2: Role-Based Guides (3 Files) 📘

Replace **all** quickstart/onboarding docs with:

#### `docs/DEPLOY.md` (300 lines max)
**Target:** Operators deploying fresh cluster

**Sections:**
1. Prerequisites (hardware, network)
2. Control Plane Setup (K3s install)
3. Worker Nodes (join cluster)
4. Essential Services (registry, DNS, monitoring)
5. Validation (smoke tests)

**Replaces:**
- docs/1_tutorials/quickstart_tldr.md
- docs/2_how-to/quickstart/*
- docs/2_how-to/deploy/single-node-quickstart.md
- FULL_STACK_DEPLOYMENT_PLAN.md

---

#### `docs/DEVELOP.md` (250 lines max)
**Target:** Developers building features

**Sections:**
1. First-Time Setup (5 min automated script)
2. Build Workflow (multi-arch images)
3. Deploy Workflow (kubectl apply patterns)
4. Testing (pre-commit, smoke tests)
5. Common Tasks (update service, add MCP server)

**Replaces:**
- docs/2_how-to/dev/Developer_Onboarding.md
- docs/2_how-to/dev/Developer_Workflow_DRY.md
- docs/2_how-to/dev/DX_Quick_Reference.md (fold key commands)
- docs/2_how-to/dev/MCP_Developer_Setup.md

---

#### `docs/OPERATE.md` (200 lines max)
**Target:** Cluster operators (day 2+)

**Sections:**
1. Monitoring (Prometheus, Grafana, Kepler)
2. Troubleshooting (common errors → fixes)
3. Maintenance (updates, backups)
4. Security (pod policies, network policies)
5. Scaling (add nodes, resource limits)

**Replaces:**
- docs/2_how-to/ops/* (consolidate)
- docs/5_development/PRODUCTION_READINESS_AUDIT.md
- docs/5_development/RESOURCE_MANAGEMENT_AUDIT.md

---

### Tier 3: Reference & Deep Dives (Diátaxis) 📚

**Keep Diátaxis structure BUT:**
- ✅ **Consolidate redundant guides**
- ✅ **Archive superseded docs** (docs/7_archive/)
- ✅ **Link from Tier 2, not standalone**

**Example Consolidation:**

#### Multi-Arch Builds
**Before:** 3 separate docs
- `DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md` (700 lines)
- `Cross_Platform_Build_Guide.md`
- `Multi_Arch_Build_Complete_Reference.md`

**After:** 1 reference doc
- `docs/3_reference/Multi_Arch_Build.md` (300 lines)
  - Quick patterns (50 lines)
  - Troubleshooting (100 lines)
  - Advanced (150 lines)

#### Registry Setup
**Before:** 4 separate docs
- `Registry_TLS_Complete_Setup.md` (600 lines!)
- `Private_Registry_Configuration.md`
- `REGISTRY_BUILD_QUICKREF.md`
- Sections in DX_Quick_Reference

**After:** 1 reference doc
- `docs/3_reference/Registry.md` (200 lines)
  - Quick setup (HTTP, 50 lines)
  - TLS setup (optional, 100 lines)
  - Troubleshooting (50 lines)

---

## 🗂️ New Structure (50 Essential Files)

```
fluxibri_core/
├── README.md                  ← SINGLE entry point
├── ARCHITECTURE.md            ← Architecture concepts
├── AGENTS.md                  ← AI agent guidelines (fold AGENTS_V2)
├── CHANGELOG.md
│
├── docs/
│   ├── index.md               ← Browse by use case
│   │
│   ├── DEPLOY.md              ← Operator deployment guide
│   ├── DEVELOP.md             ← Developer workflow
│   ├── OPERATE.md             ← Day-2 operations
│   │
│   ├── 1_tutorials/           ← Learning-oriented (3-5 files)
│   │   ├── Getting_Started.md
│   │   ├── First_Service.md
│   │   └── GPU_Inference.md
│   │
│   ├── 2_how-to/              ← Task recipes (15-20 files)
│   │   ├── Add_Node.md
│   │   ├── Deploy_MCP_Server.md
│   │   ├── Setup_Monitoring.md
│   │   └── Troubleshoot_Registry.md
│   │
│   ├── 3_reference/           ← API/CLI lookups (10-15 files)
│   │   ├── Registry.md        ← Consolidated (4→1)
│   │   ├── Multi_Arch_Build.md ← Consolidated (3→1)
│   │   ├── Kubernetes_Objects.md
│   │   └── Environment_Variables.md
│   │
│   ├── 4_explanation/         ← Concepts (10 files)
│   │   ├── Distributed_Inference.md
│   │   ├── Energy_Aware_Scheduling.md
│   │   └── Multi_Arch_Challenges.md
│   │
│   ├── 5_development/         ← Contributor guides (5 files)
│   │   ├── Testing.md
│   │   ├── Code_Standards.md
│   │   └── Documentation_Guide.md
│   │
│   ├── 6_business/            ← Product/strategy (3 files)
│   │
│   └── 7_archive/             ← Historical (everything else)
│       ├── 2025/
│       └── 2026/
│
└── scripts/
    ├── onboard.sh             ← NEW: Automated developer setup
    └── dev-quickstart.sh      ← Rename/simplify
```

---

## 📋 Implementation Plan

### Week 1: Foundation (High Priority)

**Day 1-2: Create Tier 2 Guides**
- [ ] Create `docs/DEPLOY.md` (consolidate 10+ deployment docs)
- [ ] Create `docs/DEVELOP.md` (consolidate 5+ dev guides)
- [ ] Create `docs/OPERATE.md` (consolidate ops docs)

**Day 3: Simplify Entry Point**
- [ ] Rewrite `README.md` (3-verb structure)
- [ ] Delete `AGENTS_V2.md` → fold into `AGENTS.md`
- [ ] Delete `docs/README.md` (redundant)

**Day 4: Automated Onboarding**
- [ ] Create `scripts/onboard.sh` (one-command setup)
- [ ] Test on fresh Ubuntu 24.04 VM
- [ ] Document prerequisites

**Day 5: Archive Old Docs**
- [ ] Move superseded docs to `docs/7_archive/2025/`
- [ ] Update all internal links
- [ ] Test broken link checker

---

### Week 2: Consolidation (Medium Priority)

**Day 1-2: Consolidate Reference Docs**
- [ ] Registry: 4 docs → 1 (`docs/3_reference/Registry.md`)
- [ ] Multi-Arch: 3 docs → 1 (`docs/3_reference/Multi_Arch_Build.md`)
- [ ] MCP: 4 docs → 1 (`docs/3_reference/MCP_Servers.md`)

**Day 3-4: Prune Redundant How-Tos**
- [ ] Identify duplicates (quickstart, onboarding, setup)
- [ ] Keep best version, archive rest
- [ ] Update cross-references

**Day 5: Update AI Agent Instructions**
- [ ] Update `.github/copilot-instructions.md`
- [ ] Update `AGENTS.md` (new doc structure)
- [ ] Test with Copilot/Claude/Cursor

---

### Week 3: Validation (Low Priority)

**Day 1-2: Fresh User Testing**
- [ ] Recruit 2-3 volunteers (new to Fluxibri)
- [ ] Watch them follow `README.md → DEVELOP.md`
- [ ] Collect friction points

**Day 3: Fix Gaps**
- [ ] Address user feedback
- [ ] Add missing troubleshooting steps
- [ ] Improve command examples

**Day 4-5: Documentation QA**
- [ ] Run link checker (`make check-docs`)
- [ ] Verify all code examples work
- [ ] Update last-modified dates

---

## 🎯 Success Metrics

**Before Refactoring:**
- Time to first deployment: **2-4 hours** (reading docs)
- Developer confusion: **High** (3 onboarding guides)
- Maintenance burden: **595 files** to keep updated

**After Refactoring:**
- Time to first deployment: **< 30 minutes** (automated script)
- Developer confusion: **Low** (clear 3-guide structure)
- Maintenance burden: **~50 files** (90% reduction)

**Target User Journey:**
```
New Dev → README.md → docs/DEVELOP.md → scripts/onboard.sh → kubectl get pods
         (1 min)       (5 min)           (10 min)             (productive!)
```

---

## ⚠️ Risks & Mitigation

### Risk: Breaking Existing Workflows
**Mitigation:** 
- Keep old docs in `7_archive/` with redirects
- Gradual migration (3 weeks)
- Announce in Slack/Email before changes

### Risk: Information Loss
**Mitigation:**
- Archive everything (never delete permanently)
- Keep detailed git history
- Document what was consolidated where

### Risk: AI Agent Confusion
**Mitigation:**
- Update `.github/copilot-instructions.md` FIRST
- Test with real agents before merging
- Keep `AGENTS.md` as stable anchor

---

## 📚 Appendix: Consolidation Mapping

### Files to Delete (Move to Archive)

**Top-Level:**
```
❌ AGENTS_V2.md           → Fold into AGENTS.md
❌ BARE_METAL_OPTIMIZATION_FILE_INDEX.md → Section in OPERATE.md
❌ DISTRIBUTED_INFERENCE_READY.md → Section in ARCHITECTURE.md
❌ FULL_STACK_DEPLOYMENT_PLAN.md → DEPLOY.md
❌ GPU_DEPLOYMENT_STATUS.md → Section in ARCHITECTURE.md
❌ INFERENCE_TEST_RESULTS.md → docs/7_archive/
❌ NEXT_STEPS_CHECKLIST.md → DEPLOY.md (validation section)
❌ QUICK_REFERENCE.md → Fold into DEVELOP.md
```

**docs/ Redundant:**
```
❌ docs/README.md → Redundant with docs/index.md
❌ docs/1_tutorials/quickstart_tldr.md → DEPLOY.md
❌ docs/2_how-to/dev/Developer_Onboarding.md → DEVELOP.md
❌ docs/2_how-to/dev/Developer_Workflow_DRY.md → DEVELOP.md
❌ docs/2_how-to/dev/DX_Quick_Reference.md → DEVELOP.md (command section)
❌ docs/2_how-to/dev/MCP_Developer_Setup.md → docs/3_reference/MCP_Servers.md
❌ docs/2_how-to/deploy/single-node-quickstart.md → DEPLOY.md
❌ docs/2_how-to/setup/Registry_TLS_Complete_Setup.md (600 lines!) → docs/3_reference/Registry.md (200 lines)
```

**docs/ Consolidate:**
```
3→1: Multi-Arch Build Guides
  - DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md
  - Cross_Platform_Build_Guide.md
  - Multi_Arch_Build_Complete_Reference.md
  → docs/3_reference/Multi_Arch_Build.md

4→1: Registry Guides
  - Registry_TLS_Complete_Setup.md
  - Private_Registry_Configuration.md
  - REGISTRY_BUILD_QUICKREF.md
  - REGISTRY_SECURITY_BACKUP.md
  → docs/3_reference/Registry.md

4→1: MCP Server Guides
  - MCP_Developer_Setup.md
  - MCP_Deployment_Status.md
  - MCP_SERVERS_DEPLOYMENT_GUIDE.md
  - core/mcp-servers/README.md
  → docs/3_reference/MCP_Servers.md
```

---

## 🔄 Review & Feedback

**Reviewers:**
- @mfahsold (Author, final approval)
- AI Agents (Copilot, Claude) - test usability
- 2-3 external developers (fresh eyes)

**Questions for Review:**
1. Is the 3-guide structure (DEPLOY/DEVELOP/OPERATE) clear?
2. Are we losing critical information in consolidation?
3. Should AGENTS.md stay in root or move to docs/?
4. Is 50 files still too many? (Target: 30?)

**Feedback Deadline:** 2026-01-12 (3 days)

---

**Last Updated:** 2026-01-09  
**Status:** Proposal - Needs Review  
**Impact:** High (affects all developers)  
**Effort:** 3 weeks (gradual migration)
