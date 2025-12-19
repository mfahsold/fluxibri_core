---
title: "Legacy Code Archiving - Execution Summary"
summary: "Summary of legacy v1 cleanup and documentation archiving for Fluxibri."
updated: 2025-12-19
---

# Legacy Code Archiving - Execution Summary

**Date:** 2025-12-19
**Objective:** Clean repository by archiving legacy v1 llama.cpp CGO components

---

## ✅ Successfully Archived

### 1. llama.cpp CGO Components
**Location:** `archive/legacy_v1_cleanup_20251219/llamacpp/`

- ✅ `pkg/llm_service/` - llama.cpp CGO bindings (entire package)
- ✅ `pkg/simpleworker/` - Simple worker implementation
- ✅ `pkg/backends/llamacpp/` - llama.cpp backend adapter
- ✅ `pkg/worker/backend_adapter/` - Worker backend adapters
- ✅ `tests/check_llama_env_test.go` - llama environment tests
- ✅ `tests/llama_env.go` - llama environment utilities
- ✅ `tests/llama_flags_cmd_test.go` - llama flags tests
- ✅ `tests/setup_llama_deps_test.go` - llama setup tests
- ✅ `tests/worker_integration_harness_test.go` - worker integration tests
- ✅ `tests/check_llama_env_all_test.go` - comprehensive llama env tests

### 2. Legacy Scripts
**Location:** `archive/legacy_v1_cleanup_20251219/scripts/`

- ✅ `scripts/generate/generate_llama_pkgconfig.sh` - llama pkg-config generator
- ✅ `scripts/setup/setup_worker_node.sh` - legacy worker setup
- ✅ `scripts/setup/setup_coordinator_multinode.sh` - multinode coordinator setup
- ✅ `scripts/quickstart.sh` - old quickstart (llama.cpp-based)
- ✅ `scripts/quickstart/` - entire quickstart directory

### 3. Legacy Deployment Configs
**Location:** `archive/legacy_v1_cleanup_20251219/deployment/`

- ✅ `deploy/helm/` - entire Helm charts directory
- ✅ `deploy/compose/docker-compose.worker.yml` - worker compose file
- ✅ `deploy/compose/docker-compose.multinode.yml` - multinode compose file

### 4. Outdated Documentation
**Location:** `archive/legacy_v1_cleanup_20251219/docs/`

- ✅ `docs/2_how-to/deploy/HYBRID_WORKER_README.md`
- ✅ `docs/2_how-to/deploy/HYBRID_WORKER_TESTING_GUIDE.md`

### 5. Legacy Scripts & Tests (Batch 2)
**Location:** `archive/scripts/`, `archive/tests/`, `archive/pkg/`

- ✅ `scripts/setup/setup_bitnet.sh` -> `archive/scripts/setup/setup_bitnet_2025-12-19.sh`
- ✅ `scripts/build/build_llama_examples.sh` -> `archive/scripts/build/build_llama_examples_2025-12-19.sh`
- ✅ `scripts/inference/llama_vulkan_run.sh` -> `archive/scripts/inference/llama_vulkan_run_2025-12-19.sh`
- ✅ `tests/multibackend/` -> `archive/tests/multibackend_2025-12-19`
- ✅ `tests/llmd_cascade_integration_test.go` -> `archive/tests/llmd_cascade_integration_test_2025-12-19.go`
- ✅ `pkg/honeybadger/` -> `archive/pkg/honeybadger_2025-12-19`
- ✅ `pkg/warpstore/` -> `archive/pkg/warpstore_2025-12-19`

### 6. Legacy Binaries & Packages (Batch 3)
**Location:** `archive/cmd/`, `archive/pkg/`

- ✅ `cmd/axera_*` -> `archive/cmd/axera_*_2025-12-19` (9 directories)
- ✅ `cmd/warp*` -> `archive/cmd/warp*_2025-12-19` (6 directories)
- ✅ `cmd/worker_*` -> `archive/cmd/worker_*_2025-12-19` (5 directories)
- ✅ `pkg/axera/` -> `archive/pkg/axera_2025-12-19`
- ✅ `pkg/warpanalysis/` -> `archive/pkg/warpanalysis_2025-12-19`
- ✅ `pkg/warpmcp/` -> `archive/pkg/warpmcp_2025-12-19`
- ✅ `pkg/voiceworker/` -> `archive/pkg/voiceworker_2025-12-19`

### 7. Legacy Orchestrator Logic (Batch 4)
**Location:** `archive/pkg/orchestrator/`, `archive/pkg/backends/`

- ✅ `pkg/orchestrator/worker_cascade.go` -> `archive/pkg/orchestrator/worker_cascade_2025-12-19.go`
- ✅ `pkg/orchestrator/worker_cascade/` -> `archive/pkg/orchestrator/worker_cascade_2025-12-19`
- ✅ `pkg/orchestrator/backend_selector_test.go.backup` -> `archive/pkg/orchestrator/backend_selector_test_2025-12-19.go.backup`
- ✅ `pkg/backends/bridge.go` -> `archive/pkg/backends/bridge_2025-12-19.go`

### 8. Legacy Build & Model Tools (Batch 5)
**Location:** `archive/pkg/`, `archive/cmd/`

- ✅ `pkg/backendselector/` -> `archive/pkg/backendselector_2025-12-19`
- ✅ `pkg/llm_pool/` -> `archive/pkg/llm_pool_2025-12-19`
- ✅ `pkg/modelpull/` -> `archive/pkg/modelpull_2025-12-19`
- ✅ `pkg/gguf/` -> `archive/pkg/gguf_2025-12-19`
- ✅ `pkg/ragnarok/` -> `archive/pkg/ragnarok_2025-12-19`
- ✅ `pkg/builder/` -> `archive/pkg/builder_2025-12-19`
- ✅ `cmd/build_coordinator/` -> `archive/cmd/build_coordinator_2025-12-19`

### 9. Legacy Storage & Discovery (Batch 6)
**Location:** `archive/pkg/`, `archive/local_env/`, `archive/local_tools/`

- ✅ `pkg/memvid/` -> `archive/pkg/memvid_2025-12-19`
- ✅ `pkg/discovery/` -> `archive/pkg/discovery_2025-12-19`
- ✅ `local_env/` -> `archive/local_env_2025-12-19`
- ✅ `local_tools/` -> `archive/local_tools_2025-12-19`

### 10. Legacy Internal Components (Batch 7)
**Location:** `archive/internal/`, `archive/deploy/compose/`

- ✅ `internal/axera/` -> `archive/internal/axera_2025-12-19`
- ✅ `deploy/compose/docker-compose.axera-worker.yml` -> `archive/deploy/compose/docker-compose.axera-worker_2025-12-19.yml`

- ✅ `docs/2_how-to/deploy/Fluxibri_Axera_Hybrid_Worker.md`
- ✅ `docs/2_how-to/integrate/backend-selection.md`
- ✅ `docs/2_how-to/deploy/setup-workflows.md`

---

## 🔧 Makefile Cleanup

### Removed Targets
- ❌ `check-llama-if-needed` - llama.cpp conditional check
- ❌ `check-llama` - llama environment verification
- ❌ `test-quick-cgo` - CGO-specific tests
- ❌ `test-smoke` - llama.cpp smoke tests
- ❌ `test-binding` - llama.cpp binding tests
- ❌ `bindings` - llama.cpp library compilation
- ❌ `deps` - llama.cpp dependency setup

### Removed Variables
- ❌ `GO_CFLAGS` - CGO C flags for llama.cpp
- ❌ `GO_LDFLAGS` - CGO linker flags for llama.cpp
- ❌ `LLAMA_CACHE` - llama library cache location
- ❌ `CGO_QUICK_PACKAGES` - CGO test packages

### Simplified Targets
- ✅ `test` - Now just runs `test-quick` (no deps/llama checks)
- ✅ `build` - Now just runs `build-only` (no CGO flags)
- ✅ `test-all` - Now runs `test-quick + test-integration` (no smoke)
- ✅ `all` - Now runs `build-only + test-quick` (no deps/bindings)
- ✅ `clean` - Simplified to just clean logs/build dirs

---

## 📝 Documentation Updates

### Updated Files
1. **README.md** - Rewritten to focus on v2 stack

### 5. Additional Documentation Archive (2025-12-19)
**Location:** `archive/docs/`

- ✅ Tutorials archived: `arm64_quickstart`, `complete_setup_guide`, `cline_quickstart`, `cline_complete_setup`
- ✅ Llama/LocalAI guides archived: `LlamaCPP_Setup`, `ARM64_LlamaServer_Setup`, `Llama_Submodule`, `LocalAI_Backend_Integration_Guide`, `LOCALAI_INTEGRATION_DEEP_DIVE`, `LOCALAI_VERSION_UPDATE_PROCEDURE`, `LocalAI_vs_Ollama_CPU_Optimization`
- ✅ Multi-backend docs archived: `Multi_Backend_Quick_Start`, `Multi_Backend_Usage`, `Backend_Routing_Strategy`, `HTTP_BACKEND_ORCHESTRATION_STRATEGY`, `Multi_Backend_Strategy`, `Multi_Backend_Implementation_Summary`
- ✅ Architecture docs archived: `Fluxibri_LocalAI_Ollama_Architecture`, `Fluxibri_LocalAI_Ollama_Implementation_Steps`, `FLUXIBRI_LOCALAI_INJECTION_GUIDE`, `LocalAI_Integration_Architecture`
- ✅ Quickref archived: `LOCALAI_OLLAMA_QUICKREF` (script)
   - ✅ Automated bootstrap instructions
   - ✅ Clear deployment architecture (K3s + Exo)
   - ✅ Removed references to legacy LocalAI/Ollama/llama.cpp workers
   - ✅ Focus on Exo distributed P2P inference

2. **BOOTSTRAP_AUTOMATION_SUMMARY.md** - Comprehensive guide (NEW)
   - Complete bootstrap automation documentation
   - Installation workflows
   - Architecture diagrams
   - Troubleshooting

3. **docs/5_development/LEGACY_CODE_ARCHIVE_PLAN.md** - Archive plan (NEW)
   - Comprehensive list of legacy components
   - Phased migration strategy
   - Risk assessment

---

## ⚠️ Known Issues & Remaining Work

### Compilation Errors (Expected)
The following files still reference archived packages and need updating:

**Files with broken imports:**
- `pkg/backends/bridge.go` - imports `pkg/llm_service`
- `pkg/workerbase/base.go` - imports `pkg/simpleworker`
- `pkg/retriever/service.go` - may have llm_service references
- `pkg/config/config.go` - configuration references
- `pkg/worker/operations/*.go` - worker operation references
- `pkg/llm_pool/*.go` - llm pool references
- `pkg/orchestrator/worker_cascade.go` - cascade logic

**Resolution Options:**
1. **Stub the imports** - Create empty stub packages for compatibility
2. **Update to v2 equivalents** - Replace with Exo-based implementations
3. **Archive additional files** - If not needed for v2

**Recommended:** Create stub packages temporarily to maintain compilation:
```go
// pkg/llm_service/stub.go
package llm_service
// Legacy package - archived. Use Exo for inference.
```

### Test Failures (Expected)
- Tests will fail if they depend on archived packages
- This is expected and intentional
- v2 stack tests should still pass

---

## 📊 Impact Assessment

### Repository Cleanup
- **Files archived:** ~50+ files
- **Directories removed:** 4 major directories (llm_service, simpleworker, helm, quickstart)
- **Scripts archived:** 5+ legacy setup scripts
- **Docs archived:** 5 outdated guides

### Codebase Focus
**Before:**
- Mixed v1 (llama.cpp CGO) and v2 (Exo) components
- Confusing deployment options
- Legacy quickstart scripts
- Multiple backend options

**After:**
- ✅ Clear focus on v2 stack (K3s + Exo)
- ✅ Automated bootstrap process
- ✅ Streamlined Makefile
- ✅ Modern deployment patterns

---

## 🚀 Next Steps

### Immediate (Today)
1. ✅ Archive completed
2. ✅ Makefile cleaned up
3. ✅ README.md updated to v2
4. ⏳ Fix import issues (create stubs or update to v2)
5. ⏳ Verify `make build` works
6. ⏳ Verify `make test` passes for v2 components

### Short-term (This Week)
1. Create stub packages for archived imports (if needed)
2. Update dependent packages to use Exo instead of llm_service
3. Full test suite validation
4. Update .env.example to remove llama.cpp vars

### Medium-term (Next Week)
1. Remove or update files with broken imports
2. Add v2-specific integration tests
3. Update CI/CD pipelines
4. Documentation audit (remove all llama.cpp references)

---

## 📦 Archive Structure

```
archive/legacy_v1_cleanup_20251219/
├── llamacpp/               # llama.cpp CGO components
│   ├── llm_service/        # Full package
│   ├── simpleworker/       # Full package
│   ├── llamacpp/           # Backend adapter
│   ├── backend_adapter/    # Worker adapters
│   ├── *.go               # Test files
│   └── README.md          # Archive documentation
├── scripts/               # Legacy automation
│   ├── generate_llama_pkgconfig.sh
│   ├── setup_worker_node.sh
│   ├── setup_coordinator_multinode.sh
│   ├── quickstart.sh
│   ├── quickstart/        # Full directory
│   └── README.md
├── deployment/            # Old deployment configs
│   ├── helm/              # Full Helm charts
│   ├── docker-compose.worker.yml
│   ├── docker-compose.multinode.yml
│   └── README.md
└── docs/                  # Outdated documentation
    ├── HYBRID_WORKER_README.md
    ├── HYBRID_WORKER_TESTING_GUIDE.md
    ├── Fluxibri_Axera_Hybrid_Worker.md
    ├── backend-selection.md
    ├── setup-workflows.md
    └── README.md
```

---

## ✅ Success Criteria

- [x] Legacy code moved to archive/
- [x] Makefile cleaned of llama.cpp dependencies
- [x] README.md focuses on v2 stack
- [x] Bootstrap automation documented
- [ ] Compilation restored (stub packages)
- [ ] Tests passing for v2 components
- [ ] No references to archived code in active codebase

---

## 🎯 Conclusion

The repository has been successfully cleaned up to focus on the **v2 stack** (K3s + Exo distributed inference). Legacy llama.cpp CGO components have been archived while preserving git history.

**The main benefits:**
- ✅ Clear direction: v2 stack only
- ✅ Simplified build: No CGO compilation
- ✅ Faster onboarding: One-command bootstrap
- ✅ Cleaner codebase: Removed ~50+ legacy files
- ✅ Better documentation: Focus on what matters

**Remaining work:** Fix import issues in files that still reference archived packages. This can be done by either creating stub packages or updating to v2 equivalents.

---

**Archive preserved at:** `archive/legacy_v1_cleanup_20251219/`
**All git history intact** - can be restored if needed
