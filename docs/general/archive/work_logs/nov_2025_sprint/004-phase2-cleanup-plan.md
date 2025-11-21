---
title: "Phase 2: Repository DRY Modernization - Build Artifact Cleanup"
summary: "Phase 2 of DRY repository cleanup focused on build artifacts and file organization"
iteration: "2"
status: "Ready to Execute"
priority: "High Impact, Low Risk"
---

# Phase 2: Repository DRY Modernization

**Previous Phase**: ✅ **Phase 1 Complete** - Documentation consolidation demonstrated approach (18+ → 13)

**Current Focus**: Archive consolidation & file organization
- Remove compiled BIOS/archived binary clutter
- Organize build artifacts properly
- Eliminate unused test data and duplicates

## Target Cleanup Scope

### 1. **Compiled Binaries (High Priority)** 🎯
**Files Identified:**
- `/api_server` (compiled binary, gitignored)
- `/fluxibri` (compiled binary, gitignored)
- `/orchestrator` (compiled binary, gitignored)
- Additional binaries in root directory

**DRY Solution:**
- Create centralized `/bin/` directory for all binaries
- Update `.gitignore` to exclude bin directory
- Remove root-level clutter (7+ compiled binaries)
- Update build scripts to output to `/bin/`

### 2. **Syscall/Test Build Artifacts (High Priority)** 🎯
**Files Identified:**
- `/cmd/axera-worker/go.mod` (duplicate/mod file in cmd directory)
- `/axera_backend` (binary artifact?)
- Various `.axera_run/` and cache directories

**DRY Solution:**
- Move syscall Go modules to proper package structure
- Clean up build artifacts in `.gitignore`
- Consolidate third-party local dependencies

### 3. **Test Data & Benchmarks (Medium Priority)**
**Files Identified:**
- Benchmark result files (19 files with timestamps)
- Evaluation reports and test logs
- Duplicate test configurations

**DRY Solution:**
- Move all benchmark results to `/docs/archive/benchmarks/`
- Consolidate duplicate test configs
- Update benchmark scripts to write to organized locations

### 4. **Configuration File Consolidation (Medium Priority)**
**Files Identified:**
- Multiple `.env.example` patterns
- Configuration fragments scattered across directories
- Duplicate config validation files

**DRY Solution:**
- Single source of truth for all environment configuration
- Eliminate duplicate config files
- Clear hierarchical structure

## Implementation Plan

### Phase 2A: Binary Consolidation (Immediate)
- Create `/bin/` directory with proper `.gitignore`
- Move all compiled binaries from root to `/bin/`
- Update `Makefile` build targets
- Update quickstart scripts to reference `/bin/` path
- Remove 8+ root-level binaries

### Phase 2B: Module Cleanup (Immediate)
- Move misplaced go.mod files to proper locations
- Clean up third-party dependencies
- Update import paths if needed
- Verify builds still work

### Phase 2C: Test Artifact Organization (Next Session)
- Consolidate benchmark results into archive
- Clean duplicate test configurations
- Update test scripts for organized output

### Phase 2D: Configuration DRY (Final)
- Eliminate duplicate config file patterns
- Single source of truth for all environments
- Clear configuration hierarchy

## Success Metrics

### Quantitative Targets
- **Root directory files**: Reduce from 100+ to ~60 files (-40%)
- **Binary files**: 0 in root directory (moved to `/bin/`)
- **Duplicate configs**: Reduce by 70%
- **Build artifacts**: Organized or gitignored

### Qualitative Improvements
- **Navigation**: Root directory shows logical structure
- **Build experience**: Predictable binary locations
- **Maintenance**: Clearer file organization

## Execution Checklist

- [ ] Create `/bin/` directory with `.gitignore`
- [ ] Identify all root-level compiled binaries
- [ ] Move binaries to `/bin/` and update scripts
- [ ] Clean syscall/module artifacts
- [ ] Verify builds work with new structure
- [ ] Update documentation references
- [ ] Test end-to-end functionality

## Risk Assessment
- **Low Risk**: Mostly file moves and gitignore updates
- **Validation**: Full build/test cycle after each step
- **Rollback**: If build fails, can revert file moves

## Estimated Effort
- **Phase 2A (Binary cleanup)**: 30 minutes
- **Phase 2B (Module cleanup)**: 20 minutes
- **Phase 2C (Test organization)**: 45 minutes
- **Phase 2D (Configuration)**: 60 minutes

**Total**: ~2.5 hours for visible repository improvement

---
**Ready for immediate execution. Let's start with Phase 2A binary consolidation.**
