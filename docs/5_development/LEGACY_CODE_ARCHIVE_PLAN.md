---
title: "Legacy Code Archive Plan - Fluxibri v2 Migration"
updated: 2026-01-09
---

# Legacy Code Archive Plan - Fluxibri v2 Migration

**Date:** 2025-12-19
**Objective:** Clean up repository by archiving legacy v1 components not used in v2 stack

## Current Focus: v2 Stack

The modern Fluxibri v2 stack consists of:
- **K3s Cluster** - Container orchestration
- **Exo** - Distributed inference (P2P)
- **Open WebUI** - Chat interface
- **n8n** - Workflow automation
- **ComfyUI** - Image generation
- **Monitoring** - Prometheus/Grafana

## Components to Archive

### 1. Legacy llama.cpp CGO Workers

**Status:** Replaced by Exo distributed inference
**Action:** Archive to `archive/legacy_llamacpp/`

Files/directories to move:
- `scripts/setup_llama_cpp.sh` (missing/deleted)
- `cmd/worker_small/` (CGO-based)
- `cmd/worker_micro/` (CGO-based)
- `cmd/worker_big/` (if exists)
- `third_party/llama.cpp/` (Git submodule)
- `pkg/llm_service/` (llama.cpp bindings)
- CGO-related Makefile targets

**Impact:**
- Remove `deps` target dependency on llama.cpp
- Remove `check-llama` target
- Update `test` target to skip llama.cpp tests
- Remove CGO_CFLAGS/CGO_LDFLAGS build configuration

### 2. LocalAI/Ollama Legacy Backend Code

**Status:** Replaced by Exo for inference
**Action:** Archive to `archive/legacy_backends/`

Files to evaluate:
- Legacy backend adapters in `pkg/` that aren't used by v2
- Old orchestrator code predating Exo integration
- Docker Compose configs for standalone workers

### 3. Legacy Deployment Configurations

**Status:** Migrated to K3s-native manifests
**Action:** Archive to `archive/legacy_deploy/`

Already archived items in `archive/root_cleanup_2025_11_28/`:
- `docker-compose.*.yml` files
- `kubeai-config*.yaml` (legacy KubeAI configs)
- Various debug YAML files

Additional items to archive:
- `deploy/compose/` (if not needed for local dev)
- `deploy/helm/fluxibri/` (old Helm charts)
- `deploy/k8s/` (generic K8s, replaced by K3s-specific)

### 4. Legacy Scripts

**Status:** Replaced by modern automation
**Action:** Archive to `archive/legacy_scripts/`

Already archived in `archive/cmd_legacy_scripts/`:
- Axera NPU scripts (old approach)
- Various test/diagnostic scripts

Additional scripts to evaluate:
- `scripts/run/*` - Check which are still used
- `scripts/setup/setup_llama_cpp.sh` - Remove
- Old model download scripts

### 5. Legacy Documentation

**Status:** Outdated guides
**Action:** Archive to `archive/legacy_docs/`

Files to archive:
- Guides referencing llama.cpp CGO workers
- Old KubeAI integration docs (pre-Exo)
- LocalAI/Ollama setup guides (if not relevant)

### 6. Legacy Go Packages

**Status:** Dead code
**Action:** Archive or delete

Packages to evaluate:
- `pkg/llm_service/` - llama.cpp CGO bindings
- `pkg/simpleworker/` - if related to old workers
- Unused orchestrator components

## Archive Structure

```
archive/
├── legacy_llamacpp/           # llama.cpp CGO components
│   ├── cmd/
│   ├── pkg/
│   ├── scripts/
│   └── README.md
├── legacy_backends/           # Old backend integrations
│   ├── adapters/
│   └── README.md
├── legacy_deploy/            # Old deployment configs
│   ├── helm/
│   ├── compose/
│   └── README.md
├── legacy_scripts/           # Obsolete automation
│   └── README.md
└── legacy_docs/              # Outdated documentation
    └── README.md
```

## Migration Checklist

### Phase 1: Identify & Document (CURRENT)
- [x] Identify legacy components
- [x] Document v2 stack focus
- [ ] Review with team

### Phase 2: Test Coverage
- [ ] Ensure v2 stack has adequate test coverage
- [ ] Verify no dependencies on legacy code
- [ ] Update CI/CD to skip legacy tests

### Phase 3: Archive Execution
- [ ] Create archive directories
- [ ] Move files with git mv (preserve history)
- [ ] Update Makefile to remove legacy targets
- [ ] Update .gitignore for third_party removal
- [ ] Update go.mod if packages removed

### Phase 4: Documentation Update
- [ ] Update README.md to focus on v2
- [ ] Update quickstart guides
- [ ] Add migration notes for users on v1

### Phase 5: Validation
- [ ] Ensure `make build` works without llama.cpp
- [ ] Ensure `make test` works without CGO
- [ ] Ensure K3s deployment works end-to-end
- [ ] Update .env.example to remove legacy vars

## Makefile Updates Required

### Remove Legacy Targets
```makefile
# REMOVE:
deps: (llama.cpp setup)
check-llama:
check-llama-if-needed:
bindings:
test-binding:
third_party/llama.cpp/build/$(ARCH)/libllama.a:

# KEEP (update to remove llama.cpp):
test: (remove deps dependency)
build: (remove deps dependency)
static: (already works without llama.cpp)
```

### Add v2 Stack Targets
```makefile
# ADD:
bootstrap-cluster:  # Install K3s + v2 stack
bootstrap-control-plane:
bootstrap-worker:
deploy-v2:  # Deploy v2 stack to existing cluster
health-check:  # Validate v2 stack health
```

## Environment Variables Cleanup

### Remove from .env.example:
- `FLUXIBRI_BACKEND=llama.cpp`
- CGO_CFLAGS, CGO_LDFLAGS
- LLAMA_* variables
- LocalAI/Ollama legacy vars (unless still needed)

### Keep:
- `EXO_ENDPOINT`
- `KUBEAI_ENDPOINT` (as alias)
- K3s cluster config
- Monitoring endpoints

## Risk Assessment

### Low Risk (Safe to Archive)
- llama.cpp CGO components (fully replaced by Exo)
- Old Docker Compose for workers
- Legacy scripts already in archive/

### Medium Risk (Validate Before Archive)
- `pkg/llm_service/` - verify no dependencies
- Some setup scripts - may have reusable patterns
- Docker Compose for local dev

### High Risk (Keep for Now)
- Core orchestrator (if still used)
- Monitoring components
- TUI/CLI tools

## Timeline

1. **Week 1:** Document and validate (CURRENT)
2. **Week 2:** Archive Phase 1 (llama.cpp)
3. **Week 3:** Archive Phase 2 (backends/deploy)
4. **Week 4:** Validation and documentation

## Success Criteria

- [ ] Repository size reduced by >50%
- [ ] Build time improved (no CGO compilation)
- [ ] Clear v2 stack focus in docs
- [ ] No broken dependencies
- [ ] All v2 deployments working
- [ ] CI/CD passing

## Notes

- Archive preserves git history (use `git mv`)
- Each archive folder gets README.md explaining why archived
- Can restore if needed (git history intact)
- Consider separate branch for legacy code before archiving
