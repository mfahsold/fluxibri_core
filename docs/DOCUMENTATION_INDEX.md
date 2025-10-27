---
title: "Fluxibri Documentation Index - Single Source of Truth"
summary: "Central navigation for all Fluxibri documentation"
updated: 2025-10-27
---

# Fluxibri Documentation Index

**Purpose**: Single entry point for all Fluxibri documentation  
**Status**: v0.0.1 (87% complete - Production Release Candidate)  
**Architecture**: HTTP Backend (Ollama) + llm-d InferencePools (Kubernetes)

---

## 🚀 **Quick Start** (5-30 minutes)

### **New Users** (30 min total)
1. **[README.md](../README.md)** (10 min) - Project overview, architecture, status
2. **[QUICKSTART_OPEN_WEBUI.md](../QUICKSTART_OPEN_WEBUI.md)** (20 min) - Step-by-step setup with ChatGPT-like UI

### **Developers** (15 min total)
1. **[AGENTS.md](../AGENTS.md)** (10 min) - Coding standards, workflows, patterns
2. **[DELTA_ANALYSIS.md](../DELTA_ANALYSIS.md)** (5 min) - Implementation status vs roadmap

### **DevOps/Kubernetes** (20 min total)
1. **[deploy/k8s/README.md](../deploy/k8s/README.md)** (10 min) - Kubernetes deployment guide
2. **[Kubernetes_Architecture.md](technical/architecture/Kubernetes_Architecture.md)** (10 min) - llm-d integration architecture

---

## 📚 **Core Documentation** (By Role)

### **For Operators** (Running Fluxibri)

#### **Setup & Deployment**
- **[QUICKSTART_OPEN_WEBUI.md](../QUICKSTART_OPEN_WEBUI.md)** - Complete setup guide with Open WebUI
- **[deploy/k8s/README.md](../deploy/k8s/README.md)** - Kubernetes deployment (Helm)
- **[deploy/helm/fluxibri/README.md](../deploy/helm/fluxibri/README.md)** - Helm chart documentation

#### **Configuration**
- **[.env.example](../.env.example)** - All environment variables with descriptions
- **[guides/Config_Pattern_Comparison.md](technical/guides/Config_Pattern_Comparison.md)** - Viper configuration pattern

#### **Operations**
- **[how-to/quickstart/COMPLETE_SETUP_GUIDE.md](how-to/quickstart/COMPLETE_SETUP_GUIDE.md)** - Step-by-step setup
- **[LLM_D_Integration_Guide.md](technical/guides/LLM_D_Integration_Guide.md)** - llm-d deployment guide

---

### **For Developers** (Building Fluxibri)

#### **Architecture & Design**
- **[README.md](../README.md)** - High-level architecture diagram
- **[ARCHITECTURE_CURRENT.md](technical/architecture/ARCHITECTURE_CURRENT.md)** (COMPLETE) - As-built documentation
- **[Kubernetes_Architecture.md](technical/architecture/Kubernetes_Architecture.md)** - K8s + llm-d architecture
- **[Multi_Backend_Strategy.md](technical/architecture/Multi_Backend_Strategy.md)** - Backend selection strategy

#### **Development Workflows**
- **[AGENTS.md](../AGENTS.md)** - **CANONICAL** - AI agent rules, coding standards, patterns
- **[.github/copilot-instructions.md](../.github/copilot-instructions.md)** - Copilot-specific hints
- **[DELTA_ANALYSIS.md](../DELTA_ANALYSIS.md)** - What's built vs planned

#### **Code Quality Standards** (MANDATORY)
- **[.clinerules/go-code-quality-implementation-rules.md](../.clinerules/go-code-quality-implementation-rules.md)** - Enforceable patterns (82 rules)
- **[.clinerules/go-code-quality-standards.md](../.clinerules/go-code-quality-standards.md)** - High-level guidelines

#### **Implementation Guides**
- **[guides/Build_Configuration.md](technical/guides/Build_Configuration.md)** - Build parallelism (MAKE_JOBS, CMAKE)
- **[guides/Config_Pattern_Comparison.md](technical/guides/Config_Pattern_Comparison.md)** - Viper config (before/after)
- **[guides/Testing_Enhanced_Cascade.md](technical/guides/Testing_Enhanced_Cascade.md)** - Cascade testing guide

---

### **For Contributors** (Submitting PRs)

#### **Required Reading**
1. **[AGENTS.md](../AGENTS.md)** - Repo agent guidelines (tests, pre-commit, changelog)
2. **[CONTRIBUTING.md](../CONTRIBUTING.md)** (if exists) - Contribution guide
3. **[.clinerules/go-code-quality-implementation-rules.md](../.clinerules/go-code-quality-implementation-rules.md)** - Code quality rules

#### **Before Committing**
```bash
# Run pre-commit checks
make precommit

# Run tests (with CGO if llama.cpp available)
make test          # Full suite
make test-quick    # No CGO dependencies

# Update CHANGELOG.md
# Add entry under [Unreleased] section
```

---

## 🎯 **Phase-Specific Documentation**

### **Phase 2: llm-d Integration** (COMPLETE ✅)

#### **Implementation Docs**
- **[PHASE2_TO_PHASE3_TRANSITION.md](technical/tasks/PHASE2_TO_PHASE3_TRANSITION.md)** ⭐ **Management Overview** (398 lines)
- **[PHASE2_FINAL_VERIFICATION.md](technical/tasks/PHASE2_FINAL_VERIFICATION.md)** - Completion checklist (16/19 tasks)
- **[PHASE2_DRY_REFACTORING_SUMMARY.md](technical/tasks/PHASE2_DRY_REFACTORING_SUMMARY.md)** - Refactoring session record
- **[LLMD_IMPLEMENTATION_SUMMARY.md](technical/tasks/LLMD_IMPLEMENTATION_SUMMARY.md)** - Phase 2 summary

#### **Task Specifications**
- **[LOCALAI_REMOVAL_AND_LLMD_INTEGRATION.md](technical/tasks/LOCALAI_REMOVAL_AND_LLMD_INTEGRATION.md)** - Migration guide
- **[SENIOR_TASK_DRY_REFACTORING.md](technical/tasks/SENIOR_TASK_DRY_REFACTORING.md)** - Helm refactoring (560 lines)
- **[JUNIOR_TASK_CONFIG_CLEANUP.md](technical/tasks/JUNIOR_TASK_CONFIG_CLEANUP.md)** - Config cleanup (400 lines)

#### **Guides**
- **[LLM_D_Integration_Guide.md](technical/guides/LLM_D_Integration_Guide.md)** - Complete setup guide (520 lines)

#### **Helm Templates** (deploy/helm/fluxibri/templates/)
- `llmd-inferencepools.yaml` - 3-tier vLLM deployment (73 lines, DRY)
- `llmd-httproute.yaml` - Gateway API routing (105 lines)
- `llmd-hf-secret.yaml` - HuggingFace token secret (20 lines)
- `_helpers.tpl` - Reusable Helm helpers (4 llm-d templates)

---

### **Phase 3: Orchestrator llm-d Wiring** (IN PROGRESS 🚧)

#### **Task Specifications** (Parallel Workflows)
- **[PHASE3_ORCHESTRATOR_LLMD_WIRING.md](technical/tasks/PHASE3_ORCHESTRATOR_LLMD_WIRING.md)** ⭐ **Senior Task** (900+ lines, 6-8h)
  - Task 7: Fix orchestrator env vars in Helm (1-2h)
  - Task 8: Create pkg/llmd/ HTTP client (2-3h)
  - Task 9: Integrate into cascade system (2-3h)
  - Task 10: Deploy to kind cluster (1h)
  - Task 11: End-to-end validation (1h)

- **[JUNIOR_TASK_DOCUMENTATION_CLEANUP.md](technical/tasks/JUNIOR_TASK_DOCUMENTATION_CLEANUP.md)** ⭐ **Junior Task** (600+ lines, 3-4h)
  - Archive session docs (SESSION_SUMMARY_*.md)
  - Create ARCHITECTURE_CURRENT.md (consolidate all diagrams)
  - Update DOCUMENTATION_INDEX.md with archive section
  - Validate links and front matter

#### **Status**
- **Phase 2**: 100% complete (Tasks 1-6: LocalAI removal, templates, DRY refactoring)
- **Phase 3**: 0% complete (orchestrator wiring, kind deployment)
- **Estimated Completion**: 3-4 days (senior + junior parallel work)

---

## 📖 **Reference Documentation**

### **API Reference**
- **[API_REFERENCE.md](../API_REFERENCE.md)** - REST API endpoints
- **OpenAI Compatibility**: `/v1/chat/completions`, `/v1/embeddings`, `/v1/models`

### **Architecture Deep Dives**
- **[Warp_Core_Architecture.md](technical/concepts/Warp_Core_Architecture.md)** - Vector compression
- **[Pipeline_Architecture.md](technical/concepts/Pipeline_Architecture.md)** - Control plane
- **[Prompt2Answer_Pipeline.md](technical/concepts/Prompt2Answer_Pipeline.md)** - Query flow

### **Testing**
- **[Testing_Enhanced_Cascade.md](technical/guides/Testing_Enhanced_Cascade.md)** - Cascade tests
- **[LLM_D_ORCHESTRATION_TEST_GUIDE.md](testing/LLM_D_ORCHESTRATION_TEST_GUIDE.md)** - llm-d tests

---

## 📦 **Archived Documentation**

Historical documentation kept for reference but not actively maintained.

### Session Records
- **[docs/archive/sessions/](archive/sessions/)** - Session summaries, implementation records
- See **[docs/archive/sessions/README.md](archive/sessions/README.md)** for index

### Optimization Sessions
- **[docs/archive/optimization/](archive/optimization/)** - Optimization iteration records
- See **[docs/archive/optimization/README.md](archive/optimization/README.md)** for index

### Legacy Architecture
- **[docs/archive/architecture_legacy/](archive/architecture_legacy/)** - Phase 1 architecture (CGO workers)
- Superseded by **[ARCHITECTURE_CURRENT.md](technical/architecture/ARCHITECTURE_CURRENT.md)**

### Outdated Guides
- **[docs/archive/outdated_guides/](archive/outdated_guides/)** - Superseded documentation
- Consolidated into current guides (e.g., LocalAI integration guides)

**Archival Policy**:
- Session docs archived after phase completion
- Legacy architecture preserved for historical reference
- Archive locations documented in DOCUMENTATION_INDEX.md
- Not linked from main navigation (avoid clutter)

---

## 🗂️ **Obsolete/Redundant Documentation** (Archive Candidates)

### **Session-Specific Docs** (Move to archive/ or delete)
- `SESSION_SUMMARY_*.md` - Multiple session summaries (consolidate to CHANGELOG.md)
- `IMPLEMENTATION_SUMMARY_*.txt` - Duplicate of CHANGELOG entries
- `OPTIMIZATION_*.md` - Move to archive/ after extracting actionable items

### **Duplicate Architecture Docs**
- Multiple files reference "v2.0 architecture" (consolidate to ARCHITECTURE_CURRENT.md)
- `ARCHITECTURE_CURRENT.md` is **PENDING** (should be single source of truth)

### **Proposal Action Items**
1. **Create** `ARCHITECTURE_CURRENT.md` - Single architecture doc (consolidate all diagrams)
2. **Archive** session-specific docs to `docs/archive/sessions/`
3. **Update** README.md to link ONLY to this index
4. **Deprecate** scattered architecture references (point to ARCHITECTURE_CURRENT.md)

---

## 📁 **Documentation Structure**

```
fluxibri_core/
├── README.md                          # Project overview (START HERE)
├── AGENTS.md                          # CANONICAL dev rules
├── CHANGELOG.md                       # All changes with rationale
├── QUICKSTART_OPEN_WEBUI.md          # Quick setup guide
├── .env.example                       # Configuration reference
│
├── docs/
│   ├── DOCUMENTATION_INDEX.md         # THIS FILE (Single source of truth)
│   │
│   ├── technical/
│   │   ├── architecture/              # System design
│   │   │   ├── Kubernetes_Architecture.md      # K8s + llm-d
│   │   │   └── Multi_Backend_Strategy.md       # Backend selection
│   │   │
│   │   ├── guides/                    # How-to guides
│   │   │   ├── LLM_D_Integration_Guide.md      # llm-d setup
│   │   │   ├── Build_Configuration.md          # Build parallelism
│   │   │   └── Config_Pattern_Comparison.md    # Viper patterns
│   │   │
│   │   ├── tasks/                     # Task specifications
│   │   │   ├── PHASE2_FINAL_VERIFICATION.md    # Phase 2 checklist
│   │   │   └── LLMD_IMPLEMENTATION_SUMMARY.md  # Phase 2 summary
│   │   │
│   │   └── concepts/                  # Deep dives
│   │       ├── Warp_Core_Architecture.md
│   │       └── Pipeline_Architecture.md
│   │
│   ├── how-to/                        # Step-by-step guides
│   │   └── quickstart/
│   │       └── COMPLETE_SETUP_GUIDE.md
│   │
│   └── testing/                       # Test guides
│       └── LLM_D_ORCHESTRATION_TEST_GUIDE.md
│
├── deploy/
│   ├── helm/fluxibri/                 # Helm chart
│   │   ├── README.md
│   │   ├── values.yaml                # Default config
│   │   └── templates/                 # Kubernetes manifests
│   │       ├── llmd-inferencepools.yaml
│   │       ├── llmd-httproute.yaml
│   │       └── _helpers.tpl
│   │
│   └── k8s/                           # Raw Kubernetes manifests
│       └── README.md
│
└── .clinerules/                       # Code quality (MANDATORY)
    ├── go-code-quality-implementation-rules.md  # 82 enforceable patterns
    └── go-code-quality-standards.md             # High-level guidelines
```

---

## 🔍 **Search Paths by Topic**

### "How do I deploy to Kubernetes?"
1. [deploy/k8s/README.md](../deploy/k8s/README.md)
2. [Kubernetes_Architecture.md](technical/architecture/Kubernetes_Architecture.md)
3. [LLM_D_Integration_Guide.md](technical/guides/LLM_D_Integration_Guide.md)

### "How do I configure Fluxibri?"
1. [.env.example](../.env.example)
2. [Config_Pattern_Comparison.md](technical/guides/Config_Pattern_Comparison.md)
3. [AGENTS.md](../AGENTS.md) (Configuration Management section)

### "What's the current architecture?"
1. [README.md](../README.md) (High-level diagram)
2. [QUICKSTART_OPEN_WEBUI.md](../QUICKSTART_OPEN_WEBUI.md) (Detailed diagram)
3. [Kubernetes_Architecture.md](technical/architecture/Kubernetes_Architecture.md) (K8s-specific)

### "What's the coding standard?"
1. [AGENTS.md](../AGENTS.md) (CANONICAL)
2. [.clinerules/go-code-quality-implementation-rules.md](../.clinerules/go-code-quality-implementation-rules.md)
3. [.clinerules/go-code-quality-standards.md](../.clinerules/go-code-quality-standards.md)

### "What's implemented vs planned?"
1. [DELTA_ANALYSIS.md](../DELTA_ANALYSIS.md)
2. [CHANGELOG.md](../CHANGELOG.md) (Historical record)
3. [README.md](../README.md) (Status summary)

---

## 📝 **Maintenance Policy**

### **Required Updates**
- **CHANGELOG.md**: Add entry for EVERY substantive change
- **Updated date**: Change `updated:` in front matter for edited docs
- **README.md status**: Update progress percentage when milestones reached

### **Deprecation Process**
1. Mark file as **DEPRECATED** in front matter
2. Add redirect to replacement doc
3. Keep file for 1 release cycle
4. Move to `docs/archive/` after deprecation period

### **Quality Checks**
- All docs must have front matter (`title`, `summary`, `updated`)
- Pre-commit hook validates front matter (run `make precommit`)
- English language required (unless translation explicitly needed)

---

**Last Updated**: 2025-10-27  
**Maintained By**: AI Agents (follow AGENTS.md)  
**Questions**: See [README.md](../README.md) or file an issue
