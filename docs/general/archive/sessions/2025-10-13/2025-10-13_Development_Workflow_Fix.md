---
title: "Development Workflow Fix - Build/Deploy Flow"
summary: Fixing quickstart to detect uncommitted changes and rebuild Docker images
updated: 2025-10-13
---

## Problem Statement

**Current Issue**: Docker images are not rebuilt when Go source code changes, leading to stale code running in containers even after `quickstart.sh` completes successfully.

**User Expectation** (correct workflow):
1. Developer modifies Go source code (e.g., `pkg/orchestrator/server.go`)
2. Run `./scripts/quickstart.sh --force-build --prebuild-all`
3. **EXPECTED**: CLI rebuilt + Docker images rebuilt with new code
4. **ACTUAL**: CLI rebuilt ✅, but Docker images use old cached layers ❌
5. Run `./fluxibri up` → containers start with stale code
6. Run `./fluxibri ask "test"` → old behavior, not new code

**Root Cause**: The build system has two disconnected paths:
- **CLI Build** (`scripts/quickstart/build.sh`): Detects `.go` file changes via `qs_up_to_date()` ✅
- **Docker Image Build** (implicit via `./fluxibri install stack`): Uses Docker layer cache, doesn't know about code changes ❌

## Current State Analysis

### What Works ✅

**1. CLI Build Detection** (`scripts/quickstart/build.sh` lines 177-182):
```bash
if ! qs_up_to_date ./fluxibri cmd pkg go.mod go.sum "$pkg_stamp"; then
  rebuild=1
fi
```

This correctly detects:
- Any `.go` file newer than binary (includes uncommitted changes)
- Changes to `go.mod`/`go.sum`
- Changes to `local_env/llama_env.sh`

**2. Git Status Check** (exists in prepare phase):
```bash
# scripts/quickstart/prepare.sh line 97
current_tag=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
```

This derives TAG from git commit hash, but doesn't check for uncommitted changes.

### What's Broken ❌

**1. Docker Image Build** (no change detection):
- `./fluxibri install stack` calls `pkg/builder/build.go`
- Uses `docker buildx bake` with default caching
- Docker layer cache hits on `COPY . /build/` even when files changed
- **Reason**: Docker uses mtime/inode, but git checkout resets mtimes
- **Impact**: Images contain old code even after CLI rebuild

**2. No Dirty State Warning**:
- Quickstart doesn't warn about uncommitted changes
- TAG derived from HEAD commit (clean state)
- Images tagged with commit hash that doesn't include new changes
- **Example**: TAG=187ba939, but orchestrator code is from older 11:50 build

**3. Stack Deployment** (`./fluxibri up`):
- TUI doesn't check if images match current code state
- No validation that TAG matches actual code in images
- No preflight test to catch obvious errors

## Solution Design

### Phase 1: Detect Uncommitted Changes ⚡ HIGH PRIORITY

**Goal**: Make quickstart fail fast when uncommitted changes exist

**Implementation** in `scripts/quickstart/prepare.sh`:

```bash
# After line 97 (current_tag calculation)
if [[ -n "$(git status --porcelain 2>/dev/null)" ]]; then
  flux_log_warn "⚠️  Uncommitted changes detected in working directory"
  flux_log_warn "    Code changes won't be reflected in Docker images with TAG=${current_tag}"
  
  if [[ "${QUICKSTART_ALLOW_DIRTY:-0}" != "1" ]]; then
    flux_log_error "❌ Cannot proceed with uncommitted changes in development mode"
    flux_log_info "Solutions:"
    flux_log_info "  1. Commit changes:     git add -A && git commit -m 'WIP: testing'"
    flux_log_info "  2. Stash changes:      git stash"
    flux_log_info "  3. Override (unsafe):  export QUICKSTART_ALLOW_DIRTY=1"
    exit 1
  else
    flux_log_warn "    Proceeding anyway (QUICKSTART_ALLOW_DIRTY=1)"
    # Append -dirty to TAG for visibility
    current_tag="${current_tag}-dirty"
  fi
fi
```

**Benefits**:
- ✅ Fail-fast when developer forgets to commit
- ✅ Clear error message with actionable solutions
- ✅ Escape hatch for intentional dirty builds
- ✅ TAG suffix shows dirty state in logs/containers

### Phase 2: Smart Docker Image Rebuild 🎯 CRITICAL

**Goal**: Rebuild Docker images when Go source changes

**Implementation** in `pkg/builder/build.go`:

Add change detection before bake:

```go
// CheckSourceChanges returns true if source code is newer than images
func (b *Builder) CheckSourceChanges(ctx context.Context, services []string) (bool, error) {
    repoRoot := b.getRepoRoot()
    
    // Get last build time from registry
    lastBuildTime, err := b.getLastImageBuildTime(ctx, services[0])
    if err != nil {
        // Can't determine, force rebuild
        return true, nil
    }
    
    // Check if any .go files are newer
    cmd := exec.CommandContext(ctx, "find", 
        filepath.Join(repoRoot, "cmd"),
        filepath.Join(repoRoot, "pkg"),
        "-name", "*.go",
        "-newer", lastBuildTime.Format(time.RFC3339),
    )
    
    output, err := cmd.Output()
    if err != nil {
        return true, nil // Force rebuild on error
    }
    
    return len(output) > 0, nil
}

// In Build() method, before bake call:
if b.shouldCheckChanges() {
    changed, err := b.CheckSourceChanges(ctx, services)
    if err != nil {
        return fmt.Errorf("change detection failed: %w", err)
    }
    
    if changed {
        log.Info("Source changes detected, forcing rebuild")
        bakeArgs = append(bakeArgs, "--no-cache")
    } else {
        log.Info("No source changes, using cached layers")
    }
}
```

**Alternative Approach** (simpler, for development):

In `scripts/quickstart/build.sh`, add:

```bash
if (( build_stack )); then
  # Check if Docker images need rebuild
  stack_rebuild=$force
  
  if (( stack_rebuild == 0 )); then
    # Get newest .go file mtime
    newest_go=$(find cmd pkg -name '*.go' -printf '%T@\n' 2>/dev/null | sort -n | tail -1)
    
    # Get orchestrator image build time
    if img_time=$(docker inspect "localhost:5000/fluxibri-orchestrator:${TAG}" \
                    --format '{{.Created}}' 2>/dev/null); then
      img_epoch=$(date -d "$img_time" +%s)
      
      if (( $(echo "$newest_go > $img_epoch" | bc -l) )); then
        flux_log_warn "Source code newer than images, forcing stack rebuild"
        stack_rebuild=1
      fi
    else
      flux_log_warn "Images not found, forcing stack rebuild"
      stack_rebuild=1
    fi
  fi
  
  if (( stack_rebuild )); then
    flux_run_step "Building stack images (--no-cache)" \
      ./fluxibri install stack --no-cache
  else
    flux_run_step "Building stack images (cached)" \
      ./fluxibri install stack
  fi
fi
```

**Benefits**:
- ✅ Automatic rebuild when source changes
- ✅ Skip rebuild when only docs/configs changed
- ✅ Works with uncommitted changes
- ✅ Preserves `--force` override

### Phase 3: TUI Preflight Tests 🧪 IMPORTANT

**Goal**: Add health checks to `./fluxibri up` before starting stack

**Implementation** in `cmd/fluxibri/tui/up.go`:

Add preflight option:

```go
func (m *Model) RunPreflight() []PreflightCheck {
    checks := []PreflightCheck{
        {Name: "Registry reachable", Fn: checkRegistry},
        {Name: "Images exist for TAG", Fn: checkImagesExist},
        {Name: "Redis connectivity", Fn: checkRedisHealth},
        {Name: "Certificate validity", Fn: checkTLSCerts},
        {Name: "Model files present", Fn: checkModels},
    }
    
    results := make([]PreflightCheck, 0, len(checks))
    for _, check := range checks {
        result := check
        result.Status, result.Error = check.Fn(m.config)
        results = append(results, result)
    }
    
    return results
}
```

Add to TUI display:

```
┌─ Preflight Checks ──────────────────────────┐
│ ✓ Registry reachable                        │
│ ✓ Images exist for TAG=187ba939             │
│ ✗ Redis connectivity (FAILED)               │
│   Error: connection refused on :6379        │
│   Fix: docker compose up redis              │
│ ✓ Certificate validity (7 days remaining)   │
│ ✓ Model files present                       │
└─────────────────────────────────────────────┘

Continue anyway? [Y/n]
```

**Benefits**:
- ✅ Catch configuration errors before deploy
- ✅ Clear error messages with remediation
- ✅ Optional (can skip with flag)
- ✅ Better UX than cryptic container failures

### Phase 4: Post-Deploy Smoke Test 🔬 NICE-TO-HAVE

**Goal**: Validate stack is actually working after `up`

**Implementation** in TUI or as separate command:

```bash
# cmd/fluxibri/smoke_test.go
func RunSmokeTests(cfg *config.Config) error {
    tests := []SmokeTest{
        {Name: "Redis PING", Fn: testRedis},
        {Name: "Orchestrator gRPC", Fn: testOrchestratorHealth},
        {Name: "Retriever gRPC", Fn: testRetrieverHealth},
        {Name: "API server HTTP", Fn: testAPIHealth},
        {Name: "Simple query", Fn: testSimpleQuery},
    }
    
    for _, test := range tests {
        if err := test.Fn(cfg); err != nil {
            return fmt.Errorf("%s failed: %w", test.Name, err)
        }
    }
    
    return nil
}
```

Usage:

```bash
./fluxibri up --with-smoke-test
# Or separate:
./fluxibri smoke-test
```

**Benefits**:
- ✅ Immediate feedback if deploy failed
- ✅ Catches network/TLS/config issues
- ✅ Part of development workflow
- ✅ Can be automated in CI

## Implementation Priority

### 🔥 Immediate (This Session)

1. **Phase 1**: Add uncommitted changes detection
   - Edit: `scripts/quickstart/prepare.sh`
   - Test: `git status --porcelain` logic
   - Validate: Try with dirty working dir

2. **Phase 2** (simple variant): Smart Docker rebuild
   - Edit: `scripts/quickstart/build.sh`
   - Add: mtime comparison logic
   - Test: Modify `pkg/orchestrator/server.go`, run quickstart

### 📅 Short-term (Next 1-2 Days)

3. **Phase 3**: TUI preflight checks
   - Create: `cmd/fluxibri/tui/preflight.go`
   - Add: Registry, image, Redis, TLS checks
   - Integrate: Into `up` command

4. **Phase 2** (robust variant): Go-based change detection
   - Edit: `pkg/builder/build.go`
   - Add: `CheckSourceChanges()` method
   - Test: Integration with bake

### 🎯 Medium-term (Next Week)

5. **Phase 4**: Smoke tests
   - Create: `cmd/fluxibri/smoke_test.go`
   - Add: Basic health checks
   - Document: In README.md

6. **Documentation**: Update guides
   - `docs/technical/guides/Development_Workflow.md`
   - `AGENTS.md` (add new patterns)
   - `README.md` (update quickstart section)

## Expected Workflow After Fix

### Developer Workflow (Happy Path)

```bash
# 1. Make changes
vim pkg/orchestrator/server.go

# 2. Run quickstart (detects changes)
./scripts/quickstart.sh --force-build --prebuild-all

# Output:
# ⚠️  Uncommitted changes detected
# ❌ Cannot proceed - commit or stash changes
# Solutions: ...

# 3. Commit changes
git add pkg/orchestrator/server.go
git commit -m "fix: latent reasoning math detection"

# 4. Run quickstart again
./scripts/quickstart.sh --force-build --prebuild-all

# Output:
# ✓ CLI rebuild (source changed)
# ✓ Stack images rebuild (source changed)
# ✓ Preflight checks passed

# 5. Start stack
./fluxibri up

# Output (in TUI):
# ✓ All services healthy
# ✓ Redis responding
# ✓ gRPC endpoints up

# 6. Test
./fluxibri ask "If x² = 16, what is x?"

# Output: Correct answer (new code running)
```

### Developer Workflow (Quick Iteration)

```bash
# Allow dirty builds for rapid iteration
export QUICKSTART_ALLOW_DIRTY=1

# Quick rebuild cycle
./scripts/quickstart.sh --build-only --build-stack
docker compose restart orchestrator
./fluxibri ask "test query"
```

## Testing Plan

### Test 1: Uncommitted Changes Detection

```bash
# Setup
echo "// test" >> pkg/orchestrator/server.go

# Test
./scripts/quickstart.sh

# Expected:
# ❌ Error: Uncommitted changes detected
# Exit code: 1

# Cleanup
git checkout pkg/orchestrator/server.go
```

### Test 2: Docker Image Rebuild

```bash
# Setup
git commit -am "test: baseline"
docker tag localhost:5000/fluxibri-orchestrator:${TAG} old-image

# Modify
echo "// change" >> pkg/orchestrator/server.go
git commit -am "test: change"

# Test
./scripts/quickstart.sh --build-stack

# Verify
NEW_TAG=$(git rev-parse --short HEAD)
docker inspect localhost:5000/fluxibri-orchestrator:${NEW_TAG} --format '{{.Created}}'
# Should be newer than old-image

# Cleanup
git reset --hard HEAD~2
```

### Test 3: TUI Preflight

```bash
# Stop Redis
docker stop fluxibri-redis-1

# Test
./fluxibri up --preflight

# Expected:
# ✗ Redis connectivity (FAILED)
# Continue anyway? [Y/n]

# Cleanup
docker start fluxibri-redis-1
```

## Rollback Plan

If changes cause issues:

```bash
# Revert prepare.sh
git checkout scripts/quickstart/prepare.sh

# Revert build.sh
git checkout scripts/quickstart/build.sh

# Clean state
docker compose down
./scripts/quickstart.sh --force-build --prebuild-all
```

## Success Metrics

**After Implementation**:
- ✅ No more "stale code in containers" issues
- ✅ Developer sees error if forgetting to commit
- ✅ Docker images always match source code
- ✅ TUI preflight catches config errors
- ✅ Development iteration time: <5 minutes

**Developer Experience**:
- Clear, actionable error messages
- Automatic rebuilds when needed
- Skip rebuilds when not needed
- Fast feedback loop

## Related Documents

- `AGENTS.md` - Canonical workflow rules
- `CHANGELOG_docker_tagging_fix.md` - TAG system design
- `docs/technical/guides/Build_Configuration.md` - Build system
- `docs/technical/sessions/2025-10-13_Stack_Integration_Plan.md` - Current work

## Notes

- This fix addresses the root cause of today's debugging session
- TLS certificate issue was a symptom of stale images
- Math detection score=0 was also due to old orchestrator image
- Proper workflow prevents these classes of bugs
