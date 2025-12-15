---
title: "Documentation Restructuring Plan - Single Source of Truth"
summary: Comprehensive plan to streamline Fluxibri documentation following State-of-the-Art 2025 practices
updated: 2025-11-26
---

# Documentation Restructuring Plan

## Executive Summary

This plan restructures Fluxibri documentation to follow **State-of-the-Art 2025 best practices** with a strict **Single-Source-of-Truth (SSOT)** approach using the proven **Diátaxis framework**.

**Timeline**: 3-4 weeks
**Effort**: ~40-60 hours
**Impact**: Reduced duplication, improved findability, better maintainability

---

## 🎯 Goals

1. **Eliminate Redundancy**: Remove all duplicate content across documentation
2. **Single-Source-of-Truth**: Each piece of information exists exactly once
3. **Consistent Structure**: Follow Diátaxis framework religiously
4. **Archive Management**: Consolidate historical content into organized archive
5. **Streamline AGENTS.md**: Reduce from 636 lines to ~150 lines of pure guidelines
6. **Mission/Vision Clarity**: Ensure current Mission, Vision, Approach are clearly documented

---

## 📊 Current State Analysis

### Major Issues Identified

#### 1. Massive Redundancy
- **Testing docs**: `docs/testing/` + `docs/technical/tests/` + `docs/tests/` (symlink)
- **Architecture docs**: `docs/architecture/` + `docs/4_explanation/architecture/`
- **Operations docs**: `docs/operations/` + `docs/operational/` + `docs/how-to/ops/` + `docs/how-to/operations/` + `docs/2_how-to/ops/`
- **Optimization docs**: `docs/optimization/` + `docs/optimizations/` + `docs/3_reference/performance/optimization/`
- **Monitoring docs**: `docs/monitoring/` + `docs/how-to/monitor/` + `docs/how-to/monitoring/` + `docs/5_development/observability/`

#### 2. Inconsistent Navigation
- Multiple index files: `index.md`, `Documentation_Map.md`, various `README.md`
- Symlinks used inconsistently (`docs/archive` → `general/archive`, `docs/status` → `general/status`)
- No clear entry point hierarchy

#### 3. Overloaded AGENTS.md
- **Current**: 636 lines mixing guidelines with technical troubleshooting
- **Should be**: ~150 lines of pure agent contribution guidelines
- Contains content that belongs in separate docs (TLS setup, Docker networking, Model mapping, etc.)

#### 4. Scattered Archives
- `docs/archive/` (symlink)
- `docs/general/archive/`
- `docs/plans/archive/`
- No consistent archival policy

#### 5. Directory Structure Bloat
- **130 subdirectories** under `docs/`
- Many overlapping or redundant categories
- Unclear boundaries between categories

---

## 🏗️ Target Architecture

### Diátaxis-Based Structure

```
docs/
├── README.md                    # Entry point with Mission/Vision/Quick Links
├── index.md                     # Canonical Diátaxis navigation hub (SSOT)
│
├── 1_tutorials/                 # Learning-oriented (step-by-step learning)
│   ├── quickstart_tldr.md      # 5-minute quick start
│   ├── first_deployment.md     # Complete first deployment tutorial
│   ├── first_model.md          # Adding your first model
│   └── cline_setup.md          # Setting up Cline integration
│
├── 2_how-to/                    # Goal-oriented (practical tasks)
│   ├── deploy/                 # Deployment guides
│   │   ├── local_docker.md
│   │   ├── k3s_production.md
│   │   ├── worker_nodes.md
│   │   └── kubeai_setup.md
│   ├── configure/              # Configuration tasks
│   │   ├── environment.md
│   │   ├── models.md
│   │   └── tls.md
│   ├── integrate/              # Integration guides
│   │   ├── openwebui.md
│   │   ├── cline.md
│   │   └── api_clients.md
│   ├── monitor/                # Monitoring tasks
│   │   ├── prometheus.md
│   │   ├── grafana.md
│   │   └── health_checks.md
│   ├── troubleshoot/           # Problem-solving
│   │   ├── common_issues.md
│   │   ├── docker_networking.md
│   │   ├── tls_debugging.md
│   │   └── performance.md
│   └── optimize/               # Performance optimization
│       ├── cascade_tuning.md
│       ├── gpu_allocation.md
│       └── warp_core.md
│
├── 3_reference/                # Information-oriented (specifications)
│   ├── api/                    # API specifications
│   │   ├── openai_compatible.md
│   │   ├── grpc_endpoints.md
│   │   └── webhooks.md
│   ├── config/                 # Configuration reference
│   │   ├── environment_vars.md
│   │   ├── docker_compose.md
│   │   └── k3s_manifests.md
│   ├── cli/                    # CLI command reference
│   │   ├── fluxibri_commands.md
│   │   └── generated/          # Auto-generated CLI docs
│   ├── metrics/                # Metrics reference
│   │   ├── prometheus_metrics.md
│   │   └── grafana_dashboards.md
│   └── architecture/           # Architecture specs
│       ├── components.md
│       ├── data_flow.md
│       └── protocols.md
│
├── 4_explanation/              # Understanding-oriented (concepts)
│   ├── architecture/           # Architectural explanations
│   │   ├── ARCHITECTURE_CURRENT.md  # Main architecture doc
│   │   ├── kubeai_integration.md
│   │   ├── petals_swarm.md
│   │   └── cascade_orchestration.md
│   ├── concepts/               # Core concepts
│   │   ├── single_source_of_truth.md
│   │   ├── energy_aware_scheduling.md
│   │   ├── adaptive_retrieval.md
│   │   └── latent_reasoning.md
│   ├── design_decisions/       # Why we made specific choices
│   │   ├── kubeai_over_llmd.md
│   │   ├── markdown_over_sphinx.md
│   │   └── cascade_strategy.md
│   └── comparisons/            # Fluxibri vs alternatives
│       ├── vs_ollama.md
│       ├── vs_vllm.md
│       └── vs_ray_serve.md
│
├── 5_development/              # Developer-specific docs
│   ├── contributing.md         # How to contribute
│   ├── testing_guide.md        # Running tests
│   ├── build_system.md         # Build process
│   ├── code_style.md           # Code conventions
│   └── release_process.md      # Release workflow
│
├── 6_business/                 # Business & strategy docs
│   ├── vision.md               # Business vision
│   ├── roadmap.md              # Product roadmap
│   ├── prd.md                  # Product Requirements Document
│   ├── marketing/              # Marketing materials
│   ├── finance/                # Financial docs
│   └── legal/                  # Legal documents (NDA, licenses)
│
├── 7_archive/                  # Historical documentation
│   ├── 2025_11_cluster/        # Nov 2025 cluster work
│   ├── 2025_10_phase2/         # Oct 2025 phase 2
│   ├── legacy_llmd/            # Legacy llm-d docs
│   └── deprecated/             # Deprecated features
│
└── assets/                     # Shared assets
    ├── images/
    ├── diagrams/
    └── css/
```

---

## 🔧 State-of-the-Art 2025 Practices

### 1. Single-Source-of-Truth (SSOT)
- **Each piece of information exists exactly once**
- Use references/links instead of duplication
- Canonical location for each topic clearly defined

### 2. Documentation as Code
- All docs in Git version control ✅ (already done)
- Front matter with metadata (title, summary, updated) ✅ (enforced by pre-commit)
- Markdown format ✅ (per user preference)

### 3. Living Documentation
- Auto-generate where possible (CLI docs, API specs)
- Front matter `updated` field tracks freshness
- Regular audits to remove stale content

### 4. Style Guide & Standards
- Consistent tone and voice
- Clear heading hierarchy
- Code examples with proper syntax highlighting
- Architecture diagrams in SVG format

### 5. User-Centered Architecture
- **Diátaxis framework** separates by user need, not by technical category
- Clear paths for different user personas (developers, operators, business)
- Progressive disclosure (quick start → complete guides → deep dives)

### 6. Continuous Feedback
- Each doc includes "Was this helpful?" section
- Link to GitHub issues for feedback
- Regular doc reviews in sprint planning

---

## 📋 Detailed Migration Plan

### Phase 1: Preparation (Week 1)

#### Task 1.1: Audit Current Content
- [ ] Inventory all markdown files (already done)
- [ ] Identify duplicates and mark canonical version
- [ ] List outdated content for archival
- [ ] Map current → target location for each doc

#### Task 1.2: Create Target Structure
- [ ] Create new directory structure
- [ ] Set up templates for each Diátaxis category
- [ ] Create `docs/README.md` with navigation guide
- [ ] Update `docs/index.md` as canonical hub

#### Task 1.3: Establish Content Guidelines
- [ ] Document the new structure in `docs/5_development/documentation_guide.md`
- [ ] Create decision tree: "Where does my doc go?"
- [ ] Define deprecation/archival policy
- [ ] Set up doc review process

---

### Phase 2: Core Content Migration (Week 2)

#### Task 2.1: Migrate Tutorials
**Source** → **Target**
- `docs/how-to/quickstart/quickstart_tldr.md` → `docs/1_tutorials/quickstart_tldr.md`
- `docs/testing/CLINE_QUICKSTART.md` → `docs/1_tutorials/cline_setup.md`
- Create new: `docs/1_tutorials/first_deployment.md` (comprehensive beginner tutorial)

#### Task 2.2: Consolidate How-To Guides
**Merge & Deduplicate:**
- `docs/how-to/*` → `docs/2_how-to/*` (keep existing structure mostly)
- **Eliminate**: `docs/operations/`, `docs/operational/`
- **Eliminate**: `docs/monitoring/` (merge into `docs/2_how-to/monitor/`)
- **Eliminate**: `docs/optimization/`, `docs/optimizations/` (merge into `docs/2_how-to/optimize/`)

#### Task 2.3: Consolidate Reference Docs
**Merge:**
- `docs/reference/*` → `docs/3_reference/*`
- `docs/3_reference/*` → `docs/3_reference/*`
- Keep auto-generated docs under `docs/3_reference/generated/`

#### Task 2.4: Migrate Explanations
**Source** → **Target**
- `docs/4_explanation/architecture/ARCHITECTURE_CURRENT.md` → `docs/4_explanation/architecture/ARCHITECTURE_CURRENT.md`
- `docs/4_explanation/concepts/*` → `docs/4_explanation/concepts/*`
- `docs/architecture/*` → Archive (duplicate of technical/architecture)

---

### Phase 3: Special Cases (Week 3)

#### Task 3.1: Refactor AGENTS.md
**Current**: 636 lines
**Target**: ~150 lines

**Keep in AGENTS.md** (core guidelines only):
- Scope and Precedence
- Required Workflow (tests, pre-commit, static checks)
- Documentation & Style (front matter rules)
- Changelog & Backlog policy
- Code Quality Standards (reference to .clinerules/)
- Integration specifics (ONE LINE each with link to detailed doc)

**Move out of AGENTS.md:**
- TLS troubleshooting → `docs/2_how-to/troubleshoot/tls_debugging.md`
- Docker networking patterns → `docs/2_how-to/configure/docker_networking.md`
- Model name mapping → `docs/3_reference/config/model_mapping.md`
- Configuration patterns → `docs/2_how-to/configure/environment.md`
- Build configuration → `docs/3_reference/config/build_system.md`
- All troubleshooting sections → `docs/2_how-to/troubleshoot/`

**New AGENTS.md structure:**
```markdown
---
title: "Repo Agent Guidelines"
summary: Canonical rules for automated contributors
updated: 2025-11-26
---

## 1. Scope and Precedence
[2-3 sentences]

## 2. Required Workflow
- Tests: [1 sentence + link]
- Pre-commit: [1 sentence + link]
- Static checks: [1 sentence + link]

## 3. Documentation Standards
- Front matter: [requirements]
- Style: [link to style guide]

## 4. Code Quality
- Reference: See `.clinerules/` for enforceable standards
- Link: `docs/5_development/code_quality.md`

## 5. Integration Patterns
Each integration ONE LINE + link to detailed doc:
- Multi-Node Deployment: See `docs/2_how-to/deploy/k3s_production.md`
- Environment Config: See `docs/2_how-to/configure/environment.md`
- TLS Setup: See `docs/2_how-to/configure/tls.md`
- Docker Networking: See `docs/2_how-to/configure/docker_networking.md`
[etc.]
```

#### Task 3.2: Consolidate Archives
**Create**: `docs/7_archive/`

**Merge into archive:**
- `docs/general/archive/cluster_2025_11/` → `docs/7_archive/2025_11_cluster/`
- `docs/general/archive/legacy/` → `docs/7_archive/legacy_llmd/`
- `docs/plans/archive/` → `docs/7_archive/deprecated_plans/`
- All time-stamped reports older than 3 months

**Archive policy:**
```markdown
# Archive Policy

Content is archived when:
1. **Time-based**: Status reports/logs older than 3 months
2. **Superseded**: Replaced by newer version (e.g., old architecture docs)
3. **Deprecated**: Features no longer supported (e.g., llm-d)

Archived content:
- Remains searchable
- Clearly marked with deprecation notice
- Links updated to point to current version
- Moved to `docs/7_archive/YYYY_MM_topic/`
```

#### Task 3.3: Eliminate Symlinks
**Current symlinks:**
- `docs/archive/` → `general/archive/`
- `docs/status/` → `general/status/`
- `docs/benchmarks/` → `technical/benchmarks/`
- `docs/tests/` → `technical/tests/`

**Decision**: Eliminate symlinks, use direct paths
- Simpler structure
- No confusion about canonical location
- Better cross-platform compatibility

---

### Phase 4: Content Updates (Week 3-4)

#### Task 4.1: Update Mission/Vision/Approach
**Location**: `README.md` (already good!)

**Ensure clarity:**
- ✅ Mission: Production-ready, distributed AI orchestration platform
- ✅ Vision: KubeAI (production tier) + optional Petals (experimental tier)
- ✅ Approach: OpenAI-compatible, cascade orchestration, energy-aware, observable

**Add cross-reference**: `docs/4_explanation/vision.md` (detailed expansion)

#### Task 4.2: Update All Navigation
- [ ] Update `README.md` quick links to new paths
- [ ] Rewrite `docs/index.md` with clean Diátaxis navigation
- [ ] **Eliminate** `docs/general/Documentation_Map.md` (redundant)
- [ ] Update all internal links across documentation

#### Task 4.3: Create Missing Docs
Based on SOTA 2025 best practices:

**New docs to write:**
1. `docs/1_tutorials/first_deployment.md` - Complete beginner tutorial
2. `docs/2_how-to/configure/docker_networking.md` - Moved from AGENTS.md
3. `docs/2_how-to/configure/tls.md` - Consolidated TLS guide
4. `docs/2_how-to/troubleshoot/tls_debugging.md` - Moved from AGENTS.md
5. `docs/3_reference/config/model_mapping.md` - Moved from AGENTS.md
6. `docs/4_explanation/vision.md` - Expanded Mission/Vision/Approach
7. `docs/4_explanation/design_decisions/` - Why we made specific choices
8. `docs/5_development/documentation_guide.md` - How to write docs

#### Task 4.4: Add Feedback Mechanisms
Add to each doc footer:
```markdown
---

## Feedback

Was this page helpful? [Yes](link) / [No](link)

Found an error? [Open an issue](https://github.com/mfahsold/fluxibri_core/issues/new?title=Docs:%20[PAGE_TITLE])
```

---

### Phase 5: Validation & Cleanup (Week 4)

#### Task 5.1: Validate Structure
- [ ] Run automated link checker
- [ ] Verify all front matter is valid
- [ ] Check for orphaned files
- [ ] Ensure all referenced files exist

#### Task 5.2: Update Documentation Tooling
- [ ] Update pre-commit hooks for new structure
- [ ] Update search indices
- [ ] Test documentation build (if using any generators)

#### Task 5.3: Team Review
- [ ] Present new structure to team
- [ ] Gather feedback
- [ ] Make final adjustments
- [ ] Document migration in CHANGELOG.md

#### Task 5.4: Cleanup Old Structure
- [ ] Remove old redundant directories
- [ ] Remove symlinks
- [ ] Archive old content
- [ ] Final validation pass

---

## 📐 Decision Framework

### "Where Does My Doc Go?" Decision Tree

```
START: I need to write documentation

├─ Is it teaching someone who knows nothing?
│  └─ YES → 1_tutorials/
│
├─ Is it solving a specific practical problem?
│  └─ YES → 2_how-to/
│     ├─ Deployment task? → 2_how-to/deploy/
│     ├─ Configuration? → 2_how-to/configure/
│     ├─ Integration? → 2_how-to/integrate/
│     ├─ Monitoring? → 2_how-to/monitor/
│     ├─ Troubleshooting? → 2_how-to/troubleshoot/
│     └─ Optimization? → 2_how-to/optimize/
│
├─ Is it factual reference information?
│  └─ YES → 3_reference/
│     ├─ API spec? → 3_reference/api/
│     ├─ Configuration? → 3_reference/config/
│     ├─ CLI command? → 3_reference/cli/
│     └─ Metrics? → 3_reference/metrics/
│
├─ Is it explaining concepts or design decisions?
│  └─ YES → 4_explanation/
│     ├─ Architecture? → 4_explanation/architecture/
│     ├─ Core concept? → 4_explanation/concepts/
│     ├─ Design decision? → 4_explanation/design_decisions/
│     └─ Comparison? → 4_explanation/comparisons/
│
├─ Is it about contributing code?
│  └─ YES → 5_development/
│
├─ Is it business/strategy related?
│  └─ YES → 6_business/
│
└─ Is it historical/deprecated?
   └─ YES → 7_archive/
```

---

## 🎯 Success Metrics

### Quantitative Goals
- [ ] **Reduce total doc files by 30%** (eliminate duplicates)
- [ ] **Reduce directory count from 130 → 50** (consolidation)
- [ ] **AGENTS.md: 636 lines → 150 lines** (refactor)
- [ ] **100% of docs have valid front matter** (metadata)
- [ ] **0 broken internal links** (validation)

### Qualitative Goals
- [ ] Clear entry point for each user type (developer, operator, business)
- [ ] Every doc follows Diátaxis category correctly
- [ ] Navigation is intuitive (3 clicks to any doc)
- [ ] No confusion about "which doc is canonical"
- [ ] Team consensus on new structure

---

## 🚨 Risks & Mitigations

### Risk 1: Breaking External Links
**Impact**: High
**Likelihood**: High
**Mitigation**:
- Create redirect mapping old → new paths
- Add deprecation notices to old locations
- Update external references (README.md, issues, PRs)

### Risk 2: Team Disruption
**Impact**: Medium
**Likelihood**: Medium
**Mitigation**:
- Communicate plan before starting
- Phased rollout (new structure alongside old initially)
- Clear migration guide for contributors

### Risk 3: Information Loss
**Impact**: High
**Likelihood**: Low
**Mitigation**:
- Full backup before migration
- Archive old content (don't delete)
- Git history preserves all changes

---

## 📚 References

### State-of-the-Art Documentation (2025)
- [Single Source of Truth Best Practices](https://www.atlassian.com/work-management/knowledge-sharing/documentation/building-a-single-source-of-truth-ssot-for-your-team)
- [Technical Documentation Best Practices 2025](https://www.wondermentapps.com/blog/technical-documentation-best-practices/)
- [Software Architecture Documentation](https://www.imaginarycloud.com/blog/software-architecture-documentation)
- [Developer's Guide to Documentation](https://deepdocs.dev/software-documentation-best-practices/)
- [Diátaxis Framework](https://diataxis.fr)

### Examples of Excellent Documentation
- **Stripe** (API docs + conceptual guides)
- **AWS** (comprehensive reference + tutorials)
- **FastAPI** (Diátaxis-based structure)
- **Kubernetes** (clear separation of concerns)

---

## ✅ Next Steps

1. **Review this plan** with team/stakeholders
2. **Get approval** for restructuring
3. **Start Phase 1** (Audit & Preparation)
4. **Weekly check-ins** to track progress
5. **Final review** before removing old structure

**Questions? Feedback?**
Open an issue: [fluxibri_core/issues](https://github.com/mfahsold/fluxibri_core/issues)

---

*This plan follows State-of-the-Art 2025 documentation practices and the proven Diátaxis framework.*
